package stats

import (
	"fmt"
	"sort"
	"strings"

	"znile/internal/leadtime"
)

const (
	// BottleneckWaitStage identifies the top wait/stage bottleneck category.
	BottleneckWaitStage = "wait_stage"
	// BottleneckHighRework identifies the high-rework slice category.
	BottleneckHighRework = "high_rework"
	// BottleneckReviewFriction identifies the review-loop friction category.
	BottleneckReviewFriction = "review_friction"
	// BottleneckGateSlowness identifies the slow gate-run category.
	BottleneckGateSlowness = "gate_slowness"
	// BottleneckModelOutlier identifies the model cost/quality outlier category.
	BottleneckModelOutlier = "model_outlier"
	// InboxRoute is the UI hash route for human-wait bottlenecks.
	InboxRoute = "#/inbox"
)

// TicketRoute returns the UI hash route for one non-raft ticket detail view.
func TicketRoute(id string) string {
	return "#/ticket/" + id
}

// BottleneckOffender identifies one ticket contributing to a ranked bottleneck card.
type BottleneckOffender struct {
	TicketID       string  `json:"ticket_id"`
	Route          string  `json:"route"`
	Value          float64 `json:"value"`
	Unit           string  `json:"unit"`
	ListPriceLabel string  `json:"list_price_label,omitempty"`
	Detail         string  `json:"detail,omitempty"`
}

// BottleneckCard describes one ranked SDLC bottleneck with offending tickets and target UI routes.
type BottleneckCard struct {
	Category       string               `json:"category"`
	Title          string               `json:"title"`
	Summary        string               `json:"summary"`
	SliceDimension string               `json:"slice_dimension"`
	SliceKey       string               `json:"slice_key"`
	MetricValue    float64              `json:"metric_value"`
	Unit           string               `json:"unit"`
	ListPriceLabel string               `json:"list_price_label,omitempty"`
	Route          string               `json:"route,omitempty"`
	Tickets        []BottleneckOffender `json:"tickets"`
}

// AnalyzeBottlenecks ranks SDLC bottlenecks across five deterministic categories from in-memory StatsFacts.
func AnalyzeBottlenecks(facts StatsFacts) []BottleneckCard {
	var cards []BottleneckCard
	if card, ok := analyzeWaitStage(facts); ok {
		cards = append(cards, card)
	}
	cards = append(cards, analyzeHighRework(facts)...)
	if card, ok := analyzeReviewFriction(facts); ok {
		cards = append(cards, card)
	}
	if card, ok := analyzeGateSlowness(facts); ok {
		cards = append(cards, card)
	}
	cards = append(cards, analyzeModelOutliers(facts)...)
	return cards
}

func analyzeWaitStage(facts StatsFacts) (BottleneckCard, bool) {
	if facts.LeadTime != nil {
		if b, ok := facts.LeadTime.All.ToSummary().Bottleneck(); ok {
			key := b.Key()
			isHuman := b == leadtime.HumanWait
			var offenders []BottleneckOffender
			for _, tk := range facts.LeadTime.Tickets {
				if isRaftRecord(tk.TicketID, "") || tk.TicketID == "" {
					continue
				}
				sec := tk.Buckets[key]
				if sec <= 0 {
					continue
				}
				route := TicketRoute(tk.TicketID)
				if isHuman {
					route = InboxRoute
				}
				offenders = append(offenders, BottleneckOffender{
					TicketID: tk.TicketID,
					Route:    route,
					Value:    float64(sec),
					Unit:     "seconds",
					Detail:   fmt.Sprintf("%s: %ds", b.String(), sec),
				})
			}
			sort.Slice(offenders, func(i, j int) bool {
				if offenders[i].Value != offenders[j].Value {
					return offenders[i].Value > offenders[j].Value
				}
				return offenders[i].TicketID < offenders[j].TicketID
			})
			cardRoute := ""
			if isHuman {
				cardRoute = InboxRoute
			} else if len(offenders) > 0 {
				cardRoute = offenders[0].Route
			}
			totalSec := facts.LeadTime.All.Buckets[key]
			return BottleneckCard{
				Category:       BottleneckWaitStage,
				Title:          "Top wait/stage bottleneck",
				Summary:        fmt.Sprintf("%s (%ds)", b.String(), totalSec),
				SliceDimension: "leadtime_bucket",
				SliceKey:       key,
				MetricValue:    float64(totalSec),
				Unit:           "seconds",
				Route:          cardRoute,
				Tickets:        offenders,
			}, true
		}
	}

	stageTotals := make(map[string]float64)
	for _, tk := range facts.Tickets {
		if isRaftRecord(tk.TicketID, tk.TicketType) {
			continue
		}
		for st, sec := range tk.StageSeconds {
			if st == "" || sec <= 0 {
				continue
			}
			stageTotals[st] += sec
		}
	}
	bestStage := ""
	bestSum := 0.0
	for st, sum := range stageTotals {
		if sum <= 0 {
			continue
		}
		if bestStage == "" || sum > bestSum || (sum == bestSum && st < bestStage) {
			bestStage = st
			bestSum = sum
		}
	}
	if bestStage == "" {
		return BottleneckCard{}, false
	}
	var offenders []BottleneckOffender
	for _, tk := range facts.Tickets {
		if isRaftRecord(tk.TicketID, tk.TicketType) || tk.TicketID == "" {
			continue
		}
		sec := tk.StageSeconds[bestStage]
		if sec <= 0 {
			continue
		}
		offenders = append(offenders, BottleneckOffender{
			TicketID: tk.TicketID,
			Route:    TicketRoute(tk.TicketID),
			Value:    sec,
			Unit:     "seconds",
			Detail:   fmt.Sprintf("%s: %.0fs", bestStage, sec),
		})
	}
	sort.Slice(offenders, func(i, j int) bool {
		if offenders[i].Value != offenders[j].Value {
			return offenders[i].Value > offenders[j].Value
		}
		return offenders[i].TicketID < offenders[j].TicketID
	})
	cardRoute := ""
	if len(offenders) > 0 {
		cardRoute = offenders[0].Route
	}
	return BottleneckCard{
		Category:       BottleneckWaitStage,
		Title:          "Top wait/stage bottleneck",
		Summary:        fmt.Sprintf("%s (%.0fs)", bestStage, bestSum),
		SliceDimension: "stage",
		SliceKey:       bestStage,
		MetricValue:    bestSum,
		Unit:           "seconds",
		Route:          cardRoute,
		Tickets:        offenders,
	}, true
}

