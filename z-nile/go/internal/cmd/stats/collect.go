// Package stats implements the `./zn stats` explorer command, facts collector, and saved-view helpers.
package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/leadfacts"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/outcomefacts"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/trustfacts"
	"znile/internal/fsx"
	"znile/internal/leadtime"
	"znile/internal/outcomes"
	"znile/internal/projects"
	st "znile/internal/stats"
	"znile/internal/store"
	"znile/internal/trust"
)

const maxEventsBytes = 16 << 20

var (
	reviewFileRe  = regexp.MustCompile(`^(design-review|review|final-review)-(\d{3})\.md$`)
	findingHeadRe = regexp.MustCompile(`(?m)^###\s+F\d+\b`)
	guessLineRe   = regexp.MustCompile(`(?m)^-\s+G\d+\b`)
	reworkLineRe  = regexp.MustCompile(`(?m)^-\s+W\d+\b`)
	reworkGuessRe = regexp.MustCompile(`guess:\s*(G\d+)`)
	provRowRe     = regexp.MustCompile(`^\|\s*(\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(?::\d{2})?(?:Z)?)\s*\|\s*([^|]+?)\s*\|\s*([^|]+?)\s*\|`)
)

// Collect reads non-raft tickets across all registered projects in root and builds a StatsFacts snapshot.
func Collect(ctx context.Context, root string, env []string) (st.StatsFacts, error) {
	reg, err := projects.Load(root)
	if err != nil {
		return st.StatsFacts{}, err
	}
	now := float64(time.Now().UTC().Unix())
	headFull := ""
	headShort := ""
	if out, _, code, gerr := cli.GitRun(ctx, root, env, "rev-parse", "HEAD"); gerr == nil && code == 0 {
		headFull = strings.TrimSpace(out)
		if len(headFull) >= 12 {
			headShort = headFull[:12]
		} else {
			headShort = headFull
		}
	}
	doneDays := spendutil.HistoryDoneDays(ctx, root, env)
	defaultSkills := spendutil.SkillsSHA(ctx, root, env)

	var steps []st.StepRow
	var tickets []st.TicketLifecycle
	var doneCount int
	var doneMaxMtime int64

	stateDirs := []struct {
		sub   string
		state string
	}{
		{"issues", "backlog"},
		{filepath.Join("issues", "active"), "active"},
		{filepath.Join("issues", "done"), "done"},
		{filepath.Join("issues", "closed"), "closed"},
	}

	for _, proj := range reg.Projects {
		if proj.Root == "" {
			continue
		}
		for _, sd := range stateDirs {
			base := filepath.Join(root, filepath.FromSlash(proj.Root), sd.sub)
			entries, rerr := os.ReadDir(base)
			if rerr != nil {
				continue
			}
			for _, ent := range entries {
				if !ent.IsDir() {
					continue
				}
				id := ent.Name()
				if !store.IsIssueID(id) || strings.HasPrefix(id, "R") {
					continue
				}
				dir := filepath.Join(base, id)
				docPath := filepath.Join(dir, id+".md")
				rawDoc, derr := os.ReadFile(docPath)
				if derr != nil {
					continue
				}
				fm := parseSimpleFront(string(rawDoc))
				docType := fm["type"]
				if docType == "raft" {
					continue
				}
				if docType == "" {
					switch id[0] {
					case 'd':
						docType = "defect"
					case 'c':
						docType = "chore"
					default:
						docType = "feature"
					}
				}
				risk := fm["risk"]
				if risk == "" {
					risk = "normal"
				}
				trib := fm["tributary"]
				fixes := parseIDList(fm["fixes"])
				landed := sd.state == "done"
				if landed {
					doneCount++
					if info, ierr := ent.Info(); ierr == nil && info.ModTime().UnixNano() > doneMaxMtime {
						doneMaxMtime = info.ModTime().UnixNano()
					}
				}

				rRounds, fTotal, fRound1 := readReviewStats(dir)
				gTotal, gUnchanged, sendBacks := readGuessAndReworkStats(dir)
				itlSec, stageSec, ownerWait, workerWait := readProvenanceLifecycle(dir, fm["created"], doneDays[id], landed)

				tickets = append(tickets, st.TicketLifecycle{
					TicketID:            id,
					TicketType:          docType,
					Risk:                risk,
					Tributary:           trib,
					Project:             proj.Name,
					State:               sd.state,
					Landed:              landed,
					Fixes:               fixes,
					IdeaToLandedSeconds: itlSec,
					StageSeconds:        stageSec,
					OwnerWaitSeconds:    ownerWait,
					WorkerWaitSeconds:   workerWait,
					ReviewRounds:        rRounds,
					FindingsTotal:       fTotal,
					FindingsRound1:      fRound1,
					GuessesTotal:        gTotal,
					GuessesUnchanged:    gUnchanged,
					SendBacks:           sendBacks,
				})

				rows, rerr := spendutil.RowsIn(dir)
				if rerr != nil {
					continue
				}
				hasTicketCounts := rRounds > 0 || fTotal > 0 || fRound1 > 0 || gTotal > 0 || gUnchanged > 0 || sendBacks > 0
				if len(rows) == 0 && hasTicketCounts {
					var causal []string
					rk := spendutil.InferReworkKind(sd.state, "", docType, sendBacks > 0, fTotal > 0)
					if rk == st.ReworkDefect && len(fixes) > 0 {
						causal = append([]string(nil), fixes...)
					}
					steps = append(steps, st.StepRow{
						When:               fm["created"],
						TicketID:           id,
						TicketType:         docType,
						Risk:               risk,
						Tributary:          trib,
						Project:            proj.Name,
						Stage:              sd.state,
						ReworkKind:         rk,
						SkillsSHA:          defaultSkills,
						Landed:             landed,
						ReviewRounds:       rRounds,
						Findings:           fTotal,
						FirstRoundFindings: fRound1,
						Guesses:            gTotal,
						UnchangedGuesses:   gUnchanged,
						SendBacks:          sendBacks,
						CausalTargets:      causal,
					})
				}
				for i, r := range rows {
					var tokIn, tokOut, tokCached int64
					if r.TokensIn != nil {
						tokIn = *r.TokensIn
					}
					if r.TokensOut != nil {
						tokOut = *r.TokensOut
					}
					if r.TokensCached != nil {
						tokCached = *r.TokensCached
					}
					tokTotal := tokIn + tokOut + tokCached
					if tokTotal == 0 && r.Tokens != nil {
						tokTotal = *r.Tokens
					}
					var aiSec, wallSec, gateSec float64
					if r.AI != nil {
						aiSec = *r.AI
					} else if r.Minutes > 0 {
						aiSec = r.Minutes * 60.0
					}
					if r.Wall != nil {
						wallSec = *r.Wall
					}
					if r.Test != nil {
						gateSec = *r.Test
					}
					reworkKind := r.ReworkKind
					if reworkKind == "" {
						reworkKind = spendutil.InferReworkKind(r.Phase, r.Subject, docType, sendBacks > 0, fTotal > 0)
					}
					skillsSHA := r.SkillsSHA
					if skillsSHA == "" {
						skillsSHA = defaultSkills
					}
					gateRuns := 0
					if r.Phase == "test" || gateSec > 0 {
						gateRuns = 1
					}
					landings := 0
					if landed && r.Phase == "deliver" {
						landings = 1
					}
					var causal []string
					if reworkKind == st.ReworkDefect && len(fixes) > 0 {
						causal = append([]string(nil), fixes...)
					}
					var srRounds, srFindings, srRound1, srGuesses, srUnchanged, srSendBacks int
					if i == 0 {
						srRounds = rRounds
						srFindings = fTotal
						srRound1 = fRound1
						srGuesses = gTotal
						srUnchanged = gUnchanged
						srSendBacks = sendBacks
					}
					steps = append(steps, st.StepRow{
						When:               r.When,
						TicketID:           id,
						TicketType:         docType,
						Risk:               risk,
						Tributary:          trib,
						Project:            proj.Name,
						Stage:              r.Phase,
						Model:              r.Model,
						Alias:              r.Alias,
						CLI:                r.CLI,
						Worker:             r.Worker,
						ReworkKind:         reworkKind,
						SkillsSHA:          skillsSHA,
						WorkProfile:        r.WorkProfile,
						Landed:             landed,
						ListUSD:            r.ListUSD,
						TokensIn:           tokIn,
						TokensOut:          tokOut,
						TokensCached:       tokCached,
						TokensTotal:        tokTotal,
						AISeconds:          aiSec,
						WallSeconds:        wallSec,
						GateSeconds:        gateSec,
						LinesAdded:         r.Added,
						LinesRemoved:       r.Removed,
						LinesChanged:       r.Added + r.Removed,
						ReviewRounds:       srRounds,
						Findings:           srFindings,
						FirstRoundFindings: srRound1,
						Guesses:            srGuesses,
						UnchangedGuesses:   srUnchanged,
						SendBacks:          srSendBacks,
						GateRuns:           gateRuns,
						Landings:           landings,
						CausalTargets:      causal,
					})
				}
			}
		}
	}

	// Best-effort read of additive telemetry events in <liveDir>/events.jsonl (skip if symlink/oversized).
	liveDir := livefacts.LiveDir(root, env)
	if liveDir != "" {
		steps = append(steps, readLiveEvents(filepath.Join(liveDir, "events.jsonl"))...)
	}

	facts := st.BuildFacts(now, headShort, steps, tickets)
	cacheKey := metricsCacheKey(ctx, root, env, headFull, reg, doneCount, doneMaxMtime)
	if mc, ok := readMetricsCache(liveDir, cacheKey); ok {
		facts.Escapes = mc.Escapes
		facts.Trust = mc.Trust
		facts.Outcomes = mc.Outcomes
		facts.LeadTime = mc.LeadTime
	} else {
		facts.Escapes = collectEscapes(root)
		tr, trErr := store.OpenTracker(root)
		var allIssues []store.Item
		if trErr == nil {
			if items, ierr := tr.All(store.KindIssue); ierr == nil {
				allIssues = items
			}
		}
		facts.Trust = collectTrust(root, allIssues)
		hist := spendutil.HistoryRead(ctx, root, env)
		facts.Outcomes = collectOutcomes(ctx, root, env, tr, hist)
		facts.LeadTime = collectLeadTime(ctx, root, env, tr, allIssues, hist)
		writeMetricsCache(liveDir, cacheKey, facts.Escapes, facts.Trust, facts.Outcomes, facts.LeadTime)
	}
	facts.Bottlenecks = st.AnalyzeBottlenecks(facts)
	return facts, nil
}

