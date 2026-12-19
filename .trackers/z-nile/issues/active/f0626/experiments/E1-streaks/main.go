// E1 (f0626 prep): over the real tracker, read-only. In what shapes do committed approval.md rows, guesses.md guesses and rework.md
// records exist; does every approval row's guesses hash match a prefix of the ticket's guesses.md (so the guesses each row approved
// are known from HEAD alone); can the rulings be put in one total order; and what streaks would today's data print per category
// under the rules f0626's Design proposes. Run from a scratch copy of z-nile/go (it imports the module's own readers):
//
//	./zn run --time 300 -- bash -c 'set -e; W=$(mktemp -d); trap "rm -rf $W" EXIT; cp -R z-nile/go/. "$W/"; mkdir -p "$W/cmd/f0626e1";
//	  cp .trackers/z-nile/issues/f0626/experiments/E1-streaks/main.go "$W/cmd/f0626e1/"; T=$PWD; cd "$W";
//	  GOTOOLCHAIN=local GOTELEMETRY=off go run ./cmd/f0626e1 "$T"'
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/fsx"
)

var idRe = regexp.MustCompile(`^[fdc][0-9]{4}$`)

type ticket struct {
	id, dir, risk string
	guesses        []query.Guess
	prefix         []string // prefix[k] = hash of guesses.md holding G1..Gk
	approvals      []query.ApprovalRow
	reworks        []guardutil.ReworkEntry
}

type event struct {
	at   int64
	file string // <id>/<name>
	row  int
	t    *ticket
	kind string // approval | rework
	k    int    // approval: guesses covered (G1..Gk), -1 unmatched
	gn   int    // rework: guess number, 0 for none
}

func read(p string) (string, bool) {
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		panic(err)
	}
	return string(b), true
}

func category(g query.Guess) string {
	if strings.HasPrefix(g.Open, "risk of ") {
		return "risk proposals"
	}
	return g.Step + " guesses"
}

