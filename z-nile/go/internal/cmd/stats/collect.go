// Package stats implements the `./zn stats` explorer command, facts collector, and saved-view helpers.
package stats

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/spendutil"
	"znile/internal/projects"
	st "znile/internal/stats"
	"znile/internal/store"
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
	headShort := ""
	if out, _, code, gerr := cli.GitRun(ctx, root, env, "rev-parse", "--short=12", "HEAD"); gerr == nil && code == 0 {
		headShort = strings.TrimSpace(out)
	}
	doneDays := spendutil.HistoryDoneDays(ctx, root, env)
	defaultSkills := spendutil.SkillsSHA(ctx, root, env)

	var steps []st.StepRow
	var tickets []st.TicketLifecycle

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
	if liveDir := livefacts.LiveDir(root, env); liveDir != "" {
		steps = append(steps, readLiveEvents(filepath.Join(liveDir, "events.jsonl"))...)
	}

	return st.BuildFacts(now, headShort, steps, tickets), nil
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