const metricsCacheVersion = 1

type metricsCache struct {
	Version  int                 `json:"version"`
	Key      string              `json:"key"`
	Escapes  *st.EscapesSummary  `json:"escapes"`
	Trust    *st.TrustSummary    `json:"trust"`
	Outcomes *st.OutcomesSummary `json:"outcomes"`
	LeadTime *st.LeadTimeSummary `json:"leadtime"`
}

func statSig(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "missing"
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

func metricsCacheKey(ctx context.Context, root string, env []string, headFull string, reg projects.Registry, doneCount int, doneMaxMtime int64) string {
	if headFull == "" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "head=%s|proj=%s|done=%d:%d", headFull, statSig(filepath.Join(root, "z-nile", "projects.toml")), doneCount, doneMaxMtime)
	for _, p := range reg.Projects {
		if p.Root == "" {
			continue
		}
		fmt.Fprintf(&b, "|out:%s=%s", p.Name, statSig(filepath.Join(root, filepath.FromSlash(p.Root), "outcomes.md")))
	}
	if mainRoot, err := cli.MainRoot(ctx, root, env); err == nil && mainRoot != "" {
		dh := spendutil.DispatchHomeAt(mainRoot)
		fmt.Fprintf(&b, "|dh=%s|since=%s", statSig(dh), statSig(filepath.Join(dh, "attempts-since")))
	}
	return b.String()
}

