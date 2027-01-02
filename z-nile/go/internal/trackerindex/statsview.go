package trackerindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/stats"
	"znile/internal/trackerfmt"
)

var statsProvRowRe = regexp.MustCompile(`^\|\s*(\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(?::\d{2})?(?:Z)?)\s*\|\s*([^|]+?)\s*\|\s*([^|]+?)\s*\|`)

func shortCommit12(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func inferStatsReworkKind(subject, docType string, hasOpenSendBack, hasPriorReviewFindings bool) string {
	if docType == "defect" {
		return stats.ReworkDefect
	}
	if hasOpenSendBack {
		return stats.ReworkSendBack
	}
	low := strings.ToLower(subject)
	if hasPriorReviewFindings || strings.Contains(low, "refute") || strings.Contains(low, "review-00") || strings.Contains(low, "fix review") {
		return stats.ReworkReviewFinding
	}
	return stats.ReworkFirstPass
}

func parseStatsProvTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, lay := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(lay, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func parseProvenanceLifecycleRAM(provText, created string, doneAt float64, hasDoneAt, landed bool) (itl *float64, stageSec map[string]float64, ownerWait, workerWait float64) {
	stageSec = make(map[string]float64)
	type ev struct {
		t     time.Time
		event string
		actor string
	}
	var events []ev
	if provText != "" {
		for _, line := range strings.Split(provText, "\n") {
			m := statsProvRowRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			t, ok := parseStatsProvTime(m[1])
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
		if tStart, ok1 := parseStatsProvTime(created); ok1 {
			if hasDoneAt && doneAt > 0 {
				tEnd := time.Unix(int64(doneAt), 0).UTC()
				if !tEnd.Before(tStart) {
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

func encodeStatsView(snap *Snapshot) ([]byte, string) {
	commit12 := shortCommit12(snap.Key.MainCommitSHA)
	steps := make([]stats.StepRow, 0, len(snap.ItemIDs)*2)
	tickets := make([]stats.TicketLifecycle, 0, len(snap.ItemIDs))

	for _, id := range snap.ItemIDs {
		it := snap.Items[id]
		if it == nil || !it.DocExists || it.Kind == "raft" || strings.HasPrefix(it.ID, "R") || it.Where == "retired" {
			continue
		}
		docType := it.Type
		if docType == "raft" {
			continue
		}
		if docType == "" {
			switch it.ID[0] {
			case 'd':
				docType = "defect"
			case 'c':
				docType = "chore"
			default:
				docType = "feature"
			}
		}
		risk := it.Risk
		if risk == "" {
			risk = "normal"
		}
		state := it.Where
		if state == "backlog" && it.Closed {
			state = "closed"
		}
		landed := state == "done"
		doneSec, hasDone := snap.DoneAt[it.ID]
		itlSec, stageSec, ownerWait, workerWait := parseProvenanceLifecycleRAM(it.ProvenanceText, it.Created, doneSec, hasDone, landed)

		tickets = append(tickets, stats.TicketLifecycle{
			TicketID:            it.ID,
			TicketType:          docType,
			Risk:                risk,
			Tributary:           it.Tributary,
			Project:             it.Project,
			State:               state,
			Landed:              landed,
			Fixes:               it.Fixes,
			IdeaToLandedSeconds: itlSec,
			StageSeconds:        stageSec,
			OwnerWaitSeconds:    ownerWait,
			WorkerWaitSeconds:   workerWait,
			ReviewRounds:        it.ReviewRounds,
			FindingsTotal:       it.FindingsTotal,
			FindingsRound1:      it.FindingsRound1,
			GuessesTotal:        it.GuessesTotal,
			GuessesUnchanged:    it.GuessesUnchanged,
			SendBacks:           it.SendBacks,
		})

		rows := it.CommittedSpend
		if len(it.BusSpend) > 0 {
			rows = it.BusSpend
		}
		hasTicketCounts := it.ReviewRounds > 0 || it.FindingsTotal > 0 || it.FindingsRound1 > 0 || it.GuessesTotal > 0 || it.GuessesUnchanged > 0 || it.SendBacks > 0
		if len(rows) == 0 && hasTicketCounts {
			var causal []string
			rk := inferStatsReworkKind("", docType, it.SendBacks > 0, it.FindingsTotal > 0)
			if rk == stats.ReworkDefect && len(it.Fixes) > 0 {
				causal = append([]string(nil), it.Fixes...)
			}
			steps = append(steps, stats.StepRow{
				When:               it.Created,
				TicketID:           it.ID,
				TicketType:         docType,
				Risk:               risk,
				Tributary:          it.Tributary,
				Project:            it.Project,
				Stage:              state,
				ReworkKind:         rk,
				Landed:             landed,
				ReviewRounds:       it.ReviewRounds,
				Findings:           it.FindingsTotal,
				FirstRoundFindings: it.FindingsRound1,
				Guesses:            it.GuessesTotal,
				UnchangedGuesses:   it.GuessesUnchanged,
				SendBacks:          it.SendBacks,
				CausalTargets:      causal,
			})
		}
		for i, r := range rows {
			steps = append(steps, buildStatsStepRow(it, docType, risk, landed, i, r))
		}
	}

	facts := stats.BuildFacts(snap.BuiltAt, commit12, steps, tickets)
	b, err := json.Marshal(facts)
	if err != nil {
		return nil, ""
	}
	sum := sha256.Sum256(b)
	etag := `W/"idx-` + commit12 + `-` + hex.EncodeToString(sum[:16]) + `"`
	return b, etag
}

func buildStatsStepRow(it *IndexedItem, docType, risk string, landed bool, idx int, r trackerfmt.SpendRow) stats.StepRow {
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
		reworkKind = inferStatsReworkKind(r.Subject, docType, it.SendBacks > 0, it.FindingsTotal > 0)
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
	if reworkKind == stats.ReworkDefect && len(it.Fixes) > 0 {
		causal = append([]string(nil), it.Fixes...)
	}
	var srRounds, srFindings, srRound1, srGuesses, srUnchanged, srSendBacks int
	if idx == 0 {
		srRounds = it.ReviewRounds
		srFindings = it.FindingsTotal
		srRound1 = it.FindingsRound1
		srGuesses = it.GuessesTotal
		srUnchanged = it.GuessesUnchanged
		srSendBacks = it.SendBacks
	}
	return stats.StepRow{
		When:               r.When,
		TicketID:           it.ID,
		TicketType:         docType,
		Risk:               risk,
		Tributary:          it.Tributary,
		Project:            it.Project,
		Stage:              r.Phase,
		Model:              r.Model,
		Alias:              r.Alias,
		CLI:                r.CLI,
		Worker:             r.Worker,
		ReworkKind:         reworkKind,
		SkillsSHA:          r.SkillsSHA,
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
	}
}

func statsFromSnap(snap *Snapshot) ([]byte, string, bool) {
	snap.statsOnce.Do(func() {
		snap.statsBody, snap.statsETag = encodeStatsView(snap)
		if len(snap.statsBody) > 0 {
			snap.statsCached.Store(&cachedStats{body: snap.statsBody, etag: snap.statsETag})
		}
	})
	return snap.statsBody, snap.statsETag, len(snap.statsBody) > 0
}

// StatsJSON returns the pre-encoded StatsFacts JSON bytes and weak ETag from RAM, lazily built once per Snapshot.
func (idx *Index) StatsJSON(ctx context.Context) (body []byte, etag string, ok bool) {
	snap, _, err := idx.Get(ctx)
	if err != nil || snap == nil {
		return nil, "", false
	}
	return statsFromSnap(snap)
}

// StatsJSONFast returns the pre-encoded StatsFacts JSON bytes and weak ETag via lock-free SWR without acquiring idx.mu.
func (idx *Index) StatsJSONFast() (body []byte, etag string, state IndexState, ok bool) {
	snap, state := idx.SnapshotFast()
	if snap == nil {
		return nil, "", state, false
	}
	b, tag, ok := statsFromSnap(snap)
	return b, tag, state, ok
}
