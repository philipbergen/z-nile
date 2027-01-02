package approve

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestWaitingOf(t *testing.T) {
	t.Parallel()
	since := 3
	for _, c := range []struct {
		name string
		fact Fact
		want Verdict
	}{
		{"a draft is worked on, whatever else holds", Fact{Stage: "draft", Approval: "bad", ReworkOpen: true}, Verdict{"working", "its design is not ready"}},
		{"an open rework comes before a bad approval", Fact{Stage: "built", Approval: "bad", ReworkOpen: true, ReworkSince: &since}, Verdict{"working", "a rework is open"}},
		{"bad comes before reworked", Fact{Stage: "designed", Approval: "bad", ReworkSince: &since}, Verdict{"waits", "approval.md does not parse"}},
		{"reworked after an approval that holds", Fact{Stage: "designed", Approval: "holds", ReworkSince: &since}, Verdict{"waits", "reworked since approval (W3)"}},
		{"guesses", Fact{Stage: "designed", Approval: "guesses", Changed: []string{"guesses"}}, Verdict{"waits", "changed: guesses"}},
		{"stale", Fact{Stage: "designed", Approval: "stale", Changed: []string{"design", "check.sh"}}, Verdict{"waits", "changed: design, check.sh"}},
		{"stale with no part named", Fact{Stage: "designed", Approval: "stale"}, Verdict{"waits", "changed: design"}},
		{"guesses to rule on", Fact{Stage: "designed", Approval: "none", Guesses: 2}, Verdict{"waits", "no approval (2 guesses)"}},
		{"lands approved", Fact{Stage: "designed", Approval: "none", Lands: true}, Verdict{"waits", "no approval (0 guesses)"}},
		{"asked before the code", Fact{Stage: "designed", Approval: "none", PreCode: true}, Verdict{"waits", "no approval (0 guesses)"}},
		{"nothing asks", Fact{Stage: "designed", Approval: "none"}, Verdict{"clear", "nothing to approve"}},
		{"approved", Fact{Stage: "built", Approval: "holds", Guesses: 2, Lands: true, PreCode: true}, Verdict{"clear", "nothing to approve"}},
	} {
		if got := WaitingOf(c.fact); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	waits, works, clear := Verdict{State: "waits"}, Verdict{State: "working"}, Verdict{State: "clear"}
	for want, of := range map[string][]Verdict{"waits": {clear, works, waits}, "working": {works, clear}, "clear": {clear}} {
		if got := WaitingUnit(of); got != want {
			t.Errorf("WaitingUnit(%v) = %s, want %s", of, got, want)
		}
	}
}

func TestWaitingOrder(t *testing.T) {
	t.Parallel()
	bands, _ := DepGraphBands([]DepUnit{{ID: "R0001", WaitsOn: []string{"R0002"}}, {ID: "R0002"}, {ID: "c0009"}})
	got := WaitingOrder([]Placed{
		{"c0001", "R0001", 1}, {"c0004", "R0002", 2}, {"c0005", "R0002", 1}, {"c0009", "c0009", 1}, {"c0003", "R0002", 2},
	}, bands)
	if want := []string{"c0005", "c0003", "c0004", "c0009", "c0001"}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestChoose(t *testing.T) {
	t.Parallel()
	ready := Copy{Ready: true, HasHash: true, Hash: "new", State: "none", Slug: "x"}
	with := func(c Copy, edit func(*Copy)) Copy { edit(&c); return c }
	approved := with(ready, func(c *Copy) { c.State = "holds" })
	reworked := with(approved, func(c *Copy) { c.Reworked = true })
	mainOld := with(ready, func(c *Copy) { c.Hash = "old" })
	mainNew := ready
	mainHolds := with(mainOld, func(c *Copy) { c.State = "holds" })
	draft := Copy{Slug: "x", HasHash: true, Hash: "old"}
	active := with(ready, func(c *Copy) { c.Active, c.Raft = true, "R0001" })
	activeHolds := with(active, func(c *Copy) { c.State = "holds" })
	prep := func(c Copy) Seen { return Seen{Name: ".worktree/p", Path: "/p", Prep: true, Copy: c} }
	raft := func(c Copy, pushed bool) Seen {
		return Seen{Name: ".worktree/R0001", Path: "/r", Raft: true, Pushed: pushed, Copy: c}
	}
	edit := func(w Seen, f func(*Seen)) Seen { f(&w); return w }
	record := func(path, name string) Choice { return Choice{Kind: "worktree", Path: path, Name: name, Record: true} }
	for _, c := range []struct {
		name    string
		main    *Copy
		seen    []Seen
		publish bool
		want    Choice
		refused string
	}{
		{name: "main's own", main: &mainOld, want: Choice{Kind: "main", Name: originMain, Record: true}},
		{name: "main's, approved", main: &mainHolds, want: Choice{Kind: "approved", Name: originMain}},
		{name: "a worktree's own design before main's", main: &mainOld, seen: []Seen{prep(ready)}, want: record("/p", ".worktree/p")},
		{name: "here before prep", seen: []Seen{prep(ready), {Name: "h", Path: "/h", Here: true, Copy: ready}}, want: record("/h", "h")},
		{name: "prep before any other", seen: []Seen{{Name: "s", Path: "/s", Copy: ready}, prep(ready)}, want: record("/p", ".worktree/p")},
		{name: "the same text as main", main: &mainNew, seen: []Seen{prep(ready)}, want: Choice{Kind: "main", Name: originMain, Record: true}},
		{name: "only behind main", main: &mainOld, seen: []Seen{edit(prep(ready), func(w *Seen) { w.Base = "new" })}, want: Choice{Kind: "main", Name: originMain, Record: true}},
		{name: "landed since", main: &mainOld, seen: []Seen{edit(prep(ready), func(w *Seen) { w.Landed = true })}, want: Choice{Kind: "main", Name: originMain, Record: true}},
		{name: "recorded, not pushed", main: &mainOld, seen: []Seen{prep(approved)}, want: Choice{Kind: "worktree", Path: "/p", Name: ".worktree/p"}},
		{name: "recorded and pushed", main: &mainOld, seen: []Seen{edit(prep(approved), func(w *Seen) { w.Pushed = true })}, want: Choice{Kind: "pushed", Name: ".worktree/p"}},
		{name: "recorded for main's own design", main: &mainNew, seen: []Seen{edit(prep(approved), func(w *Seen) { w.Pushed = true })}, want: Choice{Kind: "worktree", Path: "/p", Name: ".worktree/p"}},
		{name: "reworked since", main: &mainOld, seen: []Seen{prep(reworked)}, want: record("/p", ".worktree/p")},
		{name: "publish takes the recorded one", main: &mainOld, seen: []Seen{{Name: "h", Path: "/h", Here: true, Copy: ready}, prep(approved)}, publish: true, want: Choice{Kind: "worktree", Path: "/p", Name: ".worktree/p"}},
		{name: "publish with none recorded", main: &mainOld, seen: []Seen{prep(ready)}, publish: true, refused: "has no recorded approval to publish"},
		{name: "a draft on main", main: &draft, refused: "it is not design: ready on origin/main, and the worktree of its prep branch (prep-x)"},
		{name: "nowhere", refused: "it is not on origin/main"},
		{name: "a contract that cannot be built is nobody's", seen: []Seen{prep(with(ready, func(c *Copy) { c.HasHash = false }))}, refused: "it is not on origin/main"},
		{name: "active, no worktree", main: &active, refused: "no worktree of R0001 is on this machine"},
		{name: "active, approved on main", main: &activeHolds, want: Choice{Kind: "approved", Name: originMain}},
		{name: "active, only the raft's counts", main: &active, seen: []Seen{prep(ready), raft(ready, false)}, want: record("/r", ".worktree/R0001")},
		{name: "active, recorded", main: &active, seen: []Seen{raft(approved, false)}, want: Choice{Kind: "worktree", Path: "/r", Name: ".worktree/R0001"}},
		{name: "active, pushed", main: &active, seen: []Seen{raft(approved, true)}, want: Choice{Kind: "pushed", Name: ".worktree/R0001"}},
		{name: "active, the same approval on main", main: &activeHolds, seen: []Seen{raft(approved, false)}, want: Choice{Kind: "approved", Name: originMain}},
		{name: "active, nothing to publish", main: &active, seen: []Seen{raft(ready, false)}, publish: true, refused: "has no recorded approval to publish"},
		{name: "active, not ready", main: &active, seen: []Seen{raft(draft, false)}, refused: "its copy in .worktree/R0001 is not design: ready"},
		{name: "active, origin layer beats missing worktree", main: &active, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: active}}, want: Choice{Kind: "origin-layer", Path: "refs/remotes/origin/R0001/1/c0001", Name: "origin/R0001/1/c0001", Record: true}},
		{name: "active, origin layer beats main.holds when contract modified", main: &activeHolds, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: active}}, want: Choice{Kind: "origin-layer", Path: "refs/remotes/origin/R0001/1/c0001", Name: "origin/R0001/1/c0001", Record: true}},
		{name: "active, local worktree beats origin layer (R1)", main: &active, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: active}, raft(ready, false)}, want: record("/r", ".worktree/R0001")},
		{name: "active, origin layer already approved matching main", main: &activeHolds, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: activeHolds}}, want: Choice{Kind: "approved", Name: originMain}},
		{name: "active, origin layer approved differing from main", main: &activeHolds, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: with(mainHolds, func(c *Copy) { c.Active, c.Raft = true, "R0001" })}}, want: Choice{Kind: "pushed", Name: "origin/R0001/1/c0001"}},
		{name: "active, origin layer publish refused", main: &active, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: active}}, publish: true, refused: "has no recorded approval to publish"},
		{name: "active, origin layer draft refused", main: &active, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: draft}}, refused: "its copy in origin/R0001/1/c0001 is not design: ready"},
		{name: "emergent only on origin layer (main nil)", main: nil, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: active}}, want: Choice{Kind: "origin-layer", Path: "refs/remotes/origin/R0001/1/c0001", Name: "origin/R0001/1/c0001", Record: true}},
		{name: "emergent only on origin layer already approved", main: nil, seen: []Seen{{Name: "origin/R0001/1/c0001", OriginLayer: true, LayerRef: "refs/remotes/origin/R0001/1/c0001", Pushed: true, Copy: activeHolds}}, want: Choice{Kind: "pushed", Name: "origin/R0001/1/c0001"}},
	} {
		got, refused := Choose("c0001", c.main, c.seen, c.publish)
		switch {
		case c.refused != "":
			if got != nil || !strings.Contains(refused, c.refused) {
				t.Errorf("%s: %+v %q, want a refusal with %q", c.name, got, refused, c.refused)
			}
		case got == nil || *got != c.want || refused != "":
			t.Errorf("%s: %+v %q, want %+v", c.name, got, refused, c.want)
		}
	}
}

func TestCopyOf(t *testing.T) {
	t.Parallel()
	doc := "---\nslug: s\nraft: R0001\ndesign: ready\nrisk: easy\n---\n"
	parts := map[string]string{"design": "a", "check.sh": "b"}
	row := func(p map[string]string) *string {
		text, err := query.RenderApproval([]query.ApprovalRow{{When: "2026-01-01T00:00:00Z", Who: "Ann", Hash: query.HashContract(p), Parts: query.PartHashes(p)}})
		if err != nil {
			t.Fatal(err)
		}
		return &text
	}
	bad := "rubbish\n"
	for _, c := range []struct {
		name     string
		parts    map[string]string
		approval *string
		state    string
		changed  []string
	}{
		{"never approved", parts, nil, "none", nil},
		{"approved", parts, row(parts), "holds", nil},
		{"one part differs", parts, row(map[string]string{"design": "a", "check.sh": "other"}), "changed", []string{"check.sh"}},
		{"no contract", nil, row(parts), "changed", []string{"design"}},
		{"bad", parts, &bad, "bad", nil},
	} {
		got := CopyOf(doc, c.parts, c.approval, nil, true)
		if got.State != c.state || !slices.Equal(got.Changed, c.changed) || got.HasHash != (c.parts != nil) {
			t.Errorf("%s: %+v, want %s %v", c.name, got, c.state, c.changed)
		}
		if !got.Ready || !got.Active || got.Slug != "s" || got.Raft != "R0001" || got.Risk != "easy" || got.HasGuesses {
			t.Errorf("%s: read %+v", c.name, got)
		}
	}
}