func readMetricsCache(liveDir, key string) (metricsCache, bool) {
	if liveDir == "" || key == "" {
		return metricsCache{}, false
	}
	raw, err := os.ReadFile(filepath.Join(liveDir, "stats-metrics.v1.json"))
	if err != nil {
		return metricsCache{}, false
	}
	var mc metricsCache
	if json.Unmarshal(raw, &mc) != nil || mc.Version != metricsCacheVersion || mc.Key != key {
		return metricsCache{}, false
	}
	if mc.Escapes == nil || mc.Trust == nil || mc.Outcomes == nil || mc.LeadTime == nil {
		return metricsCache{}, false
	}
	return mc, true
}

func writeMetricsCache(liveDir, key string, esc *st.EscapesSummary, tr *st.TrustSummary, out *st.OutcomesSummary, lt *st.LeadTimeSummary) {
	if liveDir == "" || key == "" {
		return
	}
	raw, err := json.Marshal(metricsCache{
		Version:  metricsCacheVersion,
		Key:      key,
		Escapes:  esc,
		Trust:    tr,
		Outcomes: out,
		LeadTime: lt,
	})
	if err != nil {
		return
	}
	if os.MkdirAll(liveDir, 0o755) != nil {
		return
	}
	_ = fsx.ReplaceFile(filepath.Join(liveDir, "stats-metrics.v1.json"), raw, 0o644)
}

