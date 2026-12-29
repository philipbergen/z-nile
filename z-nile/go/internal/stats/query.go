package stats

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

func isRaftRecord(id, ticketType string) bool {
	return ticketType == "raft" || (len(id) > 0 && id[0] == 'R')
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func isRaftTerm(s string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(s)), "raft")
}

func normalizeReworkKind(k, ticketType string) string {
	switch k {
	case ReworkFirstPass, ReworkReviewFinding, ReworkSendBack, ReworkDefect:
		return k
	default:
		if ticketType == "defect" {
			return ReworkDefect
		}
		return ReworkFirstPass
	}
}

func normalizeWorkProfile(p string) string {
	if strings.TrimSpace(p) == "" {
		return "none"
	}
	return strings.TrimSpace(p)
}

func isDollarMeasure(m string) bool {
	return m == "list_usd" || m == "cost_per_landed_line"
}

func measureUnit(m string) string {
	switch m {
	case "list_usd":
		return "USD (list price)"
	case "cost_per_landed_line":
		return "USD/line (list price)"
	case "tokens_in", "tokens_out", "tokens_cached", "tokens_total":
		return "tokens"
	case "ai_seconds", "wall_seconds", "gate_seconds", "idea_to_landed_seconds", "stage_seconds", "owner_wait_seconds", "worker_wait_seconds":
		return "seconds"
	case "lines_added", "lines_removed", "lines_changed":
		return "lines"
	case "cache_hit_pct", "rework_pct", "first_round_finding_share", "unchanged_guess_share":
		return "percent"
	default:
		return "count"
	}
}

func splitIntEven(total, n, idx int) int {
	base := total / n
	if idx < total%n {
		return base + 1
	}
	return base
}

func splitInt64Even(total int64, n, idx int) int64 {
	base := total / int64(n)
	if int64(idx) < total%int64(n) {
		return base + 1
	}
	return base
}