func TestRulingRefusal(t *testing.T) {
	t.Parallel()
	queue := []QueueRow{{ID: "c0001", State: "waits"}, {ID: "c0002", State: "working"}}
	rule := func(edit func(*Ruling)) Ruling {
		r := Ruling{"c0001", "-", "change", "design", "his words", "-", "-", "-"}
		edit(&r)
		return r
	}
	yes := rule(func(r *Ruling) { r.Action, r.Stage, r.Note = "approve", "-", "-" })
	change := rule(func(*Ruling) {})
	for _, c := range []struct {
		name  string
		given []Ruling
		r     Ruling
		want  string
	}{
		{"approve", nil, yes, ""},
		{"change", nil, change, ""},
		{"a lesson with its question", nil, rule(func(r *Ruling) { r.Lesson, r.Ask = "rule", "why?" }), ""},
		{"another guess of the ticket", []Ruling{change}, rule(func(r *Ruling) { r.Guess = "G2" }), ""},
		{"no ticket", nil, rule(func(r *Ruling) { r.Ticket = "R0001" }), "is not a ticket id"},
		{"not queued", nil, rule(func(r *Ruling) { r.Ticket = "c0003" }), "not in this run's queue"},
		{"not waiting", nil, rule(func(r *Ruling) { r.Ticket = "c0002" }), "does not wait for approval in this run (working)"},
		{"unknown action", nil, rule(func(r *Ruling) { r.Action = "skip" }), "must be approve or change"},
		{"unknown guess", nil, rule(func(r *Ruling) { r.Guess = "g1" }), "is not a guess id"},
		{"an approval of one guess", nil, rule(func(r *Ruling) { r.Action, r.Stage, r.Guess = "approve", "-", "G1" }), "takes no guess and no stage"},
		{"an approval with a stage", nil, rule(func(r *Ruling) { r.Action = "approve" }), "takes no guess and no stage"},
		{"unknown stage", nil, rule(func(r *Ruling) { r.Stage = "test" }), "needs --stage"},
		{"no words", nil, rule(func(r *Ruling) { r.Note = "-" }), "needs --note"},
		{"a lesson alone", nil, rule(func(r *Ruling) { r.Lesson = "rule" }), "--lesson and --ask together"},
		{"an ask that asks nothing", nil, rule(func(r *Ruling) { r.Lesson, r.Ask = "rule", "why" }), "must be a question"},
		{"twice", []Ruling{change}, change, "already has a ruling in this run"},
		{"approve after change", []Ruling{change}, yes, "conflicts with approve"},
		{"change after approve", []Ruling{yes}, change, "conflicts with change"},
	} {
		got := RulingRefusal(queue, c.given, c.r)
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRunStore(t *testing.T) {
	t.Parallel()
	root, now := t.TempDir(), time.Date(2026, 11, 2, 3, 4, 5, 0, time.UTC)
	if got := RunID(now, 0xab); got != "20261102T030405Z-00ab" || !ValidRun(got) {
		t.Errorf("RunID = %s", got)
	}
	for _, bad := range []string{"", "../x", "20261102T030405Z-00ab/..", "20261102T030405Z-00abc"} {
		if RunDir(root, bad) != "" {
			t.Errorf("%q has a folder", bad)
		}
	}
	run, err := NewRun(root, now)
	if err != nil {
		t.Fatal(err)
	}
	queue := []QueueRow{{"c0001", originMain, "abc", "waits", "design=1", "tab\there\nand a line"}, {"c0002", originMain, "-", "working", "", ""}}
	if err := WriteRun(root, run, queue, "the brief"); err != nil {
		t.Fatal(err)
	}
	ruling := Ruling{"c0001", "G1", "change", "code", "a\tb", "-", "-", "-"}
	if refused := AddRuling(root, run, ruling); refused != "" {
		t.Fatal(refused)
	}
	if refused := AddRuling(root, run, ruling); refused == "" {
		t.Error("the same ruling was written twice")
	}
	got, err := ReadRun(root, run)
	if err != nil {
		t.Fatal(err)
	}
	if got.Queue[0].Why != "tab here and a line" || got.Queue[1].Parts != "-" || len(got.Rulings) != 1 || got.Rulings[0].Note != "a b" {
		t.Errorf("read back %+v", got)
	}

	// an old run goes only once everything in it was applied
	later := now.Add(15 * 24 * time.Hour)
	prune := func(at time.Time) bool {
		t.Helper()
		if err := Prune(root, at, runMaxDays); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(RunDir(root, run))
		return err == nil
	}
	if !Unapplied(*got) || !prune(later) {
		t.Error("a run with a ruling to apply was removed")
	}
	if err := AddApplied(root, run, Applied{"c0001", "G1", "reworked", "2026-11-02T03:04:05Z"}); err != nil {
		t.Fatal(err)
	}
	if !prune(now.Add(13 * 24 * time.Hour)) {
		t.Error("a young run was removed")
	}
	if prune(later) {
		t.Error("an old run with nothing to apply was kept")
	}
	if _, err := ReadRun(root, run); err == nil {
		t.Error("a run that is gone was read")
	}

	for name, text := range map[string]string{
		"head": "id\n", "columns": queueHead + "\nc0001\n", "id": queueHead + "\nx\ta\tb\twaits\t-\t-\n", "verdict": queueHead + "\nc0001\ta\tb\tmaybe\t-\t-\n",
		"twice": RenderQueue([]QueueRow{queue[0], queue[0]}),
	} {
		if _, err := ParseQueue(text); err == nil {
			t.Errorf("a queue with a bad %s was read", name)
		}
	}
	if _, err := ParseRulings(rulingsHead + "\nc0001\t-\tskip\t-\t-\t-\t-\t-\n"); err == nil {
		t.Error("an unknown action was read")
	}
	if _, err := ParseApplied(appliedHead + "\nc0001\t-\tdone\t-\n"); err == nil {
		t.Error("an unknown outcome was read")
	}
}

func TestRenderBrief(t *testing.T) {
	t.Parallel()
	got := RenderBrief("RUN", "everything", []BriefEntry{
		{ID: "c0002", Title: "Two", State: "working", Why: "a rework is open"},
		{ID: "c0001", Title: "One", Unit: "R0001", State: "waits", Why: "no approval", Stage: "built", Doc: "d.md", Place: "P", Rev: "abc", Hash: "h",
			Problem: "line\nnext", Guesses: []string{"G1 x"}, Layer: "R0001/1/c0001", PR: "url"},
	}, []string{"odd"}, 2)
	for _, want := range []string{
		"# Approval run RUN\n\nScope: everything.", "Note: odd\n\n## Waiting for the owner (1)\n\n### 1. c0001: One\n- stage: built; waits because: no approval\n",
		"- belongs to: R0001; read from: P at abc; document: d.md; contract: h\n- built on layer: R0001/1/c0001, pull request url\n- Problem:\n  line\n  next\n- Solution:\n  (none written)\n",
		"- guesses (1), in full:\n  - G1 x\n- where the design marks a guess none\n\n## Still being worked (3)\n- 2 tickets are still being designed\n- c0002: Two (a rework is open)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the brief lacks %q:\n%s", want, got)
		}
	}
	if empty := RenderBrief("RUN", "x", nil, nil, 0); !strings.HasSuffix(empty, "## Still being worked (0)\nnone\n") {
		t.Errorf("an empty brief ends %q", empty)
	}
}

func TestUnappliedRulings(t *testing.T) {
	t.Parallel()
	r := func(ticket, guess, action, stage string) Ruling {
		return Ruling{Ticket: ticket, Guess: guess, Action: action, Stage: stage}
	}
	got := unappliedRulings(RunRecord{
		Rulings: []Ruling{
			r("c0001", "G1", "change", "design"), r("c0002", "-", "approve", "-"), r("c0001", "G2", "change", "idea"),
			r("c0001", "G3", "change", "code"), r("c0003", "-", "approve", "-"), r("c0002", "-", "approve", "-"),
		},
		Applied: []Applied{{Ticket: "c0003", Guess: "-"}},
	})
	var names []string
	for _, x := range got {
		names = append(names, x.Ticket+x.Guess)
	}
	if want := []string{"c0001G3", "c0001G1", "c0001G2", "c0002-"}; !slices.Equal(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}
}