func collectEscapes(root string) *st.EscapesSummary {
	grid := make(map[string]int)
	if tree, err := lessons.Load(root); err == nil {
		doneItems := make([]lessons.Item, 0, len(tree.Items))
		for _, it := range tree.Items {
			if it.State == "done" {
				doneItems = append(doneItems, it)
			}
		}
		for _, c := range lessons.EscapeCounts(doneItems) {
			grid[c.Made+"\x00"+c.Found] = c.Count
		}
	}
	rows := []string{string(lessons.StageIdea), string(lessons.StageDesign), string(lessons.StageImpl), "not harvested"}
	cols := []string{string(lessons.StageDesign), string(lessons.StageImpl), "merged"}
	cells := make([]st.EscapeCell, 0, len(rows)*len(cols))
	afterMerge := 0
	for _, made := range rows {
		for _, found := range cols {
			n := grid[made+"\x00"+found]
			if found == "merged" {
				afterMerge += n
			}
			cells = append(cells, st.EscapeCell{Made: made, Found: found, Count: n})
		}
	}
	return &st.EscapesSummary{
		Cells:      cells,
		AfterMerge: afterMerge,
	}
}

func collectTrust(root string, issues []store.Item) *st.TrustSummary {
	out := &st.TrustSummary{ReadyAt: trust.ReadyAt}
	ts, err := trustfacts.Collect(root, issues)
	if err != nil {
		for _, cat := range trust.Categories {
			out.Streaks = append(out.Streaks, st.TrustStreakRow{Category: cat.String()})
		}
		return out
	}
	for _, s := range trust.Streaks(trust.Events(ts)) {
		out.Streaks = append(out.Streaks, st.TrustStreakRow{
			Category:  s.Category.String(),
			Current:   s.Current,
			Longest:   s.Longest,
			LastReset: s.LastReset,
			HasReset:  s.HasReset,
			Ready:     s.Ready(),
		})
	}
	c := trust.Count(ts)
	out.Counts = st.TrustCounts{
		Tickets:       c.Tickets,
		Approvals:     c.Approvals,
		Changes:       c.Changes,
		GuessChanges:  c.GuessChanges,
		GuessesUnread: c.GuessesUnread,
		Unmatched:     c.Unmatched,
		UnknownRisk:   c.UnknownRisk,
		UnknownGuess:  c.UnknownGuess,
	}
	return out
}

func collectOutcomes(ctx context.Context, root string, env []string, tr *store.Tracker, hist *spendutil.ParsedHistory) *st.OutcomesSummary {
	out := &st.OutcomesSummary{
		WindowDays: outcomes.WindowDays,
		HasHistory: hist != nil,
	}
	if tr == nil {
		return out
	}
	recs, roots, err := outcomefacts.LoadAll(root, tr)
	if err == nil {
		out.Ledgers = len(roots)
		out.Records = len(recs)
	}
	if hist == nil {
		return out
	}
	changes, err := outcomefacts.CollectChanges(ctx, root, env, tr, "")
	if err != nil {
		return out
	}
	sc := outcomes.Score(changes, recs)
	out.Score = st.OutcomeScore{
		Outcomes:       sc.Outcomes,
		Flagged:        sc.Flagged,
		Unflagged:      sc.Unflagged,
		UnflaggedShare: sc.UnflaggedShare,
		HasOutcomes:    sc.HasOutcomes,
		Merged:         sc.Merged,
		OutOfWindow:    sc.OutOfWindow,
		Orphans:        sc.Orphans,
		DuplicateRefs:  sc.DuplicateRefs,
	}
	for _, ts := range outcomes.ByTier(changes, recs) {
		out.Tiers = append(out.Tiers, st.OutcomeTierRow{
			Risk:           ts.Risk,
			Merged:         ts.Merged,
			Outcomes:       ts.Outcomes,
			Unflagged:      ts.Unflagged,
			Rate:           ts.Rate,
			Recommendation: ts.Recommendation,
		})
	}
	return out
}

func toLeadTimeGroup(s leadtime.Summary) st.LeadTimeGroup {
	buckets := make(map[string]int64, len(leadtime.Buckets))
	for _, b := range leadtime.Buckets {
		buckets[b.Key()] = s.Seconds[b]
	}
	bn := ""
	if b, ok := s.Bottleneck(); ok {
		bn = b.Key()
	}
	return st.LeadTimeGroup{
		Group:       s.Group,
		Tickets:     s.Tickets,
		LeadSeconds: s.Lead,
		Buckets:     buckets,
		Unavailable: s.Unavailable,
		Bottleneck:  bn,
	}
}