// BuildFacts builds a normalized StatsFacts snapshot, dropping all raft records and attributing defect rework targets.
func BuildFacts(now float64, commit string, steps []StepRow, tickets []TicketLifecycle) StatsFacts {
	cleanTickets := make([]TicketLifecycle, 0, len(tickets))
	fixesByID := make(map[string][]string, len(tickets))
	ticketByID := make(map[string]TicketLifecycle, len(tickets))
	for _, tk := range tickets {
		if isRaftRecord(tk.TicketID, tk.TicketType) {
			continue
		}
		cp := tk
		if cp.StageSeconds != nil {
			m := make(map[string]float64, len(cp.StageSeconds))
			for k, v := range cp.StageSeconds {
				m[k] = v
			}
			cp.StageSeconds = m
		}
		if len(cp.Fixes) > 0 {
			cleanFixes := make([]string, 0, len(cp.Fixes))
			for _, f := range cp.Fixes {
				f = strings.TrimSpace(f)
				if f != "" && !isRaftRecord(f, "") {
					cleanFixes = append(cleanFixes, f)
				}
			}
			sort.Strings(cleanFixes)
			cp.Fixes = cleanFixes
			fixesByID[cp.TicketID] = cleanFixes
		}
		cleanTickets = append(cleanTickets, cp)
		ticketByID[cp.TicketID] = cp
	}
	sort.Slice(cleanTickets, func(i, j int) bool {
		return cleanTickets[i].TicketID < cleanTickets[j].TicketID
	})

	cleanSteps := make([]StepRow, 0, len(steps))
	for _, s := range steps {
		if isRaftRecord(s.TicketID, s.TicketType) {
			continue
		}
		cp := s
		cp.WorkProfile = normalizeWorkProfile(cp.WorkProfile)
		cp.ReworkKind = normalizeReworkKind(cp.ReworkKind, cp.TicketType)
		if cp.TokensTotal == 0 && (cp.TokensIn > 0 || cp.TokensOut > 0 || cp.TokensCached > 0) {
			cp.TokensTotal = cp.TokensIn + cp.TokensOut + cp.TokensCached
		}
		if cp.LinesChanged == 0 && (cp.LinesAdded > 0 || cp.LinesRemoved > 0) {
			cp.LinesChanged = cp.LinesAdded + cp.LinesRemoved
		}
		if cp.ReworkKind == ReworkDefect && len(cp.CausalTargets) == 0 {
			if fixes, ok := fixesByID[cp.TicketID]; ok && len(fixes) > 0 {
				cp.CausalTargets = append([]string(nil), fixes...)
			}
		}
		if cp.Epoch == 0 && cp.When != "" {
			if ep, ok := parseWhenEpoch(cp.When); ok {
				cp.Epoch = ep
			}
		}
		if cp.ReworkKind == ReworkDefect && len(cp.CausalTargets) > 0 {
			n := len(cp.CausalTargets)
			for i, targetID := range cp.CausalTargets {
				sp := cp
				sp.TicketID = targetID
				sp.CausalTargets = append([]string(nil), cp.CausalTargets...)
				if tk, ok := ticketByID[targetID]; ok {
					sp.TicketType = tk.TicketType
					sp.Risk = tk.Risk
					sp.Tributary = tk.Tributary
					sp.Project = tk.Project
					sp.Landed = tk.Landed
				}
				if cp.ListUSD != nil {
					v := *cp.ListUSD / float64(n)
					sp.ListUSD = &v
				}
				sp.TokensIn = splitInt64Even(cp.TokensIn, n, i)
				sp.TokensOut = splitInt64Even(cp.TokensOut, n, i)
				sp.TokensCached = splitInt64Even(cp.TokensCached, n, i)
				sp.TokensTotal = splitInt64Even(cp.TokensTotal, n, i)
				sp.AISeconds = cp.AISeconds / float64(n)
				sp.WallSeconds = cp.WallSeconds / float64(n)
				sp.GateSeconds = cp.GateSeconds / float64(n)
				sp.LinesAdded = splitIntEven(cp.LinesAdded, n, i)
				sp.LinesRemoved = splitIntEven(cp.LinesRemoved, n, i)
				sp.LinesChanged = splitIntEven(cp.LinesChanged, n, i)
				sp.ReviewRounds = splitIntEven(cp.ReviewRounds, n, i)
				sp.Findings = splitIntEven(cp.Findings, n, i)
				sp.FirstRoundFindings = splitIntEven(cp.FirstRoundFindings, n, i)
				sp.Guesses = splitIntEven(cp.Guesses, n, i)
				sp.UnchangedGuesses = splitIntEven(cp.UnchangedGuesses, n, i)
				sp.SendBacks = splitIntEven(cp.SendBacks, n, i)
				sp.GateRuns = splitIntEven(cp.GateRuns, n, i)
				sp.Landings = splitIntEven(cp.Landings, n, i)
				cleanSteps = append(cleanSteps, sp)
			}
			continue
		}
		cleanSteps = append(cleanSteps, cp)
	}
	sort.Slice(cleanSteps, func(i, j int) bool {
		if cleanSteps[i].Epoch != cleanSteps[j].Epoch {
			return cleanSteps[i].Epoch < cleanSteps[j].Epoch
		}
		return cleanSteps[i].TicketID < cleanSteps[j].TicketID
	})

	return StatsFacts{
		Version: FactsVersion,
		At:      now,
		Commit:  commit,
		Steps:   cleanSteps,
		Tickets: cleanTickets,
	}
}

func parseWhenEpoch(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, lay := range layouts {
		if t, err := time.Parse(lay, s); err == nil {
			return float64(t.UTC().Unix()), true
		}
	}
	return 0, false
}

func parseBound(s string, endOfDay bool) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return float64(t.UTC().Unix()), nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return float64(t.UTC().Unix()), nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		t = t.UTC()
		if endOfDay {
			t = t.Add(24*time.Hour - time.Second)
		}
		return float64(t.Unix()), nil
	}
	return 0, fmt.Errorf("invalid date bound %q: use YYYY-MM-DD or RFC3339", s)
}