func main() {
	top := os.Args[1]
	var ts []*ticket
	bad := map[string]int{}
	_ = filepath.WalkDir(filepath.Join(top, ".trackers"), func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if d.Name() == "retired" || d.Name() == "rafts" {
			return filepath.SkipDir
		}
		if !idRe.MatchString(d.Name()) {
			return nil
		}
		doc, ok := read(filepath.Join(p, d.Name()+".md"))
		if !ok {
			return nil
		}
		t := &ticket{id: d.Name(), dir: p}
		t.risk = cli.LenientFront(query.NormalizeContractText(doc))["risk"]
		if t.risk == "" {
			t.risk = "normal(default)"
		}
		if g, ok := read(filepath.Join(p, "guesses.md")); ok {
			gs, err := query.ParseGuesses(g)
			if err != nil {
				bad["guesses.md: "+err.Error()]++
			} else {
				t.guesses = gs
				lines := strings.Split(strings.TrimRight(query.NormalizeContractText(g), "\n"), "\n")
				for k := 0; k <= len(gs); k++ {
					t.prefix = append(t.prefix, fsx.SHA256Bytes([]byte(query.NormalizeContractText(strings.Join(lines[:k+1], "\n")))))
				}
			}
		}
		if a, ok := read(filepath.Join(p, "approval.md")); ok {
			rows, err := query.ParseApproval(a)
			if err != nil {
				bad["approval.md: "+err.Error()]++
			} else {
				t.approvals = rows
			}
		}
		if r, ok := read(filepath.Join(p, "rework.md")); ok {
			es, err := guardutil.ParseRework(r)
			if err != nil {
				bad["rework.md: "+err.Error()]++
			} else {
				t.reworks = es
			}
		}
		ts = append(ts, t)
		return filepath.SkipDir
	})
	fmt.Printf("issues read: %d; files that do not parse: %v\n", len(ts), bad)

	var evs []event
	rows, withPart, matched, unmatched, noGuessFile := 0, 0, 0, 0, 0
	risks := map[string]int{}
	whos := map[string]int{}
	cats := map[string]int{}
	approvedTickets := 0
	for _, t := range ts {
		for _, g := range t.guesses {
			cats[category(g)]++
		}
		if len(t.approvals) > 0 {
			approvedTickets++
			risks[t.risk]++
		}
		for i, r := range t.approvals {
			rows++
			who := r.Who
			if j := strings.Index(who, " (walkthrough"); j >= 0 {
				who = who[:j] + " (walkthrough …)"
			}
			whos[who]++
			at, _ := time.Parse("2006-01-02T15:04:05Z", r.When)
			e := event{at: at.Unix(), file: t.id + "/approval.md", row: i + 1, t: t, kind: "approval", k: 0}
			if h, ok := r.Parts["guesses"]; ok {
				withPart++
				e.k = -1
				for k, p := range t.prefix {
					if p == h {
						e.k = k
					}
				}
				if e.k >= 0 {
					matched++
				} else {
					unmatched++
					if t.guesses == nil {
						noGuessFile++
					}
					fmt.Printf("  unmatched guesses hash: %s row %d (%d guesses now)\n", t.id, i+1, len(t.guesses))
				}
			}
			evs = append(evs, e)
		}
		for _, w := range t.reworks {
			at, _ := time.Parse("2006-01-02T15:04:05Z", w.When)
			gn := 0
			if w.Guess != "none" {
				_, _ = fmt.Sscanf(w.Guess, "G%d", &gn)
			}
			evs = append(evs, event{at: at.Unix(), file: t.id + "/rework.md", row: w.N, t: t, kind: "rework", gn: gn})
			fmt.Printf("  rework %s W%d stage=%s guess=%s when=%s run=%q\n", t.id, w.N, w.Stage, w.Guess, w.When, w.Run)
		}
	}
	fmt.Printf("approval rows: %d on %d tickets; with a guesses part: %d (matched a prefix %d, unmatched %d of which %d have no parsable guesses.md)\n",
		rows, approvedTickets, withPart, matched, unmatched, noGuessFile)
	fmt.Printf("risk of approved tickets: %v\nwho: %v\nguesses by category (all tickets): %v\n", risks, whos, cats)

	// total order: time, then <id>/<file>, then row
	sort.SliceStable(evs, func(i, j int) bool {
		a, b := evs[i], evs[j]
		if a.at != b.at {
			return a.at < b.at
		}
		if a.file != b.file {
			return a.file < b.file
		}
		return a.row < b.row
	})
	ties := 0
	for i := 1; i < len(evs); i++ {
		if evs[i].at == evs[i-1].at {
			ties++
		}
	}
	fmt.Printf("events: %d; adjacent events sharing a second (ordered by file, row): %d\n", len(evs), ties)

	// streaks under the proposed rules
	type st struct {
		cur, long, approvals, resets int
		last                         int64
	}
	order := []string{"risk proposals", "design guesses", "raft guesses", "build guesses", "easy tickets", "normal tickets", "risky tickets"}
	s := map[string]*st{}
	for _, c := range order {
		s[c] = &st{}
	}
	plus := func(c string) {
		x := s[c]
		x.cur++
		x.approvals++
		if x.cur > x.long {
			x.long = x.cur
		}
	}
	reset := func(c string, at int64) {
		x := s[c]
		x.cur = 0
		x.resets++
		x.last = at
	}
	tcat := func(t *ticket) string {
		r := strings.TrimSuffix(t.risk, "(default)")
		return r + " tickets"
	}
	changed := func(t *ticket, n int) bool {
		for _, w := range t.reworks {
			if w.Guess == fmt.Sprintf("G%d", n) {
				return true
			}
		}
		return false
	}
	covered := map[*ticket]int{}
	for _, e := range evs {
		t := e.t
		switch e.kind {
		case "approval":
			plus(tcat(t))
			if e.k > covered[t] {
				for n := covered[t] + 1; n <= e.k; n++ {
					if !changed(t, n) {
						plus(category(t.guesses[n-1]))
					}
				}
				covered[t] = e.k
			}
		case "rework":
			if e.gn > 0 && e.gn <= len(t.guesses) {
				reset(category(t.guesses[e.gn-1]), e.at)
				reset(tcat(t), e.at)
			} else {
				reset(tcat(t), e.at)
				seen := map[string]bool{}
				for _, g := range t.guesses {
					if c := category(g); !seen[c] {
						seen[c] = true
						reset(c, e.at)
					}
				}
			}
		}
	}
	fmt.Println("| category | current | longest | last reset | approvals counted | resets |")
	for _, c := range order {
		x := s[c]
		last := "never"
		if x.last > 0 {
			last = time.Unix(x.last, 0).UTC().Format("2006-01-02")
		}
		fmt.Printf("| %s | %d | %d | %s | %d | %d |\n", c, x.cur, x.long, last, x.approvals, x.resets)
	}
}