func collectLeadTime(ctx context.Context, root string, env []string, tr *store.Tracker, issues []store.Item, hist *spendutil.ParsedHistory) *st.LeadTimeSummary {
	out := &st.LeadTimeSummary{
		HasHistory:  hist != nil,
		All:         toLeadTimeGroup(leadtime.Summarize("all", nil)),
		QuotaCounts: make(map[string]int),
	}
	if hist == nil || tr == nil {
		return out
	}
	in := leadfacts.Input{
		Ctx:     ctx,
		Root:    root,
		Env:     env,
		Tracker: tr,
		History: hist,
	}
	if mainRoot, err := cli.MainRoot(ctx, root, env); err == nil && mainRoot != "" {
		in.DispatchHome = spendutil.DispatchHomeAt(mainRoot)
	}
	lf, err := leadfacts.Collect(in, issues)
	if err != nil {
		return out
	}
	byProject := make(map[string][]leadtime.Split)
	var all []leadtime.Split
	quota := make(map[leadtime.Quota]int)
	for _, t := range lf.Tickets {
		if strings.HasPrefix(t.ID, "R") {
			continue
		}
		sp, serr := leadtime.SplitTicket(t)
		if serr != nil {
			continue
		}
		byProject[sp.Project] = append(byProject[sp.Project], sp)
		all = append(all, sp)
		quota[sp.Quota]++
		buckets := make(map[string]int64, len(leadtime.Buckets))
		for _, b := range leadtime.Buckets {
			buckets[b.Key()] = sp.Seconds[b]
		}
		out.Tickets = append(out.Tickets, st.LeadTimeTicket{
			TicketID:    sp.ID,
			Project:     sp.Project,
			LeadSeconds: sp.Lead,
			Buckets:     buckets,
			Quota:       sp.Quota.String(),
		})
	}
	out.All = toLeadTimeGroup(leadtime.Summarize("all", all))
	for _, p := range tr.Registry.Projects {
		out.ByProject = append(out.ByProject, toLeadTimeGroup(leadtime.Summarize(p.Name, byProject[p.Name])))
	}
	out.Skipped = len(lf.Skipped)
	out.NoSpan = lf.NoSpan
	for _, q := range leadtime.Qualities {
		out.QuotaCounts[q.String()] = quota[q]
	}
	return out
}