func rangeBounds(nowEpoch float64, r, from, to string) (minEpoch, maxEpoch float64, ok bool, err error) {
	if from != "" || to != "" {
		if from != "" {
			lo, e := parseBound(from, false)
			if e != nil {
				return 0, 0, false, e
			}
			minEpoch = lo
		}
		if to != "" {
			hi, e := parseBound(to, true)
			if e != nil {
				return 0, 0, false, e
			}
			maxEpoch = hi
		}
		if from != "" && to != "" && minEpoch > maxEpoch {
			return 0, 0, false, fmt.Errorf("invalid range: from (%s) is after to (%s)", from, to)
		}
		return minEpoch, maxEpoch, true, nil
	}
	if r == "" || r == "all" {
		return 0, 0, false, nil
	}
	if !containsStr(Ranges, r) {
		return 0, 0, false, fmt.Errorf("unknown range %q; allowed: %s", r, strings.Join(Ranges, ", "))
	}
	now := time.Unix(int64(nowEpoch), 0).UTC()
	if nowEpoch <= 0 {
		now = time.Now().UTC()
	}
	var start time.Time
	switch r {
	case "24h":
		start = now.Add(-24 * time.Hour)
	case "7d":
		start = now.AddDate(0, 0, -7)
	case "30d":
		start = now.AddDate(0, 0, -30)
	case "90d":
		start = now.AddDate(0, 0, -90)
	case "1y", "12mo":
		start = addMonthsClamp(now, -12)
	case "week":
		wd := int(now.Weekday())
		if wd == 0 {
			wd = 7
		}
		start = time.Date(now.Year(), now.Month(), now.Day()-(wd-1), 0, 0, 0, 0, time.UTC)
	case "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	case "quarter":
		qMonth := ((int(now.Month())-1)/3)*3 + 1
		start = time.Date(now.Year(), time.Month(qMonth), 1, 0, 0, 0, 0, time.UTC)
	case "half":
		hMonth := 1
		if now.Month() >= 7 {
			hMonth = 7
		}
		start = time.Date(now.Year(), time.Month(hMonth), 1, 0, 0, 0, 0, time.UTC)
	case "year", "ytd":
		start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "6mo":
		start = addMonthsClamp(now, -6)
	case "2year":
		start = addMonthsClamp(now, -24)
	case "3year":
		start = addMonthsClamp(now, -36)
	case "custom":
		return 0, 0, false, nil
	}
	return float64(start.Unix()), float64(now.Unix()), true, nil
}