func reworkStepValue(s StepRow) float64 {
	val := float64(s.TokensTotal)
	if val == 0 {
		val = s.AISeconds
	}
	return val
}

func analyzeHighRework(facts StatsFacts) []BottleneckCard {
	dims := []string{"project", "tributary", "model", "stage", "ticket_type"}
	var cards []BottleneckCard
	for _, dim := range dims {
		res, err := QueryFacts(facts, Query{Measure: "rework_pct", Slice: dim, Range: "all"})
		if err != nil {
			continue
		}
		for _, row := range res.Rows {
			if row.ReworkPct == nil || *row.ReworkPct <= 20.0 {
				continue
			}
			tkVal := make(map[string]float64)
			tkSeen := make(map[string]bool)
			for _, s := range facts.Steps {
				if isRaftRecord(s.TicketID, s.TicketType) || s.TicketID == "" {
					continue
				}
				if sliceKey(s, dim, "day") != row.Key {
					continue
				}
				if normalizeReworkKind(s.ReworkKind, s.TicketType) == ReworkFirstPass {
					continue
				}
				tkSeen[s.TicketID] = true
				tkVal[s.TicketID] += reworkStepValue(s)
			}
			offenders := make([]BottleneckOffender, 0, len(tkSeen))
			for id := range tkSeen {
				offenders = append(offenders, BottleneckOffender{
					TicketID: id,
					Route:    TicketRoute(id),
					Value:    tkVal[id],
					Unit:     "tokens",
					Detail:   fmt.Sprintf("%s=%s rework", dim, row.Key),
				})
			}
			sort.Slice(offenders, func(i, j int) bool {
				if offenders[i].Value != offenders[j].Value {
					return offenders[i].Value > offenders[j].Value
				}
				return offenders[i].TicketID < offenders[j].TicketID
			})
			cardRoute := ""
			if len(offenders) > 0 {
				cardRoute = offenders[0].Route
			}
			cards = append(cards, BottleneckCard{
				Category:       BottleneckHighRework,
				Title:          "High rework slice",
				Summary:        fmt.Sprintf("%s %s: %.1f%% rework", dim, row.Key, *row.ReworkPct),
				SliceDimension: dim,
				SliceKey:       row.Key,
				MetricValue:    *row.ReworkPct,
				Unit:           "percent",
				Route:          cardRoute,
				Tickets:        offenders,
			})
		}
	}
	sort.Slice(cards, func(i, j int) bool {
		if cards[i].MetricValue != cards[j].MetricValue {
			return cards[i].MetricValue > cards[j].MetricValue
		}
		if cards[i].SliceDimension != cards[j].SliceDimension {
			return cards[i].SliceDimension < cards[j].SliceDimension
		}
		return cards[i].SliceKey < cards[j].SliceKey
	})
	return cards
}