func readLiveEvents(path string) []st.StepRow {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxEventsBytes {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxEventsBytes+1))
	if err != nil || len(raw) > maxEventsBytes {
		return nil
	}
	var out []st.StepRow
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var ev struct {
			At           float64  `json:"at"`
			Kind         string   `json:"kind"`
			Unit         string   `json:"unit"`
			Activity     string   `json:"activity"`
			Project      string   `json:"project"`
			Tributary    string   `json:"tributary"`
			Risk         string   `json:"risk"`
			Model        string   `json:"model"`
			Alias        string   `json:"alias"`
			CLI          string   `json:"cli"`
			Worker       string   `json:"worker"`
			SkillsSHA    string   `json:"skills_sha"`
			WorkProfile  string   `json:"work_profile"`
			ReworkKind   string   `json:"rework_kind"`
			TokensIn     int64    `json:"tokens_in"`
			TokensOut    int64    `json:"tokens_out"`
			TokensCached int64    `json:"tokens_cached"`
			ListUSD      *float64 `json:"list_usd"`
			GateSeconds  float64  `json:"gate_seconds"`
			LinesAdded   int      `json:"lines_added"`
			LinesRemoved int      `json:"lines_removed"`
			GateRuns     int      `json:"gate_runs"`
			Landings     int      `json:"landings"`
			ReviewRounds int      `json:"review_rounds"`
			Findings     int      `json:"findings"`
			Guesses      int      `json:"guesses"`
			SendBacks    int      `json:"send_backs"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if ev.Unit == "" || strings.HasPrefix(ev.Unit, "R") {
			continue
		}
		if ev.GateRuns == 0 && ev.Landings == 0 && ev.GateSeconds == 0 && ev.ListUSD == nil && ev.ReviewRounds == 0 && ev.Findings == 0 && ev.Guesses == 0 && ev.SendBacks == 0 {
			continue
		}
		if ev.Kind == "spent" {
			// spent events duplicate spend.d rows; only pick up non-spent event telemetry here.
			continue
		}
		out = append(out, st.StepRow{
			Epoch:        ev.At,
			TicketID:     ev.Unit,
			Stage:        ev.Activity,
			Project:      ev.Project,
			Tributary:    ev.Tributary,
			Risk:         ev.Risk,
			Model:        ev.Model,
			Alias:        ev.Alias,
			CLI:          ev.CLI,
			Worker:       ev.Worker,
			SkillsSHA:    ev.SkillsSHA,
			WorkProfile:  ev.WorkProfile,
			ReworkKind:   ev.ReworkKind,
			TokensIn:     ev.TokensIn,
			TokensOut:    ev.TokensOut,
			TokensCached: ev.TokensCached,
			ListUSD:      ev.ListUSD,
			GateSeconds:  ev.GateSeconds,
			LinesAdded:   ev.LinesAdded,
			LinesRemoved: ev.LinesRemoved,
			GateRuns:     ev.GateRuns,
			Landings:     ev.Landings,
			ReviewRounds: ev.ReviewRounds,
			Findings:     ev.Findings,
			Guesses:      ev.Guesses,
			SendBacks:    ev.SendBacks,
		})
	}
	return out
}

func parseSimpleFront(text string) map[string]string {
	out := make(map[string]string)
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return out
	}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "---" {
			break
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out
}

func parseIDList(raw string) []string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")
	if raw == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.Trim(strings.TrimSpace(p), `"'`)
		if p != "" && !strings.HasPrefix(p, "R") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func readReviewStats(dir string) (rounds, totalFindings, round1Findings int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0, 0
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := reviewFileRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		rounds++
		raw, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			continue
		}
		n := len(findingHeadRe.FindAllString(string(raw), -1))
		totalFindings += n
		if m[2] == "001" {
			round1Findings += n
		}
	}
	return rounds, totalFindings, round1Findings
}

func readGuessAndReworkStats(dir string) (guessesTotal, guessesUnchanged, sendBacks int) {
	if raw, err := os.ReadFile(filepath.Join(dir, "guesses.md")); err == nil {
		guessesTotal = len(guessLineRe.FindAllString(string(raw), -1))
	}
	changed := make(map[string]bool)
	if raw, err := os.ReadFile(filepath.Join(dir, "rework.md")); err == nil {
		text := string(raw)
		sendBacks = len(reworkLineRe.FindAllString(text, -1))
		for _, m := range reworkGuessRe.FindAllStringSubmatch(text, -1) {
			changed[m[1]] = true
		}
	}
	if guessesTotal > 0 {
		guessesUnchanged = guessesTotal - len(changed)
		if guessesUnchanged < 0 {
			guessesUnchanged = 0
		}
	}
	return guessesTotal, guessesUnchanged, sendBacks
}

func parseProvTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, lay := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(lay, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func readProvenanceLifecycle(dir, created, doneDay string, landed bool) (itl *float64, stageSec map[string]float64, ownerWait, workerWait float64) {
	stageSec = make(map[string]float64)
	type ev struct {
		t     time.Time
		event string
		actor string
	}
	var events []ev
	if raw, err := os.ReadFile(filepath.Join(dir, "provenance.md")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			m := provRowRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			t, ok := parseProvTime(m[1])
			if !ok {
				continue
			}
			events = append(events, ev{t: t, event: strings.ToLower(m[2]), actor: strings.ToLower(m[3])})
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].t.Before(events[j].t) })
	for i := 1; i < len(events); i++ {
		d := events[i].t.Sub(events[i-1].t).Seconds()
		if d <= 0 {
			continue
		}
		if strings.Contains(events[i-1].actor, "human") || strings.Contains(events[i-1].event, "question") {
			ownerWait += d
		} else {
			workerWait += d
		}
		stageSec[events[i-1].event] += d
	}
	if landed {
		if tStart, ok1 := parseProvTime(created); ok1 {
			if doneDay != "" {
				if tEnd, ok2 := parseProvTime(doneDay); ok2 && !tEnd.Before(tStart) {
					v := tEnd.Sub(tStart).Seconds()
					itl = &v
				}
			} else if len(events) > 0 && !events[len(events)-1].t.Before(tStart) {
				v := events[len(events)-1].t.Sub(tStart).Seconds()
				itl = &v
			}
		}
	}
	return itl, stageSec, ownerWait, workerWait
}