func addMonthsClamp(t time.Time, months int) time.Time {
	y := t.Year()
	m := int(t.Month()) + months
	for m <= 0 {
		m += 12
		y--
	}
	for m > 12 {
		m -= 12
		y++
	}
	last := daysInMonth(y, time.Month(m))
	d := t.Day()
	if d > last {
		d = last
	}
	return time.Date(y, time.Month(m), d, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

func daysInMonth(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func validateQuery(q *Query) error {
	if q.Measure == "" {
		q.Measure = "tokens_total"
	}
	if q.DivideBy == "" {
		q.DivideBy = "none"
	}
	if q.Slice == "" {
		q.Slice = "stage"
	}
	if q.TimeBucket == "" {
		q.TimeBucket = "day"
	}
	if q.Range == "" {
		q.Range = "30d"
	}
	if isRaftTerm(q.Measure) || isRaftTerm(q.Slice) || isRaftTerm(q.DivideBy) {
		return fmt.Errorf("%s", RaftRefusal)
	}
	if !containsStr(Measures, q.Measure) {
		return fmt.Errorf("unknown measure %q; allowed: %s", q.Measure, strings.Join(Measures, ", "))
	}
	if !containsStr(Slices, q.Slice) {
		return fmt.Errorf("unknown slice %q; allowed: %s", q.Slice, strings.Join(Slices, ", "))
	}
	if !containsStr(TimeBuckets, q.TimeBucket) {
		return fmt.Errorf("unknown time_bucket %q; allowed: %s", q.TimeBucket, strings.Join(TimeBuckets, ", "))
	}
	if !containsStr(DivideByModes, q.DivideBy) {
		return fmt.Errorf("unknown divide_by %q; allowed: %s", q.DivideBy, strings.Join(DivideByModes, ", "))
	}
	if !containsStr(Ranges, q.Range) {
		return fmt.Errorf("unknown range %q; allowed: %s", q.Range, strings.Join(Ranges, ", "))
	}
	return nil
}

func bucketKey(s StepRow, bucket string) string {
	var t time.Time
	if s.Epoch > 0 {
		t = time.Unix(int64(s.Epoch), 0).UTC()
	} else if ep, ok := parseWhenEpoch(s.When); ok {
		t = time.Unix(int64(ep), 0).UTC()
	} else {
		return "unknown"
	}
	switch bucket {
	case "hour":
		return t.Format("2006-01-02 15:00")
	case "week":
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case "month":
		return t.Format("2006-01")
	case "year":
		return t.Format("2006")
	default:
		return t.Format("2006-01-02")
	}
}

func sliceKey(s StepRow, slice, bucket string) string {
	switch slice {
	case "time":
		return bucketKey(s, bucket)
	case "ticket_type":
		if s.TicketType == "" {
			return "unknown"
		}
		return s.TicketType
	case "risk":
		if s.Risk == "" {
			return "unknown"
		}
		return s.Risk
	case "tributary":
		if s.Tributary == "" {
			return "none"
		}
		return s.Tributary
	case "project":
		if s.Project == "" {
			return "unknown"
		}
		return s.Project
	case "stage":
		if s.Stage == "" {
			return "unknown"
		}
		return s.Stage
	case "model":
		if s.Model == "" {
			return "none"
		}
		return s.Model
	case "alias":
		if s.Alias == "" {
			return "none"
		}
		return s.Alias
	case "cli":
		if s.CLI == "" {
			return "none"
		}
		return s.CLI
	case "worker":
		if s.Worker == "" {
			return "none"
		}
		return s.Worker
	case "pass_kind":
		return normalizeReworkKind(s.ReworkKind, s.TicketType)
	case "skills_sha":
		if s.SkillsSHA == "" {
			return "none"
		}
		return s.SkillsSHA
	case "work_profile":
		return normalizeWorkProfile(s.WorkProfile)
	default:
		return "unknown"
	}
}

func stepValue(s StepRow, measure string) (val float64, present bool) {
	switch measure {
	case "list_usd":
		if s.ListUSD == nil {
			return 0, false
		}
		return *s.ListUSD, true
	case "tokens_in":
		return float64(s.TokensIn), true
	case "tokens_out":
		return float64(s.TokensOut), true
	case "tokens_cached":
		return float64(s.TokensCached), true
	case "tokens_total":
		return float64(s.TokensTotal), true
	case "ai_seconds":
		return s.AISeconds, true
	case "wall_seconds":
		return s.WallSeconds, true
	case "gate_seconds":
		return s.GateSeconds, true
	case "lines_added":
		return float64(s.LinesAdded), true
	case "lines_removed":
		return float64(s.LinesRemoved), true
	case "lines_changed":
		return float64(s.LinesChanged), true
	case "review_rounds":
		return float64(s.ReviewRounds), true
	case "findings":
		return float64(s.Findings), true
	case "guesses":
		return float64(s.Guesses), true
	case "send_backs":
		return float64(s.SendBacks), true
	case "gate_runs":
		return float64(s.GateRuns), true
	case "landings":
		return float64(s.Landings), true
	default:
		return 0, false
	}
}

func isAdditiveMeasure(m string) bool {
	switch m {
	case "list_usd", "tokens_in", "tokens_out", "tokens_cached", "tokens_total",
		"ai_seconds", "wall_seconds", "gate_seconds",
		"lines_added", "lines_removed", "lines_changed",
		"review_rounds", "findings", "guesses", "send_backs", "gate_runs", "landings":
		return true
	default:
		return false
	}
}

func finitePtr(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func pctPtr(num, den float64) *float64 {
	if den <= 0 {
		return nil
	}
	return finitePtr(100.0 * num / den)
}

func timeSpanUnits(steps []StepRow, unit string) float64 {
	if len(steps) == 0 {
		return 0
	}
	var lo, hi float64
	has := false
	for _, s := range steps {
		if s.Epoch <= 0 {
			continue
		}
		if !has || s.Epoch < lo {
			lo = s.Epoch
		}
		if !has || s.Epoch > hi {
			hi = s.Epoch
		}
		has = true
	}
	if !has {
		return 0
	}
	span := hi - lo
	if span < 1 {
		return 1
	}
	switch unit {
	case "hour":
		return math.Max(1, span/3600.0)
	case "day":
		return math.Max(1, span/86400.0)
	case "week":
		return math.Max(1, span/(7*86400.0))
	case "month":
		return math.Max(1, span/(30*86400.0))
	case "year":
		return math.Max(1, span/(365*86400.0))
	default:
		return 1
	}
}

type accum struct {
	key            string
	rawTotal       float64
	firstPass      float64
	rework         ReworkBreakdown
	tokensIn       int64
	tokensCached   int64
	listUSD        float64
	listUSDCount   int
	listUSDMissing int
	landedUSD      float64
	landedUSDCount int
	landedLines    int
	featureTickets map[string]bool
	choreTickets   map[string]bool
	defectTickets  map[string]bool
	allTickets     map[string]bool
	steps          []StepRow
}

func newAccum(key string) *accum {
	return &accum{
		key:            key,
		featureTickets: make(map[string]bool),
		choreTickets:   make(map[string]bool),
		defectTickets:  make(map[string]bool),
		allTickets:     make(map[string]bool),
	}
}

func (a *accum) addStep(s StepRow, measure string) {
	a.steps = append(a.steps, s)
	a.tokensIn += s.TokensIn
	a.tokensCached += s.TokensCached
	if s.ListUSD != nil {
		a.listUSD += *s.ListUSD
		a.listUSDCount++
		if s.Landed {
			a.landedUSD += *s.ListUSD
			a.landedUSDCount++
		}
	} else {
		a.listUSDMissing++
	}
	if s.Landed {
		a.landedLines += s.LinesChanged
	}
	if s.TicketID != "" {
		a.allTickets[s.TicketID] = true
		switch s.TicketType {
		case "feature":
			a.featureTickets[s.TicketID] = true
		case "chore":
			a.choreTickets[s.TicketID] = true
		case "defect":
			a.defectTickets[s.TicketID] = true
		}
	}
	val, present := stepValue(s, measure)
	if !present && !isAdditiveMeasure(measure) {
		// For derived ratio measures, track rework breakdown using tokens_total so rework_pct is meaningful.
		val = float64(s.TokensTotal)
		if val == 0 {
			val = s.AISeconds
		}
		present = val > 0
	}
	if !present {
		return
	}
	a.rawTotal += val
	kind := normalizeReworkKind(s.ReworkKind, s.TicketType)
	switch kind {
	case ReworkReviewFinding:
		a.rework.ReviewFinding += val
		a.rework.Total += val
	case ReworkSendBack:
		a.rework.SendBack += val
		a.rework.Total += val
	case ReworkDefect:
		a.rework.Defect += val
		a.rework.Total += val
	default:
		a.firstPass += val
	}
}

func (a *accum) denominator(divideBy string) float64 {
	switch divideBy {
	case "", "none":
		return 1
	case "hour", "day", "week", "month", "year":
		return timeSpanUnits(a.steps, divideBy)
	case "ticket_feature":
		return float64(len(a.featureTickets))
	case "ticket_chore":
		return float64(len(a.choreTickets))
	case "ticket_defect":
		return float64(len(a.defectTickets))
	case "ticket_all":
		return float64(len(a.allTickets))
	case "landed_line":
		return float64(a.landedLines)
	default:
		return 1
	}
}

func (a *accum) valuePtr(measure, divideBy string, quality qualityStats) *float64 {
	switch measure {
	case "tickets_feature":
		return divPtr(float64(len(a.featureTickets)), a.denominator(divideBy))
	case "tickets_chore":
		return divPtr(float64(len(a.choreTickets)), a.denominator(divideBy))
	case "tickets_defect":
		return divPtr(float64(len(a.defectTickets)), a.denominator(divideBy))
	case "cache_hit_pct":
		return pctPtr(float64(a.tokensCached), float64(a.tokensIn+a.tokensCached))
	case "rework_pct":
		return pctPtr(a.rework.Total, a.firstPass+a.rework.Total)
	case "cost_per_landed_line":
		if a.landedUSDCount == 0 || a.landedLines == 0 {
			return nil
		}
		return finitePtr(a.landedUSD / float64(a.landedLines))
	case "first_round_finding_share":
		return quality.firstRoundShare
	case "unchanged_guess_share":
		return quality.unchangedGuessShare
	case "idea_to_landed_seconds":
		return quality.ideaToLandedMean
	case "owner_wait_seconds":
		return finitePtr(quality.ownerWait)
	case "worker_wait_seconds":
		return finitePtr(quality.workerWait)
	case "stage_seconds":
		sum := 0.0
		for _, v := range quality.stageSeconds {
			sum += v
		}
		return divPtr(sum, a.denominator(divideBy))
	case "list_usd":
		if a.listUSDCount == 0 {
			return nil
		}
		return divPtr(a.rawTotal, a.denominator(divideBy))
	default:
		return divPtr(a.rawTotal, a.denominator(divideBy))
	}
}

func divPtr(num, den float64) *float64 {
	if den <= 0 {
		return nil
	}
	return finitePtr(num / den)
}

type qualityStats struct {
	ideaToLandedMean    *float64
	stageSeconds        map[string]float64
	ownerWait           float64
	workerWait          float64
	firstRoundShare     *float64
	unchangedGuessShare *float64
}

func computeQuality(tickets []TicketLifecycle) qualityStats {
	qs := qualityStats{stageSeconds: make(map[string]float64)}
	var itlSum float64
	var itlCount int
	var r1Sum, totFindings, gUnchanged, gTotal int
	for _, tk := range tickets {
		if tk.IdeaToLandedSeconds != nil {
			itlSum += *tk.IdeaToLandedSeconds
			itlCount++
		}
		for st, sec := range tk.StageSeconds {
			qs.stageSeconds[st] += sec
		}
		qs.ownerWait += tk.OwnerWaitSeconds
		qs.workerWait += tk.WorkerWaitSeconds
		r1Sum += tk.FindingsRound1
		totFindings += tk.FindingsTotal
		gUnchanged += tk.GuessesUnchanged
		gTotal += tk.GuessesTotal
	}
	if itlCount > 0 {
		qs.ideaToLandedMean = finitePtr(itlSum / float64(itlCount))
	}
	qs.firstRoundShare = pctPtr(float64(r1Sum), float64(totFindings))
	qs.unchangedGuessShare = pctPtr(float64(gUnchanged), float64(gTotal))
	return qs
}

// QueryFacts runs a validated Query over facts and returns the aggregated QueryResult.
func QueryFacts(facts StatsFacts, q Query) (QueryResult, error) {
	if err := validateQuery(&q); err != nil {
		return QueryResult{}, err
	}
	lo, hi, hasBounds, err := rangeBounds(facts.At, q.Range, q.From, q.To)
	if err != nil {
		return QueryResult{}, err
	}
	idFilter := make(map[string]bool, len(q.TicketIDs))
	for _, id := range q.TicketIDs {
		id = strings.TrimSpace(id)
		if id != "" && !isRaftRecord(id, "") {
			idFilter[id] = true
		}
	}
	hasIDFilter := len(q.TicketIDs) > 0

	ticketState := make(map[string]string, len(facts.Tickets))
	filteredTickets := make([]TicketLifecycle, 0, len(facts.Tickets))
	for _, tk := range facts.Tickets {
		if isRaftRecord(tk.TicketID, tk.TicketType) {
			continue
		}
		ticketState[tk.TicketID] = tk.State
		if hasIDFilter && !idFilter[tk.TicketID] {
			continue
		}
		if q.Project != "" && tk.Project != q.Project {
			continue
		}
		if q.Tributary != "" && tk.Tributary != q.Tributary {
			continue
		}
		if q.State != "" && tk.State != q.State {
			continue
		}
		filteredTickets = append(filteredTickets, tk)
	}

	totalAcc := newAccum("all")
	byKey := make(map[string]*accum)
	for _, s := range facts.Steps {
		if isRaftRecord(s.TicketID, s.TicketType) {
			continue
		}
		if hasIDFilter && !idFilter[s.TicketID] {
			continue
		}
		if q.Project != "" && s.Project != q.Project {
			continue
		}
		if q.Tributary != "" && s.Tributary != q.Tributary {
			continue
		}
		if q.State != "" && ticketState[s.TicketID] != q.State {
			continue
		}
		if hasBounds {
			if s.Epoch <= 0 {
				continue
			}
			if lo > 0 && s.Epoch < lo {
				continue
			}
			if hi > 0 && s.Epoch > hi {
				continue
			}
		}
		totalAcc.addStep(s, q.Measure)
		key := sliceKey(s, q.Slice, q.TimeBucket)
		a, ok := byKey[key]
		if !ok {
			a = newAccum(key)
			byKey[key] = a
		}
		a.addStep(s, q.Measure)
	}

	quality := computeQuality(filteredTickets)
	ticketByID := make(map[string]TicketLifecycle, len(filteredTickets))
	for _, tk := range filteredTickets {
		ticketByID[tk.TicketID] = tk
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	rows := make([]SliceRow, 0, len(keys))
	for _, k := range keys {
		a := byKey[k]
		sliceTickets := make([]TicketLifecycle, 0, len(a.allTickets))
		for id := range a.allTickets {
			if tk, ok := ticketByID[id]; ok {
				sliceTickets = append(sliceTickets, tk)
			}
		}
		sliceQuality := computeQuality(sliceTickets)
		rows = append(rows, SliceRow{
			Key:            k,
			Value:          a.valuePtr(q.Measure, q.DivideBy, sliceQuality),
			RawTotal:       a.rawTotal,
			FirstPass:      a.firstPass,
			Rework:         a.rework,
			ReworkPct:      pctPtr(a.rework.Total, a.firstPass+a.rework.Total),
			CacheHitPct:    pctPtr(float64(a.tokensCached), float64(a.tokensIn+a.tokensCached)),
			ListUSDCount:   a.listUSDCount,
			ListUSDMissing: a.listUSDMissing,
			TicketsFeature: len(a.featureTickets),
			TicketsChore:   len(a.choreTickets),
			TicketsDefect:  len(a.defectTickets),
		})
	}

	var cpl *float64
	if totalAcc.landedUSDCount > 0 && totalAcc.landedLines > 0 {
		cpl = finitePtr(totalAcc.landedUSD / float64(totalAcc.landedLines))
	}
	label := ""
	if isDollarMeasure(q.Measure) {
		label = ListPriceLabel
	}
	return QueryResult{
		Measure:                q.Measure,
		DivideBy:               q.DivideBy,
		Slice:                  q.Slice,
		TimeBucket:             q.TimeBucket,
		Range:                  q.Range,
		Unit:                   measureUnit(q.Measure),
		ListPriceLabel:         label,
		Total:                  totalAcc.valuePtr(q.Measure, q.DivideBy, quality),
		FirstPass:              totalAcc.firstPass,
		Rework:                 totalAcc.rework,
		ReworkPct:              pctPtr(totalAcc.rework.Total, totalAcc.firstPass+totalAcc.rework.Total),
		CacheHitPct:            pctPtr(float64(totalAcc.tokensCached), float64(totalAcc.tokensIn+totalAcc.tokensCached)),
		CostPerLandedLine:      cpl,
		IdeaToLandedMeanSec:    quality.ideaToLandedMean,
		StageSeconds:           quality.stageSeconds,
		OwnerWaitSeconds:       quality.ownerWait,
		WorkerWaitSeconds:      quality.workerWait,
		FirstRoundFindingShare: quality.firstRoundShare,
		UnchangedGuessShare:    quality.unchangedGuessShare,
		ListUSDCount:           totalAcc.listUSDCount,
		ListUSDMissing:         totalAcc.listUSDMissing,
		Rows:                   rows,
	}, nil
}