func analyzeReviewFriction(facts StatsFacts) (BottleneckCard, bool) {
	var matched []TicketLifecycle
	for _, tk := range facts.Tickets {
		if isRaftRecord(tk.TicketID, tk.TicketType) || tk.TicketID == "" {
			continue
		}
		if tk.ReviewRounds >= 3 || tk.SendBacks >= 2 || tk.FindingsTotal >= 5 {
			matched = append(matched, tk)
		}
	}
	if len(matched) == 0 {
		return BottleneckCard{}, false
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].ReviewRounds != matched[j].ReviewRounds {
			return matched[i].ReviewRounds > matched[j].ReviewRounds
		}
		if matched[i].SendBacks != matched[j].SendBacks {
			return matched[i].SendBacks > matched[j].SendBacks
		}
		if matched[i].FindingsTotal != matched[j].FindingsTotal {
			return matched[i].FindingsTotal > matched[j].FindingsTotal
		}
		return matched[i].TicketID < matched[j].TicketID
	})
	offenders := make([]BottleneckOffender, 0, len(matched))
	for _, tk := range matched {
		offenders = append(offenders, BottleneckOffender{
			TicketID: tk.TicketID,
			Route:    TicketRoute(tk.TicketID),
			Value:    float64(tk.ReviewRounds),
			Unit:     "rounds",
			Detail:   fmt.Sprintf("%d rounds, %d send-backs, %d findings", tk.ReviewRounds, tk.SendBacks, tk.FindingsTotal),
		})
	}
	return BottleneckCard{
		Category:       BottleneckReviewFriction,
		Title:          "Review-loop friction",
		Summary:        fmt.Sprintf("%d tickets with high review friction", len(offenders)),
		SliceDimension: "ticket",
		SliceKey:       "review_friction",
		MetricValue:    float64(len(offenders)),
		Unit:           "tickets",
		Route:          offenders[0].Route,
		Tickets:        offenders,
	}, true
}

func analyzeGateSlowness(facts StatsFacts) (BottleneckCard, bool) {
	type gateAgg struct {
		runs int
		sec  float64
	}
	byTicket := make(map[string]*gateAgg)
	for _, s := range facts.Steps {
		if isRaftRecord(s.TicketID, s.TicketType) || s.TicketID == "" {
			continue
		}
		if s.GateRuns <= 0 && s.GateSeconds <= 0 {
			continue
		}
		g := byTicket[s.TicketID]
		if g == nil {
			g = &gateAgg{}
			byTicket[s.TicketID] = g
		}
		g.runs += s.GateRuns
		g.sec += s.GateSeconds
	}
	type ticketMean struct {
		id   string
		mean float64
		runs int
	}
	var eligible []ticketMean
	var means []float64
	for id, g := range byTicket {
		if g.runs <= 0 {
			continue
		}
		m := g.sec / float64(g.runs)
		eligible = append(eligible, ticketMean{id: id, mean: m, runs: g.runs})
		means = append(means, m)
	}
	if len(eligible) == 0 {
		return BottleneckCard{}, false
	}
	threshold := 300.0
	if len(eligible) >= 3 {
		threshold = 2.0 * medianFloat64(means)
	}
	var offenders []BottleneckOffender
	for _, tm := range eligible {
		if tm.mean <= threshold {
			continue
		}
		offenders = append(offenders, BottleneckOffender{
			TicketID: tm.id,
			Route:    TicketRoute(tm.id),
			Value:    tm.mean,
			Unit:     "seconds",
			Detail:   fmt.Sprintf("%.1fs/run across %d runs", tm.mean, tm.runs),
		})
	}
	if len(offenders) == 0 {
		return BottleneckCard{}, false
	}
	sort.Slice(offenders, func(i, j int) bool {
		if offenders[i].Value != offenders[j].Value {
			return offenders[i].Value > offenders[j].Value
		}
		return offenders[i].TicketID < offenders[j].TicketID
	})
	return BottleneckCard{
		Category:       BottleneckGateSlowness,
		Title:          "Slow gate runs",
		Summary:        fmt.Sprintf("%d tickets above %.1fs/run gate threshold", len(offenders), threshold),
		SliceDimension: "ticket",
		SliceKey:       "gate_slowness",
		MetricValue:    offenders[0].Value,
		Unit:           "seconds",
		Route:          offenders[0].Route,
		Tickets:        offenders,
	}, true
}

