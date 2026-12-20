// E1 for f0532 (read-only): which of the sources the lead-time buckets need exist on real data, in what shape, for what
// share of done tickets, and what a prototype of the partition (human > quota > measured active > unmeasured active >
// remainder) gives over them. Run from a copy of z-nile/go (it imports the module's internal packages):
//
//	go run ./cmd/f0532e1 <checkout> <main checkout>
//
// It reads the checkout's tracker, its git history and <main checkout>/.cache/dispatch, and writes nothing but the
// history cache spendutil.HistoryRead keeps under <checkout>/.cache.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/store"
)

type span struct {
	from, to int64
	bucket   int // 0 human, 1 quota, 2 measured active, 3 unmeasured active
}

var runsRe = regexp.MustCompile(`^([2-9]|[1-9][0-9]+) runs`)

var idRe = regexp.MustCompile(`/([fdc]\d{4})/[fdc]\d{4}\.md$`)

func parseISO(s string) (int64, bool) {
	v, ok := spendutil.ParseISOSeconds(s)
	return int64(v), ok
}

func main() {
	root, mainRoot := os.Args[1], os.Args[2]
	ctx := context.Background()
	env := os.Environ()
	tr, err := store.OpenTracker(root)
	if err != nil {
		panic(err)
	}
	hist := spendutil.HistoryRead(ctx, root, env)
	if hist == nil {
		panic("no history")
	}
	// first commit per issue: the first commit that names its document, in any folder
	args := []string{"log", "--reverse", "--format=@@C %cI", "--name-only", "--no-renames", "--"}
	for _, r := range tr.Registry.AllRoots() {
		args = append(args, ":(glob)"+r+"/issues/**/[fdc][0-9][0-9][0-9][0-9].md")
	}
	out, _, _, gerr := cli.GitRun(ctx, root, env, args...)
	if gerr != nil {
		panic(gerr)
	}
	first := map[string]int64{}
	var at int64
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "@@C ") {
			at, _ = parseISO(strings.TrimPrefix(line, "@@C "))
			continue
		}
		if m := idRe.FindStringSubmatch("/" + line); m != nil {
			if _, ok := first[m[1]]; !ok {
				first[m[1]] = at
			}
		}
	}
	issues, _ := tr.All(store.KindIssue)
	dispatchHome := spendutil.DispatchHomeAt(mainRoot)

	var noFirst, noDone int
	var done, withLead, withApproval, approvalRows, measurableApprovals, withRows, withState, withTimedAttempts, openHuman, openHumanRuled, answered int
	var rowsAggregate int
	var spellStart, startDiffer, noSpell int
	var rowsTotal, rowsWall, rowsUnmeasuredFlag, rowsLegacy, rowsNoInterval int
	var lead [6]int64 // human, quota, measured, unmeasured, unavailable, unclassified
	var leadSum int64
	spellStates := map[string]int{}
	for _, it := range issues {
		if it.State != store.StateDone {
			continue
		}
		done++
		for _, sp := range hist.Spells[it.ID] {
			spellStates[strings.SplitN(sp.State, "-", 2)[0]]++
		}
		start, okS := first[it.ID]
		endF, okE := hist.DoneAt[it.ID]
		// the design reads the start from the history's first spell instead; count where the two disagree
		if sp := hist.Spells[it.ID]; len(sp) > 0 && okE {
			if s0, ok := parseISO(sp[0].From); ok {
				spellStart++
				if okS && s0 != start {
					startDiffer++
					if startDiffer <= 5 {
						fmt.Printf("start differs: %s first commit %d, first spell %d (%s)\n", it.ID, start, s0, sp[0].State)
					}
				}
			}
		} else if okE {
			noSpell++
		}
		if !okS {
			noFirst++
		}
		if !okE {
			noDone++
			if noDone <= 8 {
				fmt.Println("no done time:", it.ID, it.Dir)
			}
		}
		if !okS || !okE || int64(endF) <= start {
			continue
		}
		end := int64(endF)
		withLead++
		spans := []span{}
		// human: approval waits from the latest prepared spell start after the previous approval
		abs := filepath.Join(root, it.Dir)
		if raw, rerr := os.ReadFile(filepath.Join(abs, query.ApprovalFile)); rerr == nil {
			if rows, perr := query.ParseApproval(string(raw)); perr == nil {
				withApproval++
				prev := int64(-1 << 62)
				for _, row := range rows {
					approvalRows++
					a, ok := parseISO(row.When)
					if !ok {
						continue
					}
					var s int64 = -1
					for _, sp := range hist.Spells[it.ID] {
						if !strings.HasPrefix(sp.State, "prepared") {
							continue
						}
						f, ok := parseISO(sp.From)
						if ok && f > prev && f <= a && f > s {
							s = f
						}
					}
					if s >= 0 {
						measurableApprovals++
						spans = append(spans, span{s, a, 0})
					}
					prev = a
				}
			}
		}
		// active: spend rows
		rows, _ := spendutil.RowsIn(abs)
		if len(rows) > 0 {
			withRows++
		}
		for _, r := range rows {
			rowsTotal++
			when, terr := time.Parse("2006-01-02 15:04", r.When)
			if terr != nil {
				rowsNoInterval++
				continue
			}
			e := when.Unix()
			measured := r.Wall != nil || r.CPU != nil || r.AI != nil || r.Test != nil || r.Unmeasured != ""
			flags := "," + r.Unmeasured + ","
			wallMeasured := r.Wall != nil && !strings.Contains(flags, ",wall,")
			aggregate := runsRe.MatchString(r.Subject)
			machine := r.Phase == "test" || r.Phase == "other"
			unread := strings.Contains(flags, ",tokens,") || strings.Contains(flags, ",ai,")
			switch {
			case wallMeasured && aggregate:
				rowsAggregate++
			case wallMeasured && (machine || !unread):
				rowsWall++
				spans = append(spans, span{e - int64(*r.Wall), e, 2})
			case wallMeasured:
				rowsUnmeasuredFlag++
				spans = append(spans, span{e - int64(*r.Wall), e, 3})
			case !measured && r.Minutes > 0:
				rowsLegacy++
				spans = append(spans, span{e - int64(r.Minutes*60), e, 3})
			default:
				rowsNoInterval++
			}
		}
		// dispatch: the ticket's own state or its raft's
		quotaKnown := false
		fm, _ := tr.ReadFront(it.Doc)
		raft := ""
		if fm != nil {
			raft, _ = fm.Get("raft")
		}
		for _, id := range []string{it.ID, raft} {
			if id == "" {
				continue
			}
			p := filepath.Join(dispatchHome, id, "state.json")
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				continue
			}
			withState++
			var st struct {
				History json.RawMessage `json:"history"`
			}
			_ = json.Unmarshal(raw, &st)
			if strings.Contains(string(st.History), "endedAt") {
				withTimedAttempts++
				quotaKnown = true
			}
			ents, _ := os.ReadDir(filepath.Join(dispatchHome, id))
			for _, e := range ents {
				if strings.HasPrefix(e.Name(), "answered-") {
					answered++
				}
			}
		}
		// open to the human (final document only)
		if doc, rerr := os.ReadFile(filepath.Join(root, it.Doc)); rerr == nil {
			text := string(doc)
			if i := strings.Index(text, "\n## Open to the human\n"); i >= 0 {
				sec := text[i+len("\n## Open to the human\n"):]
				if j := strings.Index(sec, "\n## "); j >= 0 {
					sec = sec[:j]
				}
				if strings.Contains(sec, "\n- ") || strings.HasPrefix(sec, "- ") {
					openHuman++
					if strings.Contains(sec, "Ruled (user") {
						openHumanRuled++
					}
				}
			}
		}
		// sweep
		bounds := []int64{start, end}
		for _, s := range spans {
			if s.from < end && s.to > start && s.to > s.from {
				bounds = append(bounds, max(s.from, start), min(s.to, end))
			}
		}
		sort.Slice(bounds, func(i, j int) bool { return bounds[i] < bounds[j] })
		for i := 0; i+1 < len(bounds); i++ {
			a, b := bounds[i], bounds[i+1]
			if b <= a {
				continue
			}
			best := 9
			for _, s := range spans {
				if s.from <= a && s.to >= b && s.bucket < best {
					best = s.bucket
				}
			}
			switch {
			case best < 9:
				lead[best] += b - a
			case quotaKnown:
				lead[5] += b - a
			default:
				lead[4] += b - a
			}
		}
		leadSum += end - start
	}
	fmt.Printf("done issues: %d; with a lead time (first commit and done time): %d\n", done, withLead)
	fmt.Printf("  no first commit found: %d; no done time in the history: %d\n", noFirst, noDone)
	fmt.Printf("  start from the first spell: %d; differs from the first commit: %d; done time but no spell: %d\n", spellStart, startDiffer, noSpell)
	fmt.Printf("spell states seen on done issues: %v\n", spellStates)
	fmt.Printf("approval.md: %d tickets, %d rows, %d rows with a prepared spell before them (a measurable wait)\n", withApproval, approvalRows, measurableApprovals)
	fmt.Printf("spend rows: %d tickets with rows; %d rows: %d measured active (wall, machine run or tokens read), %d unmeasured active (wall, agent row with tokens or AI unread), %d legacy typed minutes, %d sums of several runs, %d with no interval\n",
		withRows, rowsTotal, rowsWall, rowsUnmeasuredFlag, rowsLegacy, rowsAggregate, rowsNoInterval)
	fmt.Printf("dispatch: %d state.json files reached (own or raft), %d with timed attempts, %d answered-N.md\n", withState, withTimedAttempts, answered)
	fmt.Printf("open to the human: %d done tickets with bullets, %d with a Ruled (user line\n", openHuman, openHumanRuled)
	names := []string{"human wait", "quota wait", "measured active", "unmeasured active", "quota wait unavailable", "unclassified"}
	var sum int64
	for i, v := range lead {
		sum += v
		fmt.Printf("  %-24s %10.1f h  %5.1f%%\n", names[i], float64(v)/3600, 100*float64(v)/float64(leadSum))
	}
	fmt.Printf("  buckets sum %d s, lead time %d s, equal: %v\n", sum, leadSum, sum == leadSum)
}