func TestRefuseAgentFor(t *testing.T) {
	t.Parallel()
	yes, no := func() bool { return true }, func() bool { return false }
	for _, c := range []struct {
		env  []string
		tty  func() bool
		want string
	}{
		{[]string{}, yes, ""},
		{[]string{}, no, "c0001: approve is refused without a terminal on stdin. Run zn approve c0001 yourself"},
		{[]string{"ZN_DISPATCH=1", "CLAUDECODE=1"}, yes, "while ZN_DISPATCH is set"},
		{[]string{"ZN_APPROVE_SESSION=RUN", "CLAUDECODE=1"}, yes, "zn approve --apply RUN in a terminal"},
		{[]string{"CLAUDECODE=1"}, yes, "(CLAUDECODE is set)"},
	} {
		got := RefuseAgentFor("c0001", c.env, c.tty)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
}

func TestApprovedPublishProblem(t *testing.T) {
	t.Parallel()
	approval := func(rows ...query.ApprovalRow) string {
		text, err := query.RenderApproval(rows)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	hash := strings.Repeat("ab", 32)
	first := query.ApprovalRow{When: "2026-12-01T00:00:00Z", Who: "Ann", Hash: strings.Repeat("cd", 32), Parts: map[string]string{"design": hash}}
	row := query.ApprovalRow{When: "2026-12-02T00:00:00Z", Who: "Ann", Hash: hash, Parts: map[string]string{"design": hash}}
	moved := first
	moved.Who = "Bob"
	const head = "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	const old = head + "| 2026-12-01 00:00 | confirmed | human:Ann | - |\n"
	line := func(actor, design string) string {
		return "| 2026-12-02 00:00 | approved | " + actor + " | design=" + design + " |\n"
	}
	good := line("human:Ann", hash[:12])
	for _, c := range []struct {
		name         string
		id, prov     string
		was, now     string
		hadApproval  bool
		want         string
		noProvenance bool
	}{
		{name: "the first approval", prov: old + good, now: approval(row)},
		{name: "one more approval", prov: old + good, was: approval(first), hadApproval: true, now: approval(first, row)},
		{name: "in place of a bad file", prov: old + good, was: "rubbish", hadApproval: true, now: approval(row)},
		{name: "no provenance before", prov: head + good, now: approval(row), noProvenance: true},
		{name: "a raft", id: "R0001", prov: old + good, now: approval(row), want: "only an issue is approved"},
		{name: "two rows", prov: old + good + good, now: approval(row), want: "exactly one approved row"},
		{name: "no row", prov: old, now: approval(row), want: "a"},
		{name: "no new approval", prov: old + good, was: approval(row), hadApproval: true, now: approval(row), want: "must append exactly one row"},
		{name: "two approvals at once", prov: old + good, now: approval(first, row), want: "must hold exactly one row"},
		{name: "an earlier approval rewritten", prov: old + good, was: approval(first), hadApproval: true, now: approval(moved, row), want: "row 1 differs"},
		{name: "another person", prov: old + line("human:Bob", hash[:12]), now: approval(row), want: "actor (human:Bob)"},
		{name: "another design", prov: old + line("human:Ann", "cdcdcdcdcdcd"), now: approval(row), want: "detail"},
		{name: "an approval that does not parse", prov: old + good, now: "rubbish", want: "does not parse"},
	} {
		id, before := c.id, old
		if id == "" {
			id = "c0001"
		}
		if c.noProvenance {
			before = ""
		}
		err := ApprovedPublishProblem(before, !c.noProvenance, c.prov, id, c.was, c.hadApproval, c.now)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// site is a repository with an origin and one main checkout.
type site struct {
	t    *testing.T
	root string
	live string
	env  []string
}

func (s *site) git(dir string, args ...string) string {
	s.t.Helper()
	return gittest.Run(s.t, dir, s.env, args...)
}

func (s *site) write(rel, text string) {
	s.t.Helper()
	path := filepath.Join(s.root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) push() {
	s.t.Helper()
	s.git(s.root, "add", "-A")
	s.git(s.root, "commit", "-qm", "seed")
	s.git(s.root, "push", "-q", "-u", "origin", "main")
}

func issueDir(id string) string { return ".trackers/z-nile/issues/" + id }

func (s *site) issue(id, slug, solution string) {
	s.write(issueDir(id)+"/"+id+".md", "---\nid: "+id+"\ntype: chore\ntitle: Title "+id+"\nslug: "+slug+
		"\nraft: \ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: prepared\n---\n\n# "+id+"\n\n## Problem\nP.\n\n## Solution\n"+solution+
		"\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n")
	s.write(issueDir(id)+"/check.sh", "#!/usr/bin/env bash\ntrue\n")
	s.write(issueDir(id)+"/acceptance/ok.spec.luau", "return {}\n")
	s.write(issueDir(id)+"/provenance.md", "# Provenance: "+id+"\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:"+gittest.Name+" | - |\n")
}

func newSite(t *testing.T) *site {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, root: filepath.Join(base, "main"), live: filepath.Join(base, "live")}
	vars := []string{"ZN_CLI=", "ZN_DISPATCH=", "ZN_PUBLISH_BROKER=", "PICKMAN_PUBLISH=", "ZN_APPROVE_IN=", "ZN_APPROVE_RUN=", "ZN_APPROVE_SESSION=", "ZN_LIVE=", "ZN_LIVE_DIR=" + s.live}
	for _, marker := range stateutil.AgentMarkers {
		vars = append(vars, marker+"=") // the fixture's person has a terminal of their own, whoever runs the tests
	}
	s.env = gittest.Env(t, vars...)
	s.git(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	s.git(base, "init", "-q", "-b", "main", "main")
	s.git(s.root, "config", "user.name", gittest.Name)
	s.git(s.root, "config", "user.email", gittest.Email)
	s.git(s.root, "remote", "add", "origin", filepath.Join(base, "origin.git"))
	s.write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	s.write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	s.write(".gitignore", ".cache/\n.worktree/\n")
	return s
}

// run is `zn approve args` at a terminal that answers answer.
func (s *site) run(dir, answer string, reworks *[]string, args ...string) (code int, out string) {
	s.t.Helper()
	var said bytes.Buffer
	env := guardutil.Env{RepoRoot: dir, Environ: s.env, Stdout: &said, Stderr: &said}
	code = RunWithOptions(context.Background(), env, args, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return answer },
		OpenPage:     func(string) error { return nil },
		RunRework: func(_ context.Context, _ guardutil.Env, args []string) int {
			*reworks = append(*reworks, strings.Join(args, " "))
			return 0
		},
	})
	return code, said.String()
}

func (s *site) want(code, wantCode int, out string, texts ...string) {
	s.t.Helper()
	if code != wantCode {
		s.t.Fatalf("exit %d, want %d:\n%s", code, wantCode, out)
	}
	for _, text := range texts {
		if !strings.Contains(out, text) {
			s.t.Fatalf("no %q in:\n%s", text, out)
		}
	}
}

func TestApproveOnMain(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	doc := issueDir("c0001") + "/c0001.md"
	raw, err := os.ReadFile(filepath.Join(s.root, doc))
	if err != nil {
		t.Fatal(err)
	}
	s.write(doc, strings.Replace(string(raw), "## Open to the human\nnone", "## Open to the human\n- F1: too wide. Answer: no. Decision: which", 1))
	s.push()
	code, out := s.run(s.root, "", nil, "c0001")
	s.want(code, 1, out, "c0001 has an unruled open-list bullet (F1)")
	s.write(doc, string(raw))
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()
	code, out = s.run(s.root, "y", nil, "c0001")
	s.want(code, 0, out, "c0001: approving in origin/main", "on origin/main's design", "published c0001 to origin/main: it counts now")
	if _, err := os.Stat(filepath.Join(s.root, ".worktree")); !os.IsNotExist(err) {
		t.Errorf("the approval made a worktree (f0618: it records from origin/main's own files): %v", err)
	}
	prov := s.git(s.root, "show", "origin/main:"+issueDir("c0001")+"/provenance.md")
	if !strings.Contains(prov, "| confirmed |") || !strings.Contains(prov, "| approved | human:"+gittest.Name+" | design=") {
		t.Errorf("provenance on main:\n%s", prov)
	}
	if head, main := s.git(s.root, "rev-parse", "HEAD"), s.git(s.root, "rev-parse", "origin/main"); head != main {
		t.Error("the main checkout was not brought up to the one commit published")
	}
	code, out = s.run(s.root, "y", nil, "c0001")
	s.want(code, 0, out, "c0001 is already approved on origin/main")

	// the design changes on main: the approval is asked for again, and the first one is kept
	s.git(s.root, "pull", "-q", "--ff-only")
	s.issueSolution("c0001", "B.")
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()
	code, out = s.run(s.root, "y", nil, "c0001", "--check")
	s.want(code, 1, out, "c0001's contract changed since approval: design")
	code, out = s.run(s.root, "y", nil, "c0001")
	s.want(code, 0, out, "published c0001")
	rows, err := query.ParseApproval(s.git(s.root, "show", "origin/main:"+issueDir("c0001")+"/approval.md") + "\n")
	if err != nil || len(rows) != 2 {
		t.Errorf("approval.md on main: %v %v", rows, err)
	}
}

// issueSolution changes the solution of an issue and nothing else.
func (s *site) issueSolution(id, text string) {
	s.t.Helper()
	path := filepath.Join(s.root, issueDir(id), id+".md")
	raw, err := os.ReadFile(path)
	if err != nil {
		s.t.Fatal(err)
	}
	s.write(issueDir(id)+"/"+id+".md", regexp.MustCompile(`## Solution\n.*`).ReplaceAllString(string(raw), "## Solution\n"+text))
}

func testExplainerHTML(id, hash string, touched []string) string {
	var items strings.Builder
	for _, p := range touched {
		items.WriteString("<li><code>" + p + "</code></li>\n")
	}
	return `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="` + hash + `"><title>` + id + `</title></head><body>` +
		`<section id="idea"><p>Plain words.</p></section>` +
		`<section id="before"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="20" height="20"/></svg></section>` +
		`<section id="changes"><ul>` + items.String() + `</ul></section>` +
		`<section id="after"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="60" height="20"/></svg></section>` +
		`<section id="choices"><div class="choice"><h3>One</h3><ul class="pros"><li>Good.</li></ul><ul class="cons"><li>Cost.</li></ul></div></section>` +
		`</body></html>` + "\n"
}

func writeTestExplainer(t *testing.T, repoRoot, issueDirAbs, id string) {
	t.Helper()
	tr, err := store.OpenTracker(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tr.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	parts, _, err := query.CollectContract(repoRoot, tr.Registry, *item)
	if err != nil {
		t.Fatalf("CollectContract(%s): %v", id, err)
	}
	html := testExplainerHTML(id, query.HashContract(parts), query.TouchedModules(parts["doc"]))
	if err := os.WriteFile(filepath.Join(issueDirAbs, "explainer.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestApproveOnPrepBranch(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()
	tree := filepath.Join(s.root, ".worktree", "one")
	s.git(s.root, "worktree", "add", "-q", "-b", "prep-one", tree)
	main := s.root
	s.root = tree
	s.issueSolution("c0001", "Its own.")
	s.root = main
	code, out := s.run(main, "y", nil, "c0001")
	s.want(code, 1, out, "c0001: commit the contract first")
	writeTestExplainer(t, tree, filepath.Join(tree, issueDir("c0001")), "c0001")
	s.git(tree, "add", "-A")
	s.git(tree, "commit", "-qam", "design")
	code, out = s.run(main, "y", nil, "c0001")
	s.want(code, 0, out, "c0001: approving in .worktree/one", "pushed prep-one: the approval counts when its pull request merges")
	if s.git(tree, "rev-parse", "HEAD") != s.git(tree, "rev-parse", "origin/prep-one") {
		t.Error("the approval was not pushed")
	}
	code, out = s.run(main, "y", nil, "c0001")
	s.want(code, 0, out, "c0001 is approved in .worktree/one: it counts when its pull request merges; origin/main's older design stays unapproved")
}

func TestWalkAndApply(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.issue("c0002", "two", "A.")
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0002")), "c0002")
	s.push()
	queue := func() string {
		t.Helper()
		code, out := s.run(s.root, "", nil, "--queue")
		s.want(code, 0, out, "2 waiting for the owner, 0 still being worked", "1. c0001 Title c0001: no approval (0 guesses)")
		return regexp.MustCompile(`approval run (\S+):`).FindStringSubmatch(out)[1]
	}
	run := queue()
	if _, err := os.Stat(filepath.Join(s.live, livefacts.FactsFile)); err != nil {
		t.Errorf("the app's facts: %v", err)
	}
	var reworks []string
	for _, args := range [][]string{
		{"c0001", "approve"}, {"c0002", "change", "--stage", "design", "--guess", "none", "--note", "his words"},
		{"c0002", "change", "--stage", "code", "--guess", "G1", "--note", "more"},
	} {
		code, out := s.run(s.root, "", &reworks, append([]string{"--ruling", run}, args...)...)
		s.want(code, 0, out, "Nothing is recorded until the person runs")
		if named := strings.Contains(out, ": change G1. "); named != slices.Contains(args, "G1") {
			t.Errorf("%v names a guess: %v\n%s", args, named, out)
		}
	}

	code, out := s.run(s.root, "n", &reworks, "--apply", run)
	s.want(code, 0, out, "Approve c0001 (Title c0001)? [y/N]", "0 approved, 0 already approved, 0 reworked, 3 left waiting, 0 refused")
	if len(reworks) > 0 {
		t.Errorf("a no reworked %v", reworks)
	}

	code, out = s.run(s.root, "y", &reworks, "--apply", run)
	s.want(code, 0, out, "published c0001", "1 approved, 0 already approved, 2 reworked, 0 left waiting, 0 refused")
	if want := []string{"c0002 --stage code --guess G1 --note more", "c0002 --stage design --guess none --note his words"}; !slices.Equal(reworks, want) {
		t.Errorf("reworks = %q, want %q", reworks, want)
	}
	if text := s.git(s.root, "show", "origin/main:"+issueDir("c0001")+"/approval.md"); !strings.Contains(text, gittest.Name+" (walkthrough "+run+")") {
		t.Errorf("the approval does not name its walkthrough:\n%s", text)
	}
	code, out = s.run(s.root, "y", &reworks, "--apply", run)
	s.want(code, 0, out, "no rulings waiting to be applied")

	// a design that changed after the walk is never approved by its ruling
	s.git(s.root, "pull", "-q", "--ff-only")
	code, out = s.run(s.root, "", nil, "--walk", "c0002", "--queue")
	s.want(code, 0, out, "1 waiting")
	run = regexp.MustCompile(`approval run (\S+):`).FindStringSubmatch(out)[1]
	code, out = s.run(s.root, "", nil, "--ruling", run, "c0002", "approve")
	s.want(code, 0, out)
	s.issueSolution("c0002", "Changed.")
	s.push()
	code, out = s.run(s.root, "y", nil, "--apply", run)
	s.want(code, 1, out, "c0002: not recorded: its contract changed since the walkthrough "+run+" (design)", "1 refused")
}

func TestRefreshAll(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()
	env := guardutil.Env{Environ: s.env, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	refresh := func(want bool) {
		t.Helper()
		if wrote, err := RefreshAll(context.Background(), env, s.root); err != nil || wrote != want {
			t.Fatalf("RefreshAll = %v %v, want %v", wrote, err, want)
		}
	}
	refresh(true)
	refresh(false) // the same tickets with the same contracts
	s.issueSolution("c0001", "B.")
	s.push()
	refresh(true)
	env.Environ = append([]string{"ZN_LIVE=off"}, s.env...)
	refresh(false)
}

// Every line the walkthrough forms refuse, and the launch of the owner's CLI with each way it can end.
// pathWithoutClaude is /usr/bin with claude left out, so a host that installs claude there still looks uninstalled.
func pathWithoutClaude(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir("/usr/bin")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "claude" {
			continue
		}
		if err := os.Symlink(filepath.Join("/usr/bin", e.Name()), filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestWalkForms(t *testing.T) {
	t.Parallel()
	// the refused forms run beside the launches, on a site of their own (f0615 L2): neither half writes what the other reads
	t.Run("refused forms", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		s.push()
		for line, want := range map[string]string{
			"--ruling a-1 --apply a-1":              usageForms,
			"--ruling a-1 --queue":                  usageForms,
			"--apply a-1 --check":                   usageForms,
			"--apply":                               "usage: approve --apply <run>",
			"a-1 b --apply":                         "usage: approve --apply <run>",
			"--apply --note x a-1":                  "usage: approve --apply <run> (unknown option --note)",
			"R0001 --check":                         "a scope takes --queue, or no option",
			"--publish":                             "a scope takes --queue, or no option",
			"--bogus x":                             usageScope + " (unknown option --bogus)",
			"R0001 --walk c0001":                    "usage: approve --walk <issue-id> [--queue]",
			"--walk R0001":                          "usage: approve --walk <issue-id> [--queue]",
			"c0001 --queue":                         "c0001 is a ticket: use zn approve --walk c0001 [--queue]",
			"nope --queue":                          "approve: unknown tributary \"nope\"",
			"R0001 R0002 --queue":                   "approve: R0001 is not a raft or a ticket",
			"--ruling a-1 c0001 change --x y":       usageRuling + " (unknown option --x)",
			"--ruling a-1 c0001":                    usageRuling,
			"--ruling a-1 c0001 maybe":              usageRuling,
			"--ruling a-1 c0001 approve":            "approve --ruling: ",
			"--ruling a-1 c0001 approve --note x":   "c0001: an approval takes no --note, --lesson, --ask or --into",
			"--ruling a-1 c0001 approve --ask x":    "c0001: an approval takes no --note, --lesson, --ask or --into",
			"--ruling a-1 c0001 approve --into x":   "c0001: an approval takes no --note, --lesson, --ask or --into",
			"--ruling a-1 c0001 approve --lesson x": "c0001: an approval takes no --note, --lesson, --ask or --into",
		} {
			code, out := s.run(s.root, "", nil, strings.Fields(line)...)
			if code == 0 || !strings.Contains(out, want) {
				t.Errorf("approve %s: exit %d, want %q:\n%s", line, code, want, out)
			}
		}
	})
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()
	mine := s.env
	s.env = stateutil.WithEnvOverride(mine, "ZN_DISPATCH", "1")
	code, out := s.run(s.root, "", nil, "--ruling", "a-1", "c0001", "approve")
	s.want(code, 1, out, "a-1: --ruling is refused while ZN_DISPATCH is set")
	code, out = s.run(s.root, "", nil)
	s.want(code, 1, out, "approve is refused while ZN_DISPATCH is set. Run zn approve yourself")
	s.env = mine

	launched := func(answer, models string, exit int, rule bool) (int, string) {
		t.Helper()
		s.write(".models.toml", models)
		var said bytes.Buffer
		code := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &said, Stderr: &said}, []string{"--walk", "c0001"}, Options{
			StdinIsTTY:   func() bool { return true },
			ReadTerminal: func() string { return answer },
			OpenPage:     func(string) error { return nil },
			LaunchCLI: func(_ context.Context, root, model, opening, run string) int {
				if root != s.root || model != "claude-x" || !strings.Contains(opening, "Use the z-approve skill for approval run "+run) {
					t.Errorf("launched %q %q %q", root, model, opening)
				}
				if refused := ""; rule {
					if refused = AddRuling(root, run, Ruling{Ticket: "c0001", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}); refused != "" {
						t.Error(refused)
					}
				}
				return exit
			},
		})
		return code, said.String()
	}
	bin := filepath.Join(filepath.Dir(s.root), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	const claude, grok = "[roles.approve]\nmodel = \"claude-x\"\ncli = \"claude\"\nruntime = \"claude-cli\"\nrank = 1\nmax_tokens = 1000\n", "[roles.approve]\nmodel = \"grok-x\"\ncli = \"grok\"\nruntime = \"grok-cli\"\nrank = 1\nmax_tokens = 1000\n"
	code, out = launched("", "[roles.other]\nmodel = \"claude-x\"\ncli = \"claude\"\nruntime = \"claude-cli\"\nrank = 1\nmax_tokens = 1000\n", 0, false)
	s.want(code, 1, out, ".models.toml names no usable [roles.approve]", "The run is written: zn approve --walk c0001 --queue prints it")
	code, out = launched("", grok, 0, false)
	s.want(code, 1, out, "started interactively only on claude, and [roles.approve] names grok")
	byActivity := "[clis.claude]\nlight = { model = \"claude-x\", effort = \"low\" }\n"
	for _, name := range []string{"idea", "idea-challenge", "design", "design-review", "raft", "raft-review", "code", "final-review", "approve"} {
		byActivity += "[activities." + name + "]\nmax_tokens = 1000\nall = \"light\"\n"
	}
	code, out = launched("", byActivity, 0, false)
	s.want(code, 1, out, "names no usable [activities.approve] (approve: which CLI runs approve?")
	s.env = stateutil.WithEnvOverride(mine, "ZN_CLI", "claude")
	code, out = launched("", grok, 0, false)
	s.want(code, 1, out, "names no usable [roles.approve] (claude cannot deliver approve/normal (grok-x)")
	// /usr/bin is not "no claude": a machine with claude installed there must still refuse the walk.
	s.env = stateutil.WithEnvOverride(mine, "PATH", pathWithoutClaude(t))
	code, out = launched("", claude, 0, false)
	s.want(code, 1, out, "approve: claude is not on PATH")
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nexit 9\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.env = stateutil.WithEnvOverride(mine, "PATH", bin+":"+gittest.CleanPath())
	code, out = launched("n", claude, 0, true)
	s.want(code, 0, out, "starting claude (claude-x) on run", "1 left waiting")
	code, out = launched("y", claude, 3, false)
	s.want(code, 0, out, "claude exited with code 3", "the session wrote no rulings; nothing to apply")
	code, out = launched("n", claude, 3, true)
	s.want(code, 0, out, "apply the 1 rulings it wrote? [y/N]", "not applied: zn approve --apply")
	code, out = launched("Y", claude, 3, true)
	s.want(code, 0, out, "published c0001", "1 approved")

	code, out = s.run(s.root, "", nil, "--walk", "c0001", "--queue")
	s.want(code, 0, out, "nothing waits for approval in c0001 (0 still being worked)")
	s.env = stateutil.WithEnvOverride(stateutil.WithEnvOverride(s.env, "ZN_LIVE", "off"), "ZN_LIVE_DIR", "")
	code, out = s.run(s.root, "", nil, "--queue")
	s.want(code, 0, out, "nothing waits for approval in the folder's project")
	if _, err := os.Stat(filepath.Join(s.root, ".cache", "live", livefacts.FactsFile)); err == nil {
		t.Error("with the live layer off, its facts were written")
	}
}

func TestRefreshAllWritesProjectNameAndRewritesRootKey(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n")
	s.issue("c0001", "wait", "S.")
	s.write(issueDir("c0001")+"/c0001.md", strings.Replace(
		func() string {
			b, err := os.ReadFile(filepath.Join(s.root, issueDir("c0001")+"/c0001.md"))
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}(),
		"depends_on: []", "depends_on: []\ntributary: alpha", 1,
	))
	s.git(s.root, "add", "-A")
	s.git(s.root, "commit", "-qm", "seed")
	s.git(s.root, "push", "-q", "-u", "origin", "main")
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env}

	wrote, err := RefreshAll(context.Background(), env, s.root)
	if err != nil || !wrote {
		t.Fatalf("first RefreshAll = %v, %v", wrote, err)
	}
	approvalsPath := filepath.Join(s.live, livefacts.FactsFile)
	readProjects := func() string {
		t.Helper()
		raw, err := os.ReadFile(approvalsPath)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Themes []struct {
				Project string `json:"project"`
				ID      string `json:"id"`
			} `json:"themes"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, th := range doc.Themes {
			out = append(out, th.Project+"/"+th.ID)
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	if got := readProjects(); got != "z-nile/alpha" {
		t.Fatalf("projects = %q, want z-nile/alpha", got)
	}
	// Second run with unchanged registry name writes nothing.
	if wrote, err := RefreshAll(context.Background(), env, s.root); err != nil || wrote {
		t.Fatalf("second RefreshAll = %v, %v, want false", wrote, err)
	}
	// Simulate pre-f0588 approvals.json holding tracker root ".trackers/z-nile"; RefreshAll must rewrite it.
	raw, err := os.ReadFile(approvalsPath)
	if err != nil {
		t.Fatal(err)
	}
	stale := strings.ReplaceAll(string(raw), `"project":"z-nile"`, `"project":".trackers/z-nile"`)
	if err := os.WriteFile(approvalsPath, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readProjects(); got != ".trackers/z-nile/alpha" {
		t.Fatalf("stale projects = %q", got)
	}
	if wrote, err := RefreshAll(context.Background(), env, s.root); err != nil || !wrote {
		t.Fatalf("rewrite RefreshAll = %v, %v, want true", wrote, err)
	}
	if got := readProjects(); got != "z-nile/alpha" {
		t.Fatalf("after rewrite projects = %q, want z-nile/alpha", got)
	}
}

func TestIsNonFastForward(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		stderr string
		want   bool
	}{
		{"! [rejected] R0001/1/c0001 -> R0001/1/c0001 (fetch first)", true},
		{"! [rejected] R0001/1/c0001 -> R0001/1/c0001 (non-fast-forward)", true},
		{"Updates were rejected because the tip of your current branch is behind", true},
		{"error: failed to push some refs (NON-FAST-FORWARD)", true},
		{"remote: error: denying non-hidden ref (receive.hideRefs)", false},
		{"fatal: repository not found", false},
		{"", false},
	} {
		if got := isNonFastForward(c.stderr); got != c.want {
			t.Errorf("isNonFastForward(%q) = %v, want %v", c.stderr, got, c.want)
		}
	}
}

func TestOriginLayerHelpers(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.write(".trackers/z-nile/rafts/active/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: One\nslug: one\nissues: [c0001]\ndesign: ready\nstatus: active-a-b-c\n---\n")
	s.write(".trackers/z-nile/rafts/R0002/R0002.md", "---\nid: R0002\ntype: chore\ntitle: Two\nslug: two\nissues: [c0002]\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
	s.write(".trackers/z-nile/rafts/done/R0003/R0003.md", "---\nid: R0003\ntype: chore\ntitle: Three\nslug: three\nissues: [c0003]\ndesign: ready\nstatus: done-a-b-c\n---\n")
	s.push()
	// Seed remote layer refs R0001/1/c0001, R0001/2/c0002, and a bogus local refs/heads/origin/R0001/9/c0009.
	head := s.git(s.root, "rev-parse", "HEAD")
	s.git(s.root, "update-ref", "refs/remotes/origin/R0001/1/c0001", head)
	s.git(s.root, "update-ref", "refs/remotes/origin/R0001/2/c0002", head)
	s.git(s.root, "update-ref", "refs/heads/origin/R0001/9/c0009", head)
	s.git(s.root, "update-ref", "refs/remotes/origin/R0002/1/c0002", head)

	r, err := newReader(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if !r.raftActiveOnMain("R0001") {
		t.Error("expected R0001 active on origin/main")
	}
	for _, inactive := range []string{"R0002", "R0003", "R0004", "c0001"} {
		if r.raftActiveOnMain(inactive) {
			t.Errorf("expected %s not active on origin/main", inactive)
		}
	}
	name, ref := r.originTopLayer("R0001")
	if name != "R0001/2/c0002" || ref != "refs/remotes/origin/R0001/2/c0002" {
		t.Errorf("originTopLayer(R0001) = (%q, %q), want (R0001/2/c0002, refs/remotes/origin/R0001/2/c0002)", name, ref)
	}
}

func TestOriginLayerMalformedGuessesRefused(t *testing.T) {
	t.Parallel()
	const (
		raftRel  = ".trackers/z-nile/rafts/active/R0001"
		issueRel = ".trackers/z-nile/issues/active/c0001"
		raftDoc  = "---\nid: R0001\ntype: chore\ntitle: One\nslug: one\nissues: [c0001]\ndesign: ready\nstatus: active-a-b-c\n---\n"
		issueDoc = "---\nid: c0001\ntype: chore\ntitle: One\nslug: one\nraft: R0001\ndesign: ready\nstatus: active-a-b-c\n---\n\n# c0001: One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n- D.\n\n## Acceptance criteria\n- AC1: ok.\n\n## Test plan\n- test.\n\n## Open to the human\nnone\n"
		checkSh  = "#!/usr/bin/env bash\necho ok\n"
	)
	runCase := func(t *testing.T, guesses string, wantErr string) {
		t.Helper()
		s := newSite(t)
		s.write(raftRel+"/R0001.md", raftDoc)
		s.write(issueRel+"/c0001.md", issueDoc)
		s.write(issueRel+"/check.sh", checkSh)
		s.push()
		// Create layer branch on origin with guesses.md present only on the layer (not origin/main).
		s.git(s.root, "checkout", "-q", "-b", "R0001/1/c0001")
		s.write(issueRel+"/guesses.md", guesses)
		if wantErr == "" {
			writeTestExplainer(t, s.root, filepath.Join(s.root, issueRel), "c0001")
			s.git(s.root, "add", issueRel+"/explainer.html")
		}
		s.git(s.root, "add", issueRel+"/guesses.md")
		s.git(s.root, "commit", "-q", "-m", "layer guesses")
		s.git(s.root, "push", "-q", "origin", "R0001/1/c0001")
		originDir := filepath.Join(filepath.Dir(s.root), "origin.git")
		beforeTip := s.git(originDir, "rev-parse", "refs/heads/R0001/1/c0001")
		// Return main checkout to main so no local worktree holds R0001.
		s.git(s.root, "checkout", "-q", "main")
		s.git(s.root, "branch", "-q", "-D", "R0001/1/c0001")
		s.git(s.root, "fetch", "-q", "origin")

		var said bytes.Buffer
		code := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &said, Stderr: &said}, []string{"c0001"}, Options{
			StdinIsTTY:   func() bool { return true },
			ReadTerminal: func() string { return "y" },
			OpenPage:     func(string) error { return nil },
		})
		afterTip := s.git(originDir, "rev-parse", "refs/heads/R0001/1/c0001")
		if wantErr != "" {
			if code == 0 || !strings.Contains(said.String(), wantErr) {
				t.Fatalf("approve c0001 exit %d, want error containing %q:\n%s", code, wantErr, said.String())
			}
			if afterTip != beforeTip {
				t.Fatalf("origin refs/heads/R0001/1/c0001 moved from %s to %s on refused approval", beforeTip, afterTip)
			}
			return
		}
		if code != 0 {
			t.Fatalf("approve c0001 exit %d, want 0:\n%s", code, said.String())
		}
		if afterTip == beforeTip {
			t.Fatalf("origin refs/heads/R0001/1/c0001 did not advance on valid approval")
		}
	}

	t.Run("malformed line refused", func(t *testing.T) {
		t.Parallel()
		runCase(t, "# guesses\n- G1 broken\n", "guesses.md")
	})
	t.Run("empty file refused", func(t *testing.T) {
		t.Parallel()
		runCase(t, "", `the first line must be "# guesses"`)
	})
	t.Run("valid file accepted", func(t *testing.T) {
		t.Parallel()
		runCase(t, "# guesses\n- G1 (build, 2026-12-19): format. Chose: row. Why: clear.\n", "")
	})
}

func TestMaybeAutoLandDefersAndSkipsMissingRaft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var out bytes.Buffer
	called := false
	runDone := func(_ context.Context, _ guardutil.Env, _ []string) int {
		called = true
		return 0
	}
	landed, code := MaybeAutoLand(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"ZN_APPROVE_NO_DONE=1"},
		Stdout:   &out,
		Stderr:   &out,
	}, dir, "R0001", runDone)
	if landed || code != 0 || called || out.Len() != 0 {
		t.Fatalf("expected silent defer, got landed=%v code=%d called=%v out=%q", landed, code, called, out.String())
	}
	landed, code = MaybeAutoLand(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  nil,
		Stdout:   &out,
		Stderr:   &out,
	}, dir, "R9999", runDone)
	if landed || code != 0 || called || out.Len() != 0 {
		t.Fatalf("expected silent skip on missing raft, got landed=%v code=%d called=%v out=%q", landed, code, called, out.String())
	}
}

func seedDispatchedActiveRaft(t *testing.T, s *site, raftID string, issueIDs []string, onRaft string) string {
	t.Helper()
	const root = ".trackers/z-nile"
	raftDir := root + "/rafts/active/" + raftID
	var docRows []string
	var fileRows []string
	for _, id := range issueIDs {
		issueRel := root + "/issues/active/" + id
		s.write(issueRel+"/"+id+".md", "---\nid: "+id+"\ntype: chore\ntitle: Demo "+id+"\nslug: demo-"+id+"\nraft: "+raftID+"\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\ncreated: 2026-12-06\nidea: challenged\nstatus: active-a-b-c\n---\n\n# "+id+": Demo "+id+"\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n### Short note\n- Problem: P.\n- Change: C.\n- Files: `z-nile/"+id+".txt`\n- Test: `check.sh`\n- Risk: Low.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n")
		s.write(issueRel+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
		docRows = append(docRows,
			"| "+id+":P1: P. | "+issueRel+"/"+id+".md:18 | "+issueRel+"/check.sh:2 | z-nile/"+id+".txt:1 |",
			"| "+id+":S1: S. | "+issueRel+"/"+id+".md:21 | "+issueRel+"/check.sh:2 | z-nile/"+id+".txt:1 |",
			"| "+id+":AC1: ok | "+issueRel+"/"+id+".md:36 | "+issueRel+"/check.sh:2 | z-nile/"+id+".txt:1 |",
		)
		fileRows = append(fileRows, "| z-nile/"+id+".txt | "+id+":P1, "+id+":S1, "+id+":AC1 |")
	}
	s.write(raftDir+"/"+raftID+".md", "---\nid: "+raftID+"\ntype: chore\ntitle: Demo "+raftID+"\nslug: demo-"+raftID+"\nissues: ["+strings.Join(issueIDs, ", ")+"]\ndesign: ready\nrisk: easy\nstatus: active-a-b-c\n---\n\n# "+raftID+": Demo "+raftID+"\n")
	s.write(raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	s.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	s.git(s.root, "add", "-A")
	msg := "tracker: ready " + raftID + " " + strings.Join(issueIDs, " ")
	if onRaft != "" {
		msg += "\n\nOn: " + onRaft
	}
	s.git(s.root, "commit", "-q", "-m", msg)
	s.git(s.root, "push", "-q", "origin", "main")

	wt := filepath.Join(s.root, ".worktree", raftID)
	s.git(s.root, "worktree", "add", "-q", "--detach", wt, "origin/main")
	var lastSHA string
	var topLayer string
	for i, id := range issueIDs {
		layer := raftID + "/" + string(rune('1'+i)) + "/" + id
		topLayer = layer
		s.git(wt, "checkout", "-q", "-b", layer)
		p := filepath.Join(wt, "z-nile", id+".txt")
		if err := os.WriteFile(p, []byte("change "+id+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gp := filepath.Join(wt, root, "issues/active", id, "guesses.md")
		if err := os.WriteFile(gp, []byte("# guesses\n- G1 (build, 2026-12-19): choice. Chose: val. Why: reason.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		writeTestExplainer(t, wt, filepath.Join(wt, root, "issues/active", id), id)
		s.git(wt, "add", "-A")
		s.git(wt, "commit", "-q", "-m", id+": Demo "+id)
		lastSHA = s.git(wt, "rev-parse", "HEAD")
		s.git(wt, "push", "-q", "-u", "origin", layer)
	}
	traceText := "# Trace: " + raftID + "\n\nCommit: " + lastSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n" + strings.Join(docRows, "\n") + "\n\n## Source files\n\n| file | claims |\n|---|---|\n" + strings.Join(fileRows, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(wt, raftDir, "trace.md"), []byte(traceText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, raftDir, "final-review-001.md"), []byte("# Review 001: "+raftID+" (final mode)\n\nNo findings.\n\nVerdict: approve\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.git(wt, "add", "-A")
	s.git(wt, "commit", "-q", "-m", raftID+": trace and review")
	s.git(wt, "push", "-q", "origin", topLayer)
	return wt
}

func TestDispatchedMultiMemberUnapprovedGuessesBlockAutoLand(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	wt := seedDispatchedActiveRaft(t, s, "R0010", []string{"c0010", "c0020"}, "")

	var doneCalls []string
	var said bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &said, Stderr: &said}
	opts := Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { return nil },
		RunDone: func(_ context.Context, _ guardutil.Env, args []string) int {
			doneCalls = append(doneCalls, strings.Join(args, " "))
			return 0
		},
	}

	// Approving only c0010 must NOT treat c0020's unapproved guesses as approved.
	code := RunWithOptions(context.Background(), env, []string{"c0010"}, opts)
	if code != 0 {
		t.Fatalf("approve c0010 exit %d, want 0:\n%s", code, said.String())
	}
	if !strings.Contains(said.String(), "It lands with R0010: pushed to R0010/2/c0020, nothing to publish.") {
		t.Fatalf("partial approve must preserve count() line:\n%s", said.String())
	}
	if len(doneCalls) != 0 {
		t.Fatalf("partial approve on dispatched raft with unapproved sibling guesses must not invoke done, got %v\n%s", doneCalls, said.String())
	}
	if fact := CollectLandFact(context.Background(), env, wt, "R0010", false); fact.AllApproved {
		t.Fatalf("expected AllApproved=false while c0020 has unapproved guesses, got %+v", fact)
	}

	// Approving c0020 now satisfies all approvals and triggers done once.
	said.Reset()
	code = RunWithOptions(context.Background(), env, []string{"c0020"}, opts)
	if code != 0 {
		t.Fatalf("approve c0020 exit %d, want 0:\n%s", code, said.String())
	}
	if len(doneCalls) != 1 || doneCalls[0] != "R0010" {
		t.Fatalf("expected done R0010 after second approval, got %v\n%s", doneCalls, said.String())
	}
}

func TestApplyOrdersRaftsByBandAndPreservesAppliedOnDoneFailure(t *testing.T) {
	t.Parallel()
	newPair := func(t *testing.T) (*site, string) {
		t.Helper()
		s := newSite(t)
		wt1 := seedDispatchedActiveRaft(t, s, "R0010", []string{"c0010"}, "")
		wt2 := seedDispatchedActiveRaft(t, s, "R0020", []string{"c0020"}, "R0010")
		runID := "20261219T180000Z-aaaa"
		var qRows []QueueRow
		var rRows []Ruling
		for _, item := range []struct {
			id, raft, wt string
		}{
			{"c0020", "R0020", wt2},
			{"c0010", "R0010", wt1},
		} {
			issuePath := filepath.Join(item.wt, ".trackers/z-nile/issues/active", item.id)
			docRaw, err := os.ReadFile(filepath.Join(issuePath, item.id+".md"))
			if err != nil {
				t.Fatal(err)
			}
			checkRaw, err := os.ReadFile(filepath.Join(issuePath, "check.sh"))
			if err != nil {
				t.Fatal(err)
			}
			guessRaw, err := os.ReadFile(filepath.Join(issuePath, "guesses.md"))
			if err != nil {
				t.Fatal(err)
			}
			parts, err := query.BuildContract(string(docRaw), string(checkRaw), nil, string(guessRaw))
			if err != nil {
				t.Fatalf("BuildContract(%s): %v", item.id, err)
			}
			h := query.HashContract(parts)
			enc, _ := query.EncodePartHashes(parts)
			qRows = append(qRows, QueueRow{
				ID:    item.id,
				Place: ".worktree/" + item.raft,
				Hash:  h,
				State: "waits",
				Parts: enc,
				Why:   "no approval (1 guesses)",
			})
			rRows = append(rRows, Ruling{
				Ticket: item.id,
				Guess:  "-",
				Action: "approve",
				Stage:  "-",
				Note:   "-",
				Lesson: "-",
				Ask:    "-",
				Into:   "-",
			})
		}
		if err := WriteRun(s.root, runID, qRows, "# brief\n"); err != nil {
			t.Fatal(err)
		}
		for _, r := range rRows {
			if msg := AddRuling(s.root, runID, r); msg != "" {
				t.Fatalf("AddRuling(%s): %s", r.Ticket, msg)
			}
		}
		return s, runID
	}

	// Verify band ordering (R0010 before R0020) and that RunDone failure keeps applied.tsv intact,
	// warns naming `./zn done R0010`, and returns the non-zero exit code.
	s, runID := newPair(t)
	var doneCalls []string
	var said bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &said, Stderr: &said}
	code := RunWithOptions(context.Background(), env, []string{"--apply", runID}, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { return nil },
		RunDone: func(_ context.Context, _ guardutil.Env, args []string) int {
			doneCalls = append(doneCalls, strings.Join(args, " "))
			if args[0] == "R0010" {
				return 7
			}
			return 0
		},
	})
	if code != 7 {
		t.Fatalf("expected apply to return RunDone failure exit code 7, got %d:\n%s", code, said.String())
	}
	if len(doneCalls) == 0 || doneCalls[0] != "R0010" {
		t.Fatalf("expected R0010 (band 0) before R0020 (band 1), got %v\n%s", doneCalls, said.String())
	}
	if !strings.Contains(said.String(), "zn done R0010") {
		t.Fatalf("expected stderr warning naming './zn done R0010':\n%s", said.String())
	}
	appliedBytes, err := os.ReadFile(filepath.Join(s.root, ".cache", "approve", runID, AppliedFile))
	if err != nil {
		t.Fatalf("expected applied.tsv preserved on done failure: %v", err)
	}
	applied := string(appliedBytes)
	if !strings.Contains(applied, "c0010") || !strings.Contains(applied, "c0020") || !strings.Contains(applied, "recorded") {
		t.Fatalf("expected both recorded approvals preserved in applied.tsv, got:\n%s", applied)
	}

	// Verify deterministic ordering (R0010 before R0020 even when c0020 is ruled first) and both execute when RunDone succeeds.
	bands, _ := DepGraphBands([]DepUnit{{ID: "R0020", WaitsOn: []string{"R0010"}}, {ID: "R0010"}})
	if bands["R0010"] >= bands["R0020"] {
		t.Fatalf("expected band(R0010) < band(R0020), got %v", bands)
	}
	s2 := newSite(t)
	wtA := seedDispatchedActiveRaft(t, s2, "R0010", []string{"c0010"}, "")
	wtB := seedDispatchedActiveRaft(t, s2, "R0020", []string{"c0020"}, "")
	runID2 := "20261219T180001Z-bbbb"
	var qRows2 []QueueRow
	var rRows2 []Ruling
	for _, item := range []struct {
		id, raft, wt string
	}{
		{"c0020", "R0020", wtB},
		{"c0010", "R0010", wtA},
	} {
		issuePath := filepath.Join(item.wt, ".trackers/z-nile/issues/active", item.id)
		docRaw, _ := os.ReadFile(filepath.Join(issuePath, item.id+".md"))
		checkRaw, _ := os.ReadFile(filepath.Join(issuePath, "check.sh"))
		guessRaw, _ := os.ReadFile(filepath.Join(issuePath, "guesses.md"))
		parts, err := query.BuildContract(string(docRaw), string(checkRaw), nil, string(guessRaw))
		if err != nil {
			t.Fatalf("BuildContract(%s): %v", item.id, err)
		}
		h := query.HashContract(parts)
		enc, _ := query.EncodePartHashes(parts)
		qRows2 = append(qRows2, QueueRow{ID: item.id, Place: ".worktree/" + item.raft, Hash: h, State: "waits", Parts: enc, Why: "no approval (1 guesses)"})
		rRows2 = append(rRows2, Ruling{Ticket: item.id, Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"})
	}
	if err := WriteRun(s2.root, runID2, qRows2, "# brief\n"); err != nil {
		t.Fatal(err)
	}
	for _, r := range rRows2 {
		if msg := AddRuling(s2.root, runID2, r); msg != "" {
			t.Fatalf("AddRuling(%s): %s", r.Ticket, msg)
		}
	}
	var order []string
	var said2 bytes.Buffer
	code2 := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s2.root, Environ: s2.env, Stdout: &said2, Stderr: &said2}, []string{"--apply", runID2}, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { return nil },
		RunDone: func(_ context.Context, _ guardutil.Env, args []string) int {
			order = append(order, args[0])
			return 0
		},
	})
	if code2 != 0 {
		t.Fatalf("expected apply exit 0, got %d:\n%s", code2, said2.String())
	}
	if !slices.Equal(order, []string{"R0010", "R0020"}) {
		t.Fatalf("expected RunDone order [R0010 R0020], got %v\n%s", order, said2.String())
	}
}

// f0531 C6: when AppendCandidate fails after rulings.tsv is written, approve --ruling exits non-zero and prints the
// exact candidate line for the owner to add by hand.
func TestRulingTasteAppendFailureC6(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	runID := "20261219T190000Z-cccc"
	if err := WriteRun(s.root, runID, []QueueRow{
		{ID: "c0010", Place: ".worktree/R0010", Hash: "abc123", State: "waits", Parts: "design=abc", Why: "no approval"},
	}, "# brief\n"); err != nil {
		t.Fatal(err)
	}
	candPath := filepath.Join(s.root, ".cache", "taste-candidates.md")
	if err := os.MkdirAll(filepath.Dir(candPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(candPath, []byte("# Taste candidates\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(candPath, 0o644) })

	var out, errBuf bytes.Buffer
	code := RunWithOptions(context.Background(), guardutil.Env{
		RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf,
	}, []string{"--ruling", runID, "c0010", "approve", "--taste", "Keep it small"}, Options{
		StdinIsTTY: func() bool { return false },
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit when taste-candidates.md is read-only (stdout=%q stderr=%q)", out.String(), errBuf.String())
	}
	rulingsRaw, err := os.ReadFile(filepath.Join(RunDir(s.root, runID), RulingsFile))
	if err != nil {
		t.Fatalf("expected rulings.tsv to be written: %v", err)
	}
	if !strings.Contains(string(rulingsRaw), "c0010\t-\tapprove") {
		t.Fatalf("rulings.tsv missing ruling row:\n%s", string(rulingsRaw))
	}
	msg := errBuf.String()
	if !strings.Contains(msg, "the ruling is written, but its taste candidate is not") {
		t.Fatalf("stderr missing failure prefix: %q", msg)
	}
	wantSuffix := "c0010 run " + runID + ": Keep it small"
	if !strings.Contains(msg, wantSuffix) {
		t.Fatalf("stderr missing manual candidate line %q: %q", wantSuffix, msg)
	}
}

func TestRefreshAllDoesNotFetchAndFailsOnCorruptStackHold(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	liveDir := filepath.Join(s.root, ".cache", "live")
	env := append(append([]string(nil), s.env...), "ZN_LIVE_DIR="+liveDir)
	// Point origin at an unreachable path: RefreshAll must succeed without fetching.
	s.git(s.root, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "unreachable.git"))
	if _, err := RefreshAll(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: env}, s.root); err != nil {
		t.Fatalf("RefreshAll with unreachable origin failed (must not fetch): %v", err)
	}
	// Corrupt refs/zn/state/stack-hold locally: RefreshAll must fail closed instead of ignoring it.
	badFile := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badFile, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	badBlob := strings.TrimSpace(s.git(s.root, "hash-object", "-w", badFile))
	mktree := func(entry string) string {
		cmd := exec.Command(gittest.RealGit(t), "mktree")
		cmd.Dir = s.root
		cmd.Env = s.env
		cmd.Stdin = strings.NewReader(entry)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("mktree %q: %v\n%s", entry, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	rt := mktree("100644 blob " + badBlob + "\tR0020.json\n")
	rootTree := mktree("040000 tree " + rt + "\trafts\n")
	commitSHA := strings.TrimSpace(s.git(s.root, "commit-tree", rootTree, "-m", "corrupt hold"))
	s.git(s.root, "update-ref", "refs/zn/state/stack-hold", commitSHA)
	if _, err := RefreshAll(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: env}, s.root); err == nil {
		t.Fatalf("expected RefreshAll to fail closed on corrupt refs/zn/state/stack-hold")
	}
}

func TestApprovableOpenGap(t *testing.T) {
	t.Parallel()
	readyDoc := "---\nid: c0010\ndesign: ready\n---\n"
	okCheck := func() bool { return true }
	noGap := func() (string, error) { return "", nil }

	t.Run("nil openGap fails closed", func(t *testing.T) {
		t.Parallel()
		err := approvable("c0010", readyDoc, nil, nil, okCheck)
		if err == nil || !strings.Contains(err.Error(), "open-list check missing") {
			t.Fatalf("got %v, want open-list check missing", err)
		}
	})

	t.Run("openGap error propagates", func(t *testing.T) {
		t.Parallel()
		err := approvable("c0010", readyDoc, func() (string, error) {
			return "", stateutil.CLIFail("boom")
		}, nil, okCheck)
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("got %v, want boom", err)
		}
	})

	t.Run("openGap gap returned before OpenWaiting", func(t *testing.T) {
		t.Parallel()
		docWithBullet := readyDoc + "\n## Open to the human\n- F9: extra bullet\n"
		err := approvable("c0010", docWithBullet, func() (string, error) {
			return "open to the human (F1): record each under ## Open to the human with Ruled (user, YYYY-MM-DD):", nil
		}, nil, okCheck)
		if err == nil || !strings.Contains(err.Error(), "c0010: open to the human (F1)") {
			t.Fatalf("got %v, want openGap refusal before OpenWaiting", err)
		}
	})

	t.Run("extra unruled bullet outside latest design review still caught by OpenWaiting", func(t *testing.T) {
		t.Parallel()
		docWithBullet := readyDoc + "\n## Open to the human\n- F9: extra bullet\n"
		err := approvable("c0010", docWithBullet, noGap, nil, okCheck)
		if err == nil || !strings.Contains(err.Error(), "unruled open-list bullet (F9)") {
			t.Fatalf("got %v, want OpenWaiting refusal for F9", err)
		}
	})
}

func TestWarnPageNotOnMain(t *testing.T) {
	t.Parallel()
	var lines []string
	warn := func(format string, args ...any) {
		lines = append(lines, strings.TrimSpace(string(bytes.TrimSpace([]byte(format)))))
	}
	WarnPageNotOnMain(warn, "p/explainer.html", "same", "same", true)
	if len(lines) != 0 {
		t.Fatalf("identical page should be silent, got %v", lines)
	}
	lines = nil
	WarnPageNotOnMain(warn, "p/explainer.html", "new", "old", true)
	if len(lines) != 1 || !strings.Contains(lines[0], "the old page") {
		t.Fatalf("modified page should warn old page, got %v", lines)
	}
	lines = nil
	WarnPageNotOnMain(warn, "p/explainer.html", "local", "", false)
	if len(lines) != 1 || !strings.Contains(lines[0], "no page") {
		t.Fatalf("missing main page should warn no page, got %v", lines)
	}
}

func TestApproveExplainerGates(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	s.push()

	// Missing explainer page refuses before opening or prompting on origin/main plumbing path.
	opened := false
	var said bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &said, Stderr: &said}
	code := RunWithOptions(context.Background(), env, []string{"c0001"}, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { opened = true; return nil },
	})
	if code == 0 || opened || !strings.Contains(said.String(), "the explainer page does not hold") {
		t.Fatalf("missing page on main: code=%d opened=%v out=%q", code, opened, said.String())
	}

	// Valid explainer page opens, refuses "n" and EOF, and approves on "yes".
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()
	for _, tc := range []struct {
		name, ans, want string
		wantCode        int
	}{
		{"n refused", "n", "not approved (n)", 1},
		{"eof refused", "", "not approved (no answer)", 1},
		{"yes approved", "yes", "published c0001", 0},
	} {
		said.Reset()
		opened = false
		code = RunWithOptions(context.Background(), env, []string{"c0001"}, Options{
			StdinIsTTY:   func() bool { return true },
			ReadTerminal: func() string { return tc.ans },
			OpenPage:     func(string) error { opened = true; return nil },
		})
		if code != tc.wantCode || !opened || !strings.Contains(said.String(), tc.want) {
			t.Errorf("%s: code=%d opened=%v want=%q out=%q", tc.name, code, opened, tc.want, said.String())
		}
	}
}

func TestPickScopedTributary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	projRoot := filepath.Join(root, ".trackers", "z-nile")
	if err := os.MkdirAll(projRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projRoot, "tributaries.toml"), []byte(
		"[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline\"\n\n"+
			"[[tributary]]\nname = \"polish\"\npurpose = \"Polish\"\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	list := []ticket{
		{item: store.Item{ID: "f0001", Root: ".trackers/z-nile"}, front: map[string]string{"tributary": "pipeline"}, unit: "R0001", deps: []string{"f0002"}},
		{item: store.Item{ID: "f0002", Root: ".trackers/z-nile"}, front: map[string]string{"tributary": "other"}, unit: "f0002"},
		{item: store.Item{ID: "f0003", Root: ".trackers/z-nile"}, front: map[string]string{}, unit: "R0002"},
		{item: store.Item{ID: "f0004", Root: ".trackers/z-nile"}, front: map[string]string{}, unit: "f0004"},
	}
	raftTrib := map[string]string{"R0002": "pipeline"}

	gotPipe, err := pickScoped("pipeline", "tributary", ".trackers/z-nile", list, raftTrib)
	if err != nil {
		t.Fatalf("pipeline: %v", err)
	}
	pipeIDs := make(map[string]bool)
	for _, tk := range gotPipe {
		pipeIDs[tk.item.ID] = true
	}
	for _, want := range []string{"f0001", "f0002", "f0003"} {
		if !pipeIDs[want] {
			t.Errorf("pipeline missing %s (got %v)", want, pipeIDs)
		}
	}
	if pipeIDs["f0004"] {
		t.Errorf("pipeline should not include unsorted f0004")
	}

	gotUnsorted, err := pickScoped("unsorted", "tributary", ".trackers/z-nile", list, raftTrib)
	if err != nil {
		t.Fatalf("unsorted: %v", err)
	}
	if len(gotUnsorted) != 1 || gotUnsorted[0].item.ID != "f0004" {
		t.Errorf("unsorted want [f0004], got %+v", gotUnsorted)
	}

	gotEmpty, err := pickScoped("polish", "tributary", ".trackers/z-nile", list, raftTrib)
	if err != nil {
		t.Fatalf("polish: %v", err)
	}
	if len(gotEmpty) != 0 {
		t.Errorf("polish want empty, got %+v", gotEmpty)
	}
}

func TestDigestTableAndConflicts(t *testing.T) {
	t.Parallel()
	rows := []DigestRow{
		{ID: "c0020", Rule: "r1", Hash: "bbbb", Title: "Two\tLine"},
		{ID: "c0010", Rule: "r1", Hash: "aaaa", Title: "One"},
	}
	rendered := RenderDigest(rows)
	parsed, err := ParseDigest(rendered)
	if err != nil {
		t.Fatalf("ParseDigest failed: %v", err)
	}
	if len(parsed) != 2 || parsed[0].ID != "c0010" || parsed[1].ID != "c0020" || parsed[1].Title != "Two Line" {
		t.Fatalf("unexpected parsed digest: %+v", parsed)
	}
	for _, bad := range []string{
		"bad\theader\n",
		"id\trule\thash\ttitle\nc0010\tr1\th\tt\nc0010\tr1\th\tt\n",
		"id\trule\thash\ttitle\nR0001\tr1\th\tt\n",
		"id\trule\thash\ttitle\nc0010\t \th\tt\n",
		"id\trule\thash\ttitle\nc0010\tr1\t \tt\n",
	} {
		if _, err := ParseDigest(bad); err == nil {
			t.Errorf("expected ParseDigest error for %q", bad)
		}
	}

	queue := []QueueRow{
		{ID: "c0010", State: "waits", Hash: "aaaa"},
		{ID: "c0020", State: "waits", Hash: "bbbb"},
	}
	unitOf := map[string]string{"c0010": "R0001"}
	digestR := Ruling{Ticket: "digest", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
	indivR := Ruling{Ticket: "c0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
	raftR := Ruling{Ticket: "R0001", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}

	if got := RulingRefusalWithDigest(queue, nil, digestR, unitOf, nil); got == "" {
		t.Error("expected empty digest refusal")
	}
	if got := RulingRefusalWithDigest(queue, nil, digestR, unitOf, parsed); got != "" {
		t.Errorf("expected digest ruling accepted, got %q", got)
	}
	if got := RulingRefusalWithDigest(queue, []Ruling{indivR}, digestR, unitOf, parsed); got == "" {
		t.Error("expected digest ruling refused when overlapping individual ruling exists")
	}
	if got := RulingRefusalWithDigest(queue, []Ruling{raftR}, digestR, unitOf, parsed); got == "" {
		t.Error("expected digest ruling refused when overlapping raft ruling exists")
	}
	if got := RulingRefusalWithDigest(queue, []Ruling{digestR}, indivR, unitOf, parsed); got == "" {
		t.Error("expected individual ruling refused when digest ruling exists")
	}
	if got := RulingRefusalWithDigest(queue, []Ruling{digestR}, raftR, unitOf, parsed); got == "" {
		t.Error("expected raft ruling refused when digest ruling exists")
	}
}

func TestDetectFailedCheckAndWalkFlags(t *testing.T) {
	t.Parallel()
	mainRoot := t.TempDir()
	dDir := filepath.Join(mainRoot, ".cache", "dispatch", "c0010")
	if err := os.MkdirAll(dDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Non-failure allowlist passes.
	for _, outcome := range []string{"ok", "awaiting-approval", "awaiting-land", "quota"} {
		body := "step\toutcome\tstarted\tended\tquestions\nz-design\t" + outcome + "\t2026-12-24T10:00:00Z\t2026-12-24T10:01:00Z\tno\n"
		if err := os.WriteFile(filepath.Join(dDir, "attempts.tsv"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := detectFailedCheck(nil, nil, store.Item{ID: "c0010"}, "", mainRoot); got != "" {
			t.Errorf("allowlisted outcome %q flagged as %q", outcome, got)
		}
	}
	// Failure outcomes and malformed attempts.tsv flag.
	for _, body := range []string{
		"step\toutcome\tstarted\tended\tquestions\nz-design\tfailed\t2026-12-24T10:00:00Z\t2026-12-24T10:01:00Z\tno\n",
		"step\toutcome\tstarted\tended\tquestions\nz-design\ttripwire\t2026-12-24T10:00:00Z\t2026-12-24T10:01:00Z\tno\n",
		"not-a-valid-header\n",
	} {
		if err := os.WriteFile(filepath.Join(dDir, "attempts.tsv"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := detectFailedCheck(nil, nil, store.Item{ID: "c0010"}, "", mainRoot); got == "" {
			t.Errorf("expected failure flagged for %q", body)
		}
	}

	// Flag mutual exclusion and --project scoping.
	s := newSite(t)
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	for _, badArgs := range [][]string{
		{"--rules", "--queue"},
		{"--rules", "--rule-approve", "r1"},
		{"--rule-approve", "r1", "--rule-reject", "r1"},
		{"--rule-approve", "r1", "--digest", "20261224T120000Z-abcd"},
		{"--digest", "20261224T120000Z-abcd", "--queue"},
		{"--rules", "--bogus"},
		{"--rules", "--project", "no-such-project"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := RunWithOptions(context.Background(), env, badArgs, Options{StdinIsTTY: func() bool { return true }}); code == 0 {
			t.Errorf("expected non-zero exit for args %v, got 0 (out=%q)", badArgs, out.String())
		}
	}
	// loadRulesFromOrigin: missing file returns clean empty with nil error.
	if rf, hasFile, err := loadRulesFromOrigin(context.Background(), env, ".trackers/z-nile"); err != nil || hasFile || rf.Version != 1 {
		t.Errorf("missing rules file: rf=%+v hasFile=%v err=%v", rf, hasFile, err)
	}
}

func TestApplyDigestZeroVerifiedRefusesWithoutMarking(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.issue("c0001", "one", "A.")
	s.push()
	run := RunID(time.Now().UTC(), 0x1234)
	queue := []QueueRow{{ID: "c0001", Place: originMain, Hash: "stalehash", State: "waits", Parts: "-", Why: "test"}}
	if err := WriteRun(s.root, run, queue, "# brief\n"); err != nil {
		t.Fatal(err)
	}
	if err := WriteDigest(s.root, run, []DigestRow{{ID: "c0001", Rule: "r1", Hash: "stalehash", Title: "One"}}); err != nil {
		t.Fatal(err)
	}
	r := Ruling{Ticket: digestTicket, Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
	if refused := AddRulingWithDigest(s.root, run, r, nil); refused != "" {
		t.Fatalf("AddRulingWithDigest refused: %s", refused)
	}
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	prompted := false
	code := RunWithOptions(context.Background(), env, []string{"--apply", run}, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { prompted = true; return "y" },
	})
	if code == 0 {
		t.Fatalf("expected non-zero exit when 0 digest tickets verify, out=%q err=%q", out.String(), errBuf.String())
	}
	if prompted {
		t.Fatal("must not prompt when 0 digest tickets remain eligible")
	}
	found, err := ReadRun(s.root, run)
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Applied) != 0 {
		t.Fatalf("must not mark applied.tsv on 0-verified refusal, got %+v", found.Applied)
	}
}

func TestDigestApplyLifecycleAndConflicts(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	rules := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	s.write(".trackers/z-nile/approval-rules.toml", rules)
	s.issue("c0001", "one", "A.")
	s.issue("c0002", "two", "B.")
	for _, id := range []string{"c0001", "c0002"} {
		docRel := issueDir(id) + "/" + id + ".md"
		raw, _ := os.ReadFile(filepath.Join(s.root, docRel))
		s.write(docRel, strings.Replace(string(raw), "risk: normal", "risk: easy\napproval: pre-code", 1))
		writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir(id)), id)
	}
	s.push()

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	if code := RunWithOptions(context.Background(), env, []string{"--queue"}, Options{}); code != 0 {
		t.Fatalf("--queue failed (%d): %s", code, errBuf.String())
	}
	var runID string
	for _, line := range strings.Split(out.String(), "\n") {
		if rest, ok := strings.CutPrefix(line, "approval run "); ok {
			runID, _, _ = strings.Cut(rest, ":")
			break
		}
	}
	if runID == "" {
		t.Fatalf("no run id in queue output:\n%s", out.String())
	}

	// Conflicting change ruling on a digest member blocks --digest.
	conflictR := Ruling{Ticket: "c0001", Guess: "-", Action: "change", Stage: "design", Note: "hold", Lesson: "-", Ask: "-", Into: "-"}
	if err := os.WriteFile(filepath.Join(RunDir(s.root, runID), RulingsFile), []byte(RenderRulings([]Ruling{conflictR})), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{StdinIsTTY: func() bool { return true }, ReadTerminal: func() string { return "y" }}); code == 0 || !strings.Contains(errBuf.String(), "conflicting ruling") {
		t.Fatalf("expected --digest conflict refusal, got code=%d err=%q", code, errBuf.String())
	}

	// Clear conflict, run --digest happy path, then verify idempotent re-run.
	if err := os.WriteFile(filepath.Join(RunDir(s.root, runID), RulingsFile), []byte(RenderRulings(nil)), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{StdinIsTTY: func() bool { return true }, ReadTerminal: func() string { return "y" }}); code != 0 {
		t.Fatalf("--digest happy path failed (%d): out=%s err=%s", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{StdinIsTTY: func() bool { return true }, ReadTerminal: func() string { return "y" }}); code != 0 || !strings.Contains(out.String(), "already applied") {
		t.Fatalf("--digest idempotent re-run failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}

func TestGatherUsesStandingFrontOverStaleLocal(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	rules := "version = 1\n\n[[rule]]\nid = \"small-chore\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\nmax_size = 100\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	s.write(".trackers/z-nile/approval-rules.toml", rules)
	s.issue("c0001", "one", "A.")
	docRel := issueDir("c0001") + "/c0001.md"
	rawDoc, err := os.ReadFile(filepath.Join(s.root, docRel))
	if err != nil {
		t.Fatal(err)
	}
	// origin/main has size: 250 (exceeds max_size=100); unpulled local main will still hold size: 20.
	large := strings.Replace(string(rawDoc), "risk: normal", "risk: easy\napproval: pre-code\nsize: 250", 1)
	s.write(docRel, large)
	s.push()
	localSmall := strings.Replace(string(rawDoc), "risk: normal", "risk: easy\napproval: pre-code\nsize: 20", 1)
	if err := os.WriteFile(filepath.Join(s.root, docRel), []byte(localSmall), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	if code := RunWithOptions(context.Background(), env, []string{"--queue"}, Options{}); code != 0 {
		t.Fatalf("--queue failed (%d): %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "digest (") {
		t.Fatalf("stale local size:20 must not override origin/main size:250:\n%s", out.String())
	}
}

func TestApplyDigestPinsContractHashAcrossConfirm(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	rules := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	s.write(".trackers/z-nile/approval-rules.toml", rules)
	s.issue("c0001", "one", "A.")
	docRel := issueDir("c0001") + "/c0001.md"
	rawDoc, _ := os.ReadFile(filepath.Join(s.root, docRel))
	s.write(docRel, strings.Replace(string(rawDoc), "risk: normal", "risk: easy\napproval: pre-code", 1))
	writeTestExplainer(t, s.root, filepath.Join(s.root, issueDir("c0001")), "c0001")
	s.push()

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	if code := RunWithOptions(context.Background(), env, []string{"--queue"}, Options{}); code != 0 {
		t.Fatalf("--queue failed (%d): %s", code, errBuf.String())
	}
	var runID string
	for _, line := range strings.Split(out.String(), "\n") {
		if rest, ok := strings.CutPrefix(line, "approval run "); ok {
			runID, _, _ = strings.Cut(rest, ":")
			break
		}
	}
	out.Reset()
	errBuf.Reset()
	code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{
		StdinIsTTY: func() bool { return true },
		ReadTerminal: func() string {
			// Mutate contract on origin/main while confirmation prompt is open.
			raw, _ := os.ReadFile(filepath.Join(s.root, docRel))
			s.write(docRel, strings.Replace(string(raw), "A.", "Mutated during confirm.", 1))
			s.push()
			return "y"
		},
	})
	if code == 0 {
		t.Fatalf("expected hash-pin refusal when contract drifts during confirm, out=%q err=%q", out.String(), errBuf.String())
	}
	found, err := ReadRun(s.root, runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Applied) != 0 {
		t.Fatalf("must not mark applied.tsv on confirm-time drift, got %+v", found.Applied)
	}
}

func TestDecideRuleRefusesConcurrentChange(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	initial := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"proposed\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\n"
	s.write(".trackers/z-nile/approval-rules.toml", initial)
	s.push()

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	code := RunWithOptions(context.Background(), env, []string{"--rule-reject", "chore-easy"}, Options{
		StdinIsTTY: func() bool { return true },
		ReadTerminal: func() string {
			// Concurrent terminal approves chore-easy before this terminal presses y.
			concurrent := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:other\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
			s.write(".trackers/z-nile/approval-rules.toml", concurrent)
			s.push()
			return "y"
		},
	})
	if code == 0 || !strings.Contains(errBuf.String(), "concurrently") {
		t.Fatalf("expected concurrent modification refusal, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}

func TestApplyDigestPinsWorktreeContractHashAcrossConfirm(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	rules := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	s.write(".trackers/z-nile/approval-rules.toml", rules)
	s.push()

	wt := filepath.Join(s.root, ".worktree", "prep-wt1")
	s.git(s.root, "worktree", "add", "-q", "-b", "prep-wt1", wt, "origin/main")
	wtDoc := filepath.Join(wt, issueDir("c0001"), "c0001.md")
	if err := os.MkdirAll(filepath.Dir(wtDoc), 0o755); err != nil {
		t.Fatal(err)
	}
	docText := "---\nid: c0001\ntype: chore\ntitle: WT Chore\nslug: wt1\nraft: \ndepends_on: []\nrisk: easy\napproval: pre-code\ndesign: ready\nstatus: prepared\n---\n\n# c0001\n\n## Problem\nP.\n\n## Solution\nInitial.\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
	if err := os.WriteFile(wtDoc, []byte(docText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, issueDir("c0001"), "check.sh"), []byte("#!/usr/bin/env bash\ntrue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wt, issueDir("c0001"), "acceptance"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, issueDir("c0001"), "acceptance", "ok.spec.luau"), []byte("return {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestExplainer(t, wt, filepath.Join(wt, issueDir("c0001")), "c0001")
	s.git(wt, "add", "-A")
	s.git(wt, "commit", "-qm", "prep c0001")
	s.git(wt, "push", "-qu", "origin", "prep-wt1")

	// Seed backlog placeholder on main so universe() finds c0001 (with its own design: draft).
	s.write(issueDir("c0001")+"/c0001.md", strings.Replace(docText, "design: ready", "design: draft", 1))
	s.push()

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	wtEnv := guardutil.Env{RepoRoot: wt, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	if code := RunWithOptions(context.Background(), wtEnv, []string{"--queue"}, Options{}); code != 0 {
		t.Fatalf("--queue failed (%d): %s", code, errBuf.String())
	}
	var runID string
	for _, line := range strings.Split(out.String(), "\n") {
		if rest, ok := strings.CutPrefix(line, "approval run "); ok {
			runID, _, _ = strings.Cut(rest, ":")
			break
		}
	}
	if runID == "" || !strings.Contains(out.String(), "digest (") {
		t.Fatalf("expected digest run for worktree ticket, got:\n%s", out.String())
	}
	out.Reset()
	errBuf.Reset()
	code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{
		StdinIsTTY: func() bool { return true },
		ReadTerminal: func() string {
			// Mutate worktree contract during confirmation (wtDir != top).
			if err := os.WriteFile(wtDoc, []byte(strings.Replace(docText, "Initial.", "Drifted in worktree.", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			s.git(wt, "add", "-A")
			s.git(wt, "commit", "-qm", "drift contract")
			return "y"
		},
	})
	if code == 0 {
		t.Fatalf("expected worktree hash-pin refusal during confirm, out=%q err=%q", out.String(), errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "contract changed during confirmation") && !strings.Contains(out.String(), "contract changed during confirmation") {
		t.Fatalf("expected hash-pin error message, out=%q err=%q", out.String(), errBuf.String())
	}
	found, err := ReadRun(s.root, runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Applied) != 0 {
		t.Fatalf("must not mark applied.tsv on worktree confirm-time drift, got %+v", found.Applied)
	}
}

func TestDigestApplyRaftConflictAndAutoLand(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	rules := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	s.write(".trackers/z-nile/approval-rules.toml", rules)
	s.push()

	const root = ".trackers/z-nile"
	raftID := "R0010"
	id := "c0010"
	raftDir := root + "/rafts/active/" + raftID
	issueRel := root + "/issues/active/" + id
	docText := "---\nid: " + id + "\ntype: chore\ntitle: Demo " + id + "\nslug: demo-" + id + "\nraft: " + raftID + "\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: easy\napproval: pre-code\ncreated: 2026-12-06\nidea: challenged\nstatus: active-a-b-c\n---\n\n# " + id + ": Demo " + id + "\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n### Short note\n- Problem: P.\n- Change: C.\n- Files: `z-nile/" + id + ".txt`\n- Test: `check.sh`\n- Risk: Low.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n"
	s.write(issueRel+"/"+id+".md", docText)
	s.write(issueRel+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	s.write(raftDir+"/"+raftID+".md", "---\nid: "+raftID+"\ntype: chore\ntitle: Demo "+raftID+"\nslug: demo-"+raftID+"\nissues: ["+id+"]\ndesign: ready\nrisk: easy\nstatus: active-a-b-c\n---\n\n# "+raftID+": Demo "+raftID+"\n")
	s.write(raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	s.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	s.git(s.root, "add", "-A")
	s.git(s.root, "commit", "-q", "-m", "tracker: ready "+raftID+" "+id)
	s.git(s.root, "push", "-q", "origin", "main")

	wt := filepath.Join(s.root, ".worktree", raftID)
	layer := raftID + "/1/" + id
	s.git(s.root, "worktree", "add", "-q", "-b", layer, wt, "origin/main")
	if err := os.WriteFile(filepath.Join(wt, "z-nile", id+".txt"), []byte("change "+id+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestExplainer(t, wt, filepath.Join(wt, issueRel), id)
	s.git(wt, "add", "-A")
	s.git(wt, "commit", "-qm", id+": Demo "+id)
	lastSHA := s.git(wt, "rev-parse", "HEAD")
	s.git(wt, "push", "-qu", "origin", layer)

	traceText := "# Trace: " + raftID + "\n\nCommit: " + lastSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n" +
		"| " + id + ":P1: P. | " + issueRel + "/" + id + ".md:19 | " + issueRel + "/check.sh:2 | z-nile/" + id + ".txt:1 |\n" +
		"| " + id + ":S1: S. | " + issueRel + "/" + id + ".md:22 | " + issueRel + "/check.sh:2 | z-nile/" + id + ".txt:1 |\n" +
		"| " + id + ":AC1: ok | " + issueRel + "/" + id + ".md:37 | " + issueRel + "/check.sh:2 | z-nile/" + id + ".txt:1 |\n\n" +
		"## Source files\n\n| file | claims |\n|---|---|\n| z-nile/" + id + ".txt | " + id + ":P1, " + id + ":S1, " + id + ":AC1 |\n"
	if err := os.WriteFile(filepath.Join(wt, raftDir, "trace.md"), []byte(traceText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, raftDir, "final-review-001.md"), []byte("# Review 001: "+raftID+" (final mode)\n\nNo findings.\n\nVerdict: approve\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.git(wt, "add", "-A")
	s.git(wt, "commit", "-qm", raftID+": trace and review")
	s.git(wt, "push", "-q", "origin", layer)

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &out, Stderr: &errBuf}
	if code := RunWithOptions(context.Background(), env, []string{"--queue"}, Options{}); code != 0 {
		t.Fatalf("--queue failed (%d): out=%s err=%s", code, out.String(), errBuf.String())
	}
	var runID string
	for _, line := range strings.Split(out.String(), "\n") {
		if rest, ok := strings.CutPrefix(line, "approval run "); ok {
			runID, _, _ = strings.Cut(rest, ":")
			break
		}
	}
	if runID == "" || !strings.Contains(out.String(), "digest (") {
		t.Fatalf("expected digest run for clean active raft ticket, got:\n%s", out.String())
	}

	// 1. Conflicting raft ruling (R0010 approve) in rulings.tsv must block --digest.
	raftR := Ruling{Ticket: "R0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
	if err := os.WriteFile(filepath.Join(RunDir(s.root, runID), RulingsFile), []byte(RenderRulings([]Ruling{raftR})), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{StdinIsTTY: func() bool { return true }, ReadTerminal: func() string { return "y" }}); code == 0 || !strings.Contains(errBuf.String(), "conflicting raft ruling") {
		t.Fatalf("expected --digest raft conflict refusal, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// 2. Clear conflict -> --digest approves c0010 and triggers Options.RunDone("R0010").
	if err := os.WriteFile(filepath.Join(RunDir(s.root, runID), RulingsFile), []byte(RenderRulings(nil)), 0o644); err != nil {
		t.Fatal(err)
	}
	var doneCalls []string
	out.Reset()
	errBuf.Reset()
	code := RunWithOptions(context.Background(), env, []string{"--digest", runID}, Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { return nil },
		RunDone: func(_ context.Context, _ guardutil.Env, args []string) int {
			doneCalls = append(doneCalls, strings.Join(args, " "))
			return 0
		},
	})
	if code != 0 {
		t.Fatalf("--digest active raft failed (%d): out=%s err=%s", code, out.String(), errBuf.String())
	}
	if !slices.Equal(doneCalls, []string{"R0010"}) {
		t.Fatalf("expected RunDone([R0010]), got %v (out=%q err=%q)", doneCalls, out.String(), errBuf.String())
	}
}

func TestRefreshAllReusesContextSnapshotAndMemoizesMode(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"PATH=/usr/bin:/bin", "HOME=" + dir},
		Stdout:   &bytes.Buffer{},
		Stderr:   &bytes.Buffer{},
	}
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nrisk: normal\ndesign: draft\n---\n")
	gittest.Run(t, dir, env.Environ, "init", "-q", "-b", "main")
	gittest.Run(t, dir, env.Environ, "add", "-A")
	gittest.Run(t, dir, env.Environ, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")

	tr, err := store.OpenTracker(dir)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := tr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	ctx := store.WithSnapshot(context.Background(), snap)
	g, err := newGatherer(ctx, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g.reader.snap != snap {
		t.Fatal("newGatherer did not reuse Snapshot from ctx")
	}
	// Verify collapsedRaftMode memoizes per unit key.
	m1 := g.reader.collapsedRaftMode(g.tracker, "", "c0010", "---\nrisk: normal\ntype: chore\n---\n")
	if m1 == "" {
		t.Fatal("collapsedRaftMode returned empty mode")
	}
	m2 := g.reader.collapsedRaftMode(g.tracker, "", "c0010", "---\nrisk: risky\ntype: feature\n---\n")
	if m2 != m1 {
		t.Fatalf("collapsedRaftMode was not memoized: first=%q second=%q", m1, m2)
	}
}

func TestReaderSubtreeCacheRevShortAndAcceptanceCache(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"PATH=/usr/bin:/bin", "HOME=" + dir},
		Stdout:   &bytes.Buffer{},
		Stderr:   &bytes.Buffer{},
	}
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nrisk: normal\ndesign: ready\nraft: R0010\n---\n")
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0010]\ndesign: ready\n---\n")
	gittest.Run(t, dir, env.Environ, "init", "-q", "-b", "main")
	gittest.Run(t, dir, env.Environ, "add", "-A")
	gittest.Run(t, dir, env.Environ, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	gittest.Run(t, dir, env.Environ, "update-ref", "refs/remotes/origin/main", "HEAD")

	// Second commit that changes an unrelated file so origin/main and HEAD differ while issues/active subtree OID matches.
	write("README.md", "unrelated change\n")
	gittest.Run(t, dir, env.Environ, "add", "README.md")
	gittest.Run(t, dir, env.Environ, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "unrelated")

	r, err := newReader(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}

	// listSubtree returns repo-relative paths and caches by resolved tree OID.
	p1 := r.listSubtree("HEAD", ".trackers/z-nile/issues/active")
	if !slices.Contains(p1, ".trackers/z-nile/issues/active/c0010/c0010.md") {
		t.Fatalf("listSubtree missing c0010.md: %v", p1)
	}
	if len(r.subtrees) != 1 {
		t.Fatalf("expected 1 cached subtree OID, got %d", len(r.subtrees))
	}
	p2 := r.listSubtree("origin/main", ".trackers/z-nile/issues/active")
	if !slices.Equal(p1, p2) || len(r.subtrees) != 1 {
		t.Fatalf("expected subtree OID cache hit across revs: p1=%v p2=%v cache=%d", p1, p2, len(r.subtrees))
	}
	if miss := r.listSubtree("HEAD", ".trackers/z-nile/does-not-exist"); len(miss) != 0 {
		t.Fatalf("expected empty list for missing subtree, got %v", miss)
	}

	// r.text reads directly without populating full-tree r.revs cache.
	txt, ok, err := r.text("origin/main", ".trackers/z-nile/issues/active/c0010/c0010.md")
	if err != nil || !ok || !strings.Contains(txt, "id: c0010") {
		t.Fatalf("r.text failed: ok=%v err=%v txt=%q", ok, err, txt)
	}
	if len(r.revs) != 0 {
		t.Fatalf("r.text unexpectedly populated full-tree r.revs: %v", len(r.revs))
	}

	// revShort memoizes short rev lookups.
	s1 := r.revShort(dir, "origin/main")
	s2 := r.revShort(dir, "origin/main")
	if s1 == "" || s1 == "?" || s1 != s2 {
		t.Fatalf("revShort mismatch: s1=%q s2=%q", s1, s2)
	}
	if len(r.shortRevs) != 1 {
		t.Fatalf("expected 1 cached short rev, got %d", len(r.shortRevs))
	}

	// collectAcceptanceSummary memoizes by {repoRoot, tipRef, issueID}.
	tracker, err := store.OpenTracker(dir)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tracker.Find("c0010")
	if err != nil || item == nil {
		t.Fatalf("Find(c0010): item=%v err=%v", item, err)
	}
	sum1, rev1, err1 := r.collectAcceptanceSummary(dir, tracker, *item, "HEAD")
	if err1 != nil {
		t.Fatalf("collectAcceptanceSummary first call: %v", err1)
	}
	if len(r.accSummaries) != 1 {
		t.Fatalf("expected 1 cached acceptance summary, got %d", len(r.accSummaries))
	}
	sum2, rev2, err2 := r.collectAcceptanceSummary(dir, tracker, *item, "HEAD")
	if err2 != nil || rev2 != rev1 || !slices.Equal(sum2.Problems, sum1.Problems) || len(sum2.Reports) != len(sum1.Reports) {
		t.Fatalf("collectAcceptanceSummary cache hit mismatch: first=(%v,%d,%q,%v) second=(%v,%d,%q,%v)", sum1.Problems, len(sum1.Reports), rev1, err1, sum2.Problems, len(sum2.Reports), rev2, err2)
	}
	if len(r.accSummaries) != 1 {
		t.Fatalf("expected cache size to remain 1, got %d", len(r.accSummaries))
	}

	// loadUnitWithReady reuses preloaded readyRecs map.
	g := &gatherer{reader: r, tracker: tracker, units: make(map[string]*unitLayers)}
	tk := ticket{item: *item, unit: "R0010"}
	preloaded := map[string]guardutil.ReadyRecord{"R0010": {Lands: true}}
	if err := g.loadUnitWithReady(tk, preloaded); err != nil {
		t.Fatalf("loadUnitWithReady: %v", err)
	}
	if u := g.units["R0010"]; u == nil || !u.lands {
		t.Fatalf("expected loadUnitWithReady to reuse preloaded readyRecs.Lands=true, got %+v", u)
	}
}

func TestListSubtreeAndFolderAtSameOIDDifferentPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := guardutil.Env{
		RepoRoot: dir,
		Environ:  []string{"PATH=/usr/bin:/bin", "HOME=" + dir},
		Stdout:   &bytes.Buffer{},
		Stderr:   &bytes.Buffer{},
	}
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	doc := "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nrisk: normal\ndesign: ready\n---\n"
	write(".trackers/z-nile/issues/c0010/c0010.md", doc)
	write(".trackers/z-nile/issues/c0010/a.md", "short\n")
	gittest.Run(t, dir, env.Environ, "init", "-q", "-b", "main")
	gittest.Run(t, dir, env.Environ, "add", "-A")
	gittest.Run(t, dir, env.Environ, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "backlog")
	gittest.Run(t, dir, env.Environ, "update-ref", "refs/remotes/origin/main", "HEAD")

	// Move identical directory contents to a longer path so both subtrees share the exact same git tree OID.
	if err := os.MkdirAll(filepath.Join(dir, ".trackers/z-nile/issues/active"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, ".trackers/z-nile/issues/c0010"), filepath.Join(dir, ".trackers/z-nile/issues/active/c0010")); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env.Environ, "add", "-A")
	gittest.Run(t, dir, env.Environ, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "active")

	r, err := newReader(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}

	shortPaths := r.listSubtree("origin/main", ".trackers/z-nile/issues/c0010")
	longPaths := r.listSubtree("HEAD", ".trackers/z-nile/issues/active/c0010")
	if !slices.Equal(shortPaths, []string{".trackers/z-nile/issues/c0010/a.md", ".trackers/z-nile/issues/c0010/c0010.md"}) {
		t.Fatalf("short listSubtree mismatch: %v", shortPaths)
	}
	if !slices.Equal(longPaths, []string{".trackers/z-nile/issues/active/c0010/a.md", ".trackers/z-nile/issues/active/c0010/c0010.md"}) {
		t.Fatalf("long listSubtree mismatch: %v", longPaths)
	}
	if len(r.subtrees) != 2 {
		t.Fatalf("expected 2 cached {oid, subPath} entries, got %d", len(r.subtrees))
	}

	fOrigin := r.folderAt("origin/main", "c0010")
	if fOrigin == nil || fOrigin.dir != ".trackers/z-nile/issues/c0010" || !slices.Contains(fOrigin.files, ".trackers/z-nile/issues/c0010/c0010.md") {
		t.Fatalf("folderAt(origin/main, c0010) mismatch: %+v", fOrigin)
	}
	fHead := r.folderAt("HEAD", "c0010")
	if fHead == nil || fHead.dir != ".trackers/z-nile/issues/active/c0010" || !slices.Contains(fHead.files, ".trackers/z-nile/issues/active/c0010/c0010.md") {
		t.Fatalf("folderAt(HEAD, c0010) mismatch: %+v", fHead)
	}
}

func TestRenderBriefApprovalLessonsOmitAndRender(t *testing.T) {
	t.Parallel()
	base := BriefEntry{
		ID:       "f0767",
		Title:    "Approval lessons consumer",
		Unit:     "f0767",
		State:    "waits",
		Why:      "not approved",
		Stage:    "designed",
		Doc:      ".trackers/z-nile/issues/f0767/f0767.md",
		Place:    "origin/main",
		Rev:      "abc1234",
		Hash:     strings.Repeat("a", 64),
		Problem:  "Problem.",
		Solution: "Solution.",
	}
	emptyBrief := RenderBrief("20261220T000000Z-1234", "f0767", []BriefEntry{base}, nil, 0)
	if strings.Contains(emptyBrief, "approval & rejection lessons") {
		t.Fatalf("expected empty ApprovalLessons to be omitted, got:\n%s", emptyBrief)
	}

	withLessons := base
	withLessons.ApprovalLessons = []string{"[rejection] feature/pipeline (design): 1 rejection(s) — f0122: keep usage text compatible"}
	filledBrief := RenderBrief("20261220T000000Z-1234", "f0767", []BriefEntry{withLessons}, nil, 0)
	if !strings.Contains(filledBrief, "- approval & rejection lessons:\n  - [rejection] feature/pipeline (design): 1 rejection(s) — f0122: keep usage text compatible\n") {
		t.Fatalf("expected approval & rejection lessons section in brief, got:\n%s", filledBrief)
	}
}

func TestGatherApprovalLessonsWaitsOnlyAndUsesDocFrontmatter(t *testing.T) {
	t.Parallel()

	// (a) A non-draft working-only queue (design: ready + open design rework) reaches g.add
	// without calling LoadFromOrigin, emitting malformed-history warnings, or populating ApprovalLessons.
	sWorking := newSite(t)
	sWorking.issue("c0001", "rework-open", "A.")
	trW, err := store.OpenTracker(sWorking.root)
	if err != nil {
		t.Fatalf("OpenTracker: %v", err)
	}
	itemW, err := trW.Find("c0001")
	if err != nil {
		t.Fatalf("Find c0001: %v", err)
	}
	parts, _, err := query.CollectContract(sWorking.root, trW.Registry, *itemW)
	if err != nil {
		t.Fatalf("CollectContract c0001: %v", err)
	}
	c0001Hash := query.HashContract(parts)
	sWorking.write(issueDir("c0001")+"/rework.md",
		"# rework\n\n## W1 (idea, 2026-12-20T00:00:00Z)\n- guess: none\n- rejected: "+c0001Hash+"\n- owner: open rework\n")
	sWorking.write(".trackers/z-nile/issues/done/f0900/f0900.md", "---\nid: f0900\ntype: feature\ntitle: Bad rework\nslug: bad-rework\nrisk: normal\ntributary: pipeline\n---\n")
	sWorking.write(".trackers/z-nile/issues/done/f0900/rework.md", "# rework\n\n## W1 (bad-header\n")
	sWorking.push()

	var errW bytes.Buffer
	envW := guardutil.Env{RepoRoot: sWorking.root, Environ: sWorking.env, Stdout: &bytes.Buffer{}, Stderr: &errW}
	gw, err := newGatherer(context.Background(), envW, nil)
	if err != nil {
		t.Fatalf("newGatherer working failed: %v", err)
	}
	outW, err := gw.gather("", "")
	if err != nil {
		t.Fatalf("gather working failed: %v (stderr: %s)", err, errW.String())
	}
	if outW.waits != 0 || outW.working != 1 || len(outW.entries) != 1 {
		t.Fatalf("expected 0 waits, 1 working, 1 entry; got waits=%d working=%d entries=%d", outW.waits, outW.working, len(outW.entries))
	}
	if outW.entries[0].State != "working" || len(outW.entries[0].ApprovalLessons) != 0 {
		t.Fatalf("expected working entry with zero ApprovalLessons, got state=%q lessons=%v", outW.entries[0].State, outW.entries[0].ApprovalLessons)
	}
	if strings.Contains(errW.String(), "warning:") {
		t.Fatalf("working-only queue must not run LoadFromOrigin or warn on stderr, got:\n%s", errW.String())
	}

	// (b) A waiting prep-worktree ticket whose origin/main stub omits risk: matches via doc's risk: normal (+1) + path (+3) = 4.
	sPrep := newSite(t)
	sPrep.write(".trackers/z-nile/issues/done/f0101/f0101.md",
		"---\nid: f0101\ntype: feature\ntitle: Prior\nslug: prior\nrisk: normal\ntributary: other\n---\n## Design\n### Touched modules\n- `z-nile/go/internal/approvallessons/match.go`\n\n## Acceptance criteria\n")
	sPrep.write(".trackers/z-nile/issues/done/f0101/rework.md",
		"# rework\n\n## W1 (design, 2026-12-20T00:00:00Z)\n- guess: none\n- rejected: "+strings.Repeat("a", 64)+"\n- owner: keep doc frontmatter fresh\n")
	// origin/main stub has type: chore, empty risk, empty tributary, design: draft.
	sPrep.write(".trackers/z-nile/issues/c0002/c0002.md",
		"---\nid: c0002\ntype: chore\ntitle: Prep ticket\nslug: prep-ticket\ndesign: draft\n---\n## Problem\nP.\n## Solution\nS.\n")
	sPrep.push()

	// Create prep worktree where doc sets risk: normal, design: ready, approval: pre-code, and overlapping Touched modules.
	wt := filepath.Join(sPrep.root, ".worktree", "prep-prep-ticket")
	gittest.Run(t, sPrep.root, sPrep.env, "worktree", "add", "-q", "-b", "prep-prep-ticket", wt, "origin/main")
	prepDoc := "---\nid: c0002\ntype: chore\ntitle: Prep ticket\nslug: prep-ticket\nrisk: normal\ndesign: ready\napproval: pre-code\n---\n## Problem\nP.\n## Solution\nS.\n## Design\n### Touched modules\n- `z-nile/go/internal/approvallessons/match.go`\n## Acceptance criteria\n### Checked\n- AC1: ok\n"
	if err := os.WriteFile(filepath.Join(wt, ".trackers/z-nile/issues/c0002/c0002.md"), []byte(prepDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".trackers/z-nile/issues/c0002/check.sh"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestExplainer(t, wt, filepath.Join(wt, ".trackers/z-nile/issues/c0002"), "c0002")
	gittest.Run(t, wt, sPrep.env, "add", "-A")
	gittest.Run(t, wt, sPrep.env, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "prep c0002")

	var errP bytes.Buffer
	envP := guardutil.Env{RepoRoot: sPrep.root, Environ: sPrep.env, Stdout: &bytes.Buffer{}, Stderr: &errP}
	gp, err := newGatherer(context.Background(), envP, nil)
	if err != nil {
		t.Fatalf("newGatherer prep failed: %v", err)
	}
	gp.anyPlace = true
	outP, err := gp.gather("", "")
	if err != nil {
		t.Fatalf("gather prep failed: %v (stderr: %s)", err, errP.String())
	}
	briefP := RenderBrief("20261220T000000Z-1234", "", outP.entries, nil, 0)
	if !strings.Contains(briefP, "- approval & rejection lessons:") || !strings.Contains(briefP, "keep doc frontmatter fresh") {
		t.Fatalf("expected prep-worktree doc frontmatter (risk: normal) to surface f0101 lesson in brief.md, got:\n%s", briefP)
	}

	// (c) Raft tributary fallback: when an issue doc omits tributary:, target inherits raftTributary (type +2, tributary +2 = 4).
	sRaft := newSite(t)
	sRaft.write(".trackers/z-nile/issues/done/f0201/f0201.md",
		"---\nid: f0201\ntype: feature\ntitle: Prior raft\nslug: prior-raft\nrisk: easy\ntributary: pipeline\n---\n")
	sRaft.write(".trackers/z-nile/issues/done/f0201/rework.md",
		"# rework\n\n## W1 (design, 2026-12-20T00:00:00Z)\n- guess: none\n- rejected: "+strings.Repeat("b", 64)+"\n- owner: inherit raft tributary\n")
	sRaft.write(".trackers/z-nile/rafts/R0010/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Raft\nslug: raft\nissues: [f0202]\ntributary: pipeline\ndesign: ready\n---\n# R0010\n## Order & dependencies\nf0202\n")
	sRaft.write(".trackers/z-nile/issues/f0202/f0202.md",
		"---\nid: f0202\ntype: feature\ntitle: Member\nslug: member\nraft: R0010\nrisk: normal\ndesign: ready\napproval: pre-code\n---\n## Problem\nP.\n## Solution\nS.\n## Acceptance criteria\n### Checked\n- AC1: ok\n")
	sRaft.write(".trackers/z-nile/issues/f0202/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	writeTestExplainer(t, sRaft.root, filepath.Join(sRaft.root, ".trackers/z-nile/issues/f0202"), "f0202")
	sRaft.push()

	var errR bytes.Buffer
	envR := guardutil.Env{RepoRoot: sRaft.root, Environ: sRaft.env, Stdout: &bytes.Buffer{}, Stderr: &errR}
	gr, err := newGatherer(context.Background(), envR, nil)
	if err != nil {
		t.Fatalf("newGatherer raft failed: %v", err)
	}
	gr.anyPlace = true
	outR, err := gr.gather("", "")
	if err != nil {
		t.Fatalf("gather raft failed: %v (stderr: %s)", err, errR.String())
	}
	raftBrief := RenderBrief("20261220T000000Z-1234", "", outR.entries, nil, 0)
	if !strings.Contains(raftBrief, "- approval & rejection lessons:") || !strings.Contains(raftBrief, "inherit raft tributary") {
		t.Fatalf("expected raft tributary fallback to surface f0201 lesson in brief.md, got:\n%s", raftBrief)
	}
}