func analyzeModelOutliers(facts StatsFacts) []BottleneckCard {
	type ticketStats struct {
		hasPrice bool
		listUSD  float64
		findings int
	}
	byModel := make(map[string]map[string]*ticketStats)
	for _, s := range facts.Steps {
		if isRaftRecord(s.TicketID, s.TicketType) || s.TicketID == "" {
			continue
		}
		model := strings.TrimSpace(s.Model)
		if model == "" {
			continue
		}
		m := byModel[model]
		if m == nil {
			m = make(map[string]*ticketStats)
			byModel[model] = m
		}
		ts := m[s.TicketID]
		if ts == nil {
			ts = &ticketStats{}
			m[s.TicketID] = ts
		}
		if s.ListUSD != nil {
			ts.hasPrice = true
			ts.listUSD += *s.ListUSD
		}
		ts.findings += s.Findings
	}

	costMeans := make(map[string]float64)
	var costVals []float64
	qualMeans := make(map[string]float64)
	var qualVals []float64

	for model, tks := range byModel {
		pricedCount := 0
		pricedSum := 0.0
		findingsSum := 0
		for _, ts := range tks {
			if ts.hasPrice {
				pricedCount++
				pricedSum += ts.listUSD
			}
			findingsSum += ts.findings
		}
		if pricedCount >= 2 {
			mc := pricedSum / float64(pricedCount)
			costMeans[model] = mc
			costVals = append(costVals, mc)
		}
		if len(tks) >= 2 {
			mq := float64(findingsSum) / float64(len(tks))
			qualMeans[model] = mq
			qualVals = append(qualVals, mq)
		}
	}

	hasCostComp := len(costVals) >= 2
	hasQualComp := len(qualVals) >= 2
	medCost := 0.0
	if hasCostComp {
		medCost = medianFloat64(costVals)
	}
	medQual := 0.0
	if hasQualComp {
		medQual = medianFloat64(qualVals)
	}

	var cards []BottleneckCard
	for model, tks := range byModel {
		mc, hasMC := costMeans[model]
		mq, hasMQ := qualMeans[model]
		costOutlier := hasCostComp && hasMC && mc > 2.0*medCost
		qualOutlier := hasQualComp && hasMQ && mq > 2.0*medQual
		if !costOutlier && !qualOutlier {
			continue
		}

		type cand struct {
			id       string
			hasPrice bool
			listUSD  float64
			findings int
		}
		var cands []cand
		for id, ts := range tks {
			aboveCost := costOutlier && ts.hasPrice && ts.listUSD > medCost
			aboveQual := qualOutlier && float64(ts.findings) > medQual
			if aboveCost || aboveQual {
				cands = append(cands, cand{id: id, hasPrice: ts.hasPrice, listUSD: ts.listUSD, findings: ts.findings})
			}
		}
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].listUSD != cands[j].listUSD {
				return cands[i].listUSD > cands[j].listUSD
			}
			if cands[i].findings != cands[j].findings {
				return cands[i].findings > cands[j].findings
			}
			return cands[i].id < cands[j].id
		})

		offenders := make([]BottleneckOffender, 0, len(cands))
		metricVal := mq
		unit := "findings"
		priceLabel := ""
		summary := fmt.Sprintf("%s: %.1f findings/ticket (median %.1f)", model, mq, medQual)
		if costOutlier && qualOutlier {
			metricVal = mc
			unit = "USD (list price)"
			priceLabel = ListPriceLabel
			summary = fmt.Sprintf("%s: $%.2f/ticket (%s, median $%.2f); %.1f findings/ticket (median %.1f)", model, mc, ListPriceLabel, medCost, mq, medQual)
		} else if costOutlier {
			metricVal = mc
			unit = "USD (list price)"
			priceLabel = ListPriceLabel
			summary = fmt.Sprintf("%s: $%.2f/ticket (%s, median $%.2f)", model, mc, ListPriceLabel, medCost)
		}
		for _, c := range cands {
			val := float64(c.findings)
			offUnit := "findings"
			offPriceLabel := ""
			detail := fmt.Sprintf("%d findings", c.findings)
			if costOutlier && c.hasPrice {
				val = c.listUSD
				offUnit = "USD (list price)"
				offPriceLabel = ListPriceLabel
				detail = fmt.Sprintf("$%.2f (%s), %d findings", c.listUSD, ListPriceLabel, c.findings)
			}
			offenders = append(offenders, BottleneckOffender{
				TicketID:       c.id,
				Route:          TicketRoute(c.id),
				Value:          val,
				Unit:           offUnit,
				ListPriceLabel: offPriceLabel,
				Detail:         detail,
			})
		}
		cardRoute := ""
		if len(offenders) > 0 {
			cardRoute = offenders[0].Route
		}
		cards = append(cards, BottleneckCard{
			Category:       BottleneckModelOutlier,
			Title:          "Model cost/quality outlier",
			Summary:        summary,
			SliceDimension: "model",
			SliceKey:       model,
			MetricValue:    metricVal,
			Unit:           unit,
			ListPriceLabel: priceLabel,
			Route:          cardRoute,
			Tickets:        offenders,
		})
	}
	sort.Slice(cards, func(i, j int) bool {
		if cards[i].MetricValue != cards[j].MetricValue {
			return cards[i].MetricValue > cards[j].MetricValue
		}
		return cards[i].SliceKey < cards[j].SliceKey
	})
	return cards
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	n := len(cp)
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2.0
}
