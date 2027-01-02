package land

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/ideawork"
	"znile/internal/projects"
)

const root = ".trackers/z-nile"

func TestFrontKeys(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text string
		want []string
		ok   bool
	}{
		{"---\nid: c0001\ntitle: a\n---\nbody: x\n", []string{"id", "title"}, true},
		{"---\nid: c0001\ndesigned-by: alice\n---\n", []string{"id", "designed-by"}, true},
		{"---\nid: c0001\nfoo-bar: a\nfoo-bar: b\n---\n", nil, false},
		{"---\nid: c0001\nid: c0002\n---\n", nil, false},
		{"---\nid: a\n--- not the end\nraft: b\n---\n", []string{"id", "raft"}, true},
		{"no frontmatter\nid: a\nid: b\n", nil, true},
	} {
		if got, ok := FrontKeys(c.text); ok != c.ok || !slices.Equal(got, c.want) {
			t.Errorf("FrontKeys(%q) = %v %v, want %v %v", c.text, got, ok, c.want, c.ok)
		}
	}
}

func TestAddedDependencyRefusal(t *testing.T) {
	t.Parallel()
	closed := "---\nid: c0002\nstatus: closed-a-b-c\n---\n"
	for _, c := range []struct {
		name   string
		listOK bool
		list   string
		showOK bool
		show   string
		want   string
	}{
		{"not listed", false, "", false, "", "cannot list DOC at the base to check c0002 is not closed (exit 128)"},
		{"not there", true, "\n", false, "", ""},
		{"not read", true, "x", false, "", "cannot read DOC at the base"},
		{"closed", true, "x", true, closed, "P adds c0002 to depends_on, and c0002 is closed"},
		{"closed, its stamp two words short of a status", true, "x", true, "---\nstatus: closed-wont\n---\n", "c0002 is closed"},
		{"won't do", true, "x", true, "---\nstatus: new\nwont_do: no\n---\n", "c0002 is closed"},
		{"open", true, "x", true, "---\nstatus: new\n---\n", ""},
	} {
		got := AddedDependencyRefusal("P", "c0002", "DOC", c.listOK, 128, c.list, c.showOK, c.show)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func doc(edits ...string) string {
	text := "---\nid: c0001\ntitle: old\ndepends_on: []\nraft: \nidea: new\ndesign: draft\nstatus: new-a\n---\n\nBody.\n"
	for n := 0; n+1 < len(edits); n += 2 {
		text = strings.Replace(text, edits[n], edits[n+1], 1)
	}
	return text
}

func TestCaptureScope(t *testing.T) {
	t.Parallel()
	const path = root + "/issues/c0001/c0001.md"
	edit := "M\t" + path + "\n"
	plain := func(string) (string, bool) { return "100644", true }
	for _, c := range []struct {
		name     string
		diff     string
		was, now string
		mode     func(string) (string, bool)
		rework   bool
		want     string
	}{
		{name: "its title", now: doc("old", "new")},
		{name: "what it depends on", now: doc("[]", "[c0003]")},
		{name: "a new tributary", now: doc("raft:", "tributary: x\nraft:")},
		{name: "its body", now: doc("Body", "Text")},
		{name: "its spend", diff: "A\t" + root + "/issues/c0001/spend.d/host.tsv\n" + edit, now: doc("old", "new")},
		{name: "its old spend", diff: edit + "M\t" + root + "/issues/c0001/spend.md\n", now: doc("old", "new")},
		{name: "its idea reviews, in rework", rework: true, diff: edit + "D\t" + root + "/issues/c0001/idea-review-001.md\nA\t" + root + "/issues/c0001/idea-refute-001.md\n", now: doc("old", "new")},
		{name: "its idea challenged, in rework", rework: true, now: doc("idea: new", "idea: challenged")},

		{name: "an idea review removed, in rework", rework: true, diff: edit + "D\t" + root + "/issues/c0001/idea-review-001.md\n", now: doc("old", "new"),
			mode: func(p string) (string, bool) { return "100644", !strings.Contains(p, "idea-") }},
		{name: "a dependency that is no ticket", now: doc("[]", "[R0005]")},

		{name: "nothing", diff: "\n", want: "nothing to publish"},
		{name: "a line git never writes", diff: "rubbish\n", want: `cannot read the diff line "rubbish"`},
		{name: "source", diff: "M\tz-nile/x.luau\n", want: "M z-nile/x.luau (a capture changes only backlog issue documents"},
		{name: "a new document", diff: "A\t" + path + "\n", want: "a capture changes only backlog issue documents"},
		{name: "an active one", diff: "M\t" + root + "/issues/active/c0001/c0001.md\n", want: "a capture changes only backlog issue documents"},
		{name: "another file of it", diff: "M\t" + root + "/issues/c0001/check.md\n", want: "a capture changes only backlog issue documents"},
		{name: "spend of another ticket", diff: edit + "A\t" + root + "/issues/c0009/spend.d/host.tsv\n", now: doc("old", "new"), want: "c0009/spend.d/host.tsv (a capture's spend record belongs to"},
		{name: "spend removed", diff: "D\t" + root + "/issues/c0001/spend.md\n", want: "a capture changes only backlog issue documents"},
		{name: "spend below spend.d", diff: "A\t" + root + "/issues/c0001/spend.d/x/y.tsv\n", want: "a capture changes only backlog issue documents"},
		{name: "idea reviews with no rework", diff: edit + "A\t" + root + "/issues/c0001/idea-review-001.md\n", now: doc("old", "new"), want: "idea-review-001.md (a capture changes only"},
		{name: "idea reviews alone", rework: true, diff: "A\t" + root + "/issues/c0001/idea-review-001.md\n", want: "must merge alongside c0001.md"},
		{name: "spend beside no ticket", diff: "A\t" + root + "/issues/R0001/spend.md\n", want: "a capture changes only backlog issue documents"},
		{name: "idea reviews beside no ticket", rework: true, diff: "A\t" + root + "/issues/R0001/idea-review-001.md\n", want: "a capture changes only backlog issue documents"},
		{name: "a document of no ticket", diff: "M\t" + root + "/issues/R0001/R0001.md\n", want: "a capture changes only backlog issue documents"},
		{name: "a file git cannot show", now: doc("old", "new"), mode: func(string) (string, bool) { return "100644", false }, want: "must stay a plain file"},
		{name: "not read on main", was: "-", now: doc(), want: "cannot read " + path + " on both sides"},
		{name: "another key challenged, in rework", rework: true, now: doc("raft: ", "raft: challenged"), want: "changes raft:"},
		{name: "a link", now: doc("old", "new"), mode: func(string) (string, bool) { return "120000", true }, want: "must stay a plain file (mode 100644)"},
		{name: "spend as a program", diff: "A\t" + root + "/issues/c0001/spend.md\n", mode: func(string) (string, bool) { return "100755", true }, want: "must stay a plain file"},
		{name: "an idea review as a link", rework: true, diff: "A\t" + root + "/issues/c0001/idea-review-001.md\n", mode: func(string) (string, bool) { return "", false }, want: "must stay a plain file"},
		{name: "not read", now: "-", want: "cannot read " + path + " on both sides"},
		{name: "a key twice", now: doc("title: old", "title: old\ntitle: new"), want: "repeats a frontmatter key"},
		{name: "a key twice on main", was: doc("title: old", "title: old\ntitle: new"), now: doc(), want: "repeats a frontmatter key"},
		{name: "a hyphenated key added", now: doc("raft:", "designed-by: alice\nraft:"), want: "changes designed-by:"},
		{name: "a hyphenated key edited", was: doc("raft:", "designed-by: alice\nraft:"), now: doc("raft:", "designed-by: bob\nraft:"), want: "changes designed-by:"},
		{name: "a hyphenated key duplicated", now: doc("raft:", "foo-bar: a\nfoo-bar: b\nraft:"), want: "repeats a frontmatter key"},
		{name: "a malformed frontmatter line", now: doc("raft:", "not a key line\nraft:"), want: "has a malformed frontmatter line"},
		{name: "a malformed frontmatter line on main", was: doc("raft:", "not a key line\nraft:"), now: doc(), want: "has a malformed frontmatter line"},
		{name: "its id", now: doc("id: c0001", "id: c0002"), want: "must keep id: c0001"},
		{name: "its raft", now: doc("raft: ", "raft: R0001"), want: "changes raft:"},
		{name: "a key taken out", now: doc("raft: \n", ""), want: "changes raft:"},
		{name: "an empty key added", now: doc("raft:", "risk: \nraft:"), want: "changes risk:"},
		{name: "its idea with no rework", now: doc("idea: new", "idea: challenged"), want: "changes idea:"},
		{name: "its idea otherwise, in rework", rework: true, now: doc("idea: new", "idea: ready"), want: "changes idea:"},
		{name: "its design", now: doc("design: draft", "design: ready"), want: "changes design:"},
		{name: "a ready design", was: doc("design: draft", "design: ready"), now: doc("design: draft", "design: ready", "old", "new"), want: "is not design: draft on both sides"},
		{name: "its status", now: doc("status: new-a", "status: new-b"), want: "changes status:"},
		{name: "a closed one", was: doc("new-a", "closed-a-b-c"), now: doc("new-a", "closed-a-b-c", "old", "new"), want: "is closed (won't do)"},
		{name: "a dependency that is closed", now: doc("[]", "[c0004]"), want: "c0004 is closed (won't do): drop it"},
		{name: "a dependency git cannot list", now: doc("[]", "[c0005]"), want: "cannot list .trackers/demo/issues/c0005/c0005.md at the base to check c0005 is not closed (exit 128)"},
		{name: "a closed dependency it had", was: doc("[]", "[c0004]"), now: doc("[]", "[c0004]", "old", "new")},
	} {
		if c.diff == "" {
			c.diff = edit
		}
		if c.was == "" {
			c.was = doc()
		}
		if c.mode == nil {
			c.mode = plain
		}
		got := CaptureScope(c.diff, "BASE", ScopeReader{
			RegistryAt: func(string) (projects.Registry, error) {
				return projects.Registry{Projects: []projects.Project{{Name: "demo", Root: ".trackers/demo"}, {Name: "z-nile", Root: root}}}, nil
			},
			ModeAtHead: c.mode,
			Show: func(rev, p string) (string, bool) {
				switch {
				case strings.Contains(p, "c0004"):
					return "---\nid: c0004\nstatus: closed-a-b-c\n---\n", true
				case rev == "HEAD":
					return c.now, c.now != "-"
				}
				return c.was, rev == "BASE" && c.was != "-"
			},
			ListAtBase: func(_, p string) (string, int, bool) {
				if strings.Contains(p, "0005") {
					return "", 128, false
				}
				if strings.Contains(p, root) && strings.Contains(p, "c0004") {
					return "100644 blob", 0, true
				}
				return "", 0, true
			},
			HasOpenIdeaRework: func(id, in, base string) bool {
				return c.rework && (id == "c0001" || id == "R0001") && in == root && base == "BASE"
			},
		})
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	unread := ScopeReader{RegistryAt: func(string) (projects.Registry, error) { return projects.Registry{}, errors.New("gone") }}
	if got := CaptureScope(edit, "BASE", unread); got != "cannot read the project roots at BASE: gone" {
		t.Errorf("an unreadable registry: %q", got)
	}
}

func TestCaptureScopeCompletingChallengedIdea(t *testing.T) {
	t.Parallel()
	const item = root + "/issues/c0001"
	was := doc("idea: new", "idea: unchallenged")
	now := doc("idea: new", "idea: challenged", "raft:", "risk: normal\nraft:")
	diff := strings.Join([]string{
		"M\t" + item + "/c0001.md",
		"A\t" + item + "/idea-review-001.md",
		"A\t" + item + "/idea-refute-001.md",
		"A\t" + item + "/guesses.md",
		"A\t" + item + "/spend.d/host.tsv",
		"",
	}, "\n")
	guesses := "# guesses\n- G1 (design, 2026-12-21): risk of c0001 Chose: normal Why: small chore\n"
	got := CaptureScope(diff, "BASE", ScopeReader{
		RegistryAt: func(string) (projects.Registry, error) {
			return projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: root}}}, nil
		},
		ModeAtHead: func(string) (string, bool) { return "100644", true },
		Show: func(rev, p string) (string, bool) {
			if p == item+"/guesses.md" && rev == "HEAD" {
				return guesses, true
			}
			if p == item+"/c0001.md" {
				if rev == "HEAD" {
					return now, true
				}
				return was, rev == "BASE"
			}
			return "", false
		},
		ListAtBase:        func(string, string) (string, int, bool) { return "", 0, true },
		HasOpenIdeaRework: func(string, string, string) bool { return false },
		IdeaRounds:        func(string) int { return 2 },
	})
	if got != "" {
		t.Fatalf("completing capture with challenged idea rejected: %q", got)
	}
}

func TestIdeaReworkSubjectRefusal(t *testing.T) {
	t.Parallel()
	diff := "A\t" + root + "/issues/c0001/idea-review-001.md\nM\t" + root + "/issues/c0001/c0001.md\nM\t" + root + "/issues/c0002/c0002.md\nM\tz-nile/x.luau\nM\t" + root + "/issues/R0009/x.md\n"
	open := func(id, in, _ string) bool { return in == root && id != "c0003" }
	for subject, want := range map[string]string{
		"tracker: new c0001, c0002 both": "", "tracker: new c0001 one": "c0002: has an open idea rework", "tracker: reword c0001": `(got "tracker: reword c0001")`,
	} {
		got := IdeaReworkSubjectRefusal(diff, "BASE", subject, []string{root}, open)
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%q: %q, want %q", subject, got, want)
		}
	}
	if got := IdeaReworkSubjectRefusal(diff, "BASE", "x", []string{root}, func(string, string, string) bool { return false }); got != "" {
		t.Errorf("with no rework: %q", got)
	}
}

func TestKickForwards(t *testing.T) {
	t.Parallel()
	if StepKickRefusal([]string{"ZN_DISPATCH=1"}) == "" || StepKickRefusal([]string{"ZN_PUBLISH_BROKER=/b"}) == "" || StepKickRefusal([]string{"HOME=/"}) != "" {
		t.Error("only a dispatched step may not kick the net")
	}
	if CPULimitOK(CPUSpecDefault-1, true, CPUSpecDefault) || !CPULimitOK(0, false, CPUSpecDefault) {
		t.Error("the net needs its CPU seconds, or no limit")
	}
	if NoPassLine(1, 2+NoPassLimitSeconds, NoPassLimitSeconds) == "" || NoPassLine(1, 1+NoPassLimitSeconds, NoPassLimitSeconds) != "" {
		t.Error("a pass is stale only past the limit")
	}
}

// site is a capture worktree of a checkout with an origin, with one commit that retitles c0001.
type site struct {
	t                *testing.T
	main, tree, race string
	env              []string
	plans, restores  int
	buffers, marks   int
	kicks            int
	planErr, kickErr error
}

func (s *site) git(dir string, args ...string) string {
	s.t.Helper()
	return gittest.Run(s.t, dir, s.env, args...)
}

func (s *site) write(path, text string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func newSite(t *testing.T) *site {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, main: base + "/main", tree: base + "/capture-x", race: base + "/race"}
	s.env = gittest.Env(t, "ZN_LIVE=off", "ZN_DISPATCH=", "ZN_PUBLISH_BROKER=", "PICKMAN_PUBLISH=", "PICKMAN_WATCH_NET=off", "PICKMAN_LAND_GATE=true")
	s.git(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	s.git(base, "init", "-q", "-b", "main", "main")
	s.git(s.main, "remote", "add", "origin", base+"/origin.git")
	s.write(s.main+"/z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \""+root+"\"\n")
	s.write(s.main+"/z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	s.write(s.main+"/.gitignore", ".cache/\n")
	s.write(s.doc(s.main), doc("title: old", "title: old\nslug: one"))
	s.git(s.main, "add", "-A")
	s.git(s.main, "commit", "-qm", "seed")
	s.git(s.main, "push", "-q", "-u", "origin", "main")
	s.git(base, "clone", "-q", "origin.git", "race")
	s.git(s.main, "worktree", "add", "-q", "-b", "capture-x", s.tree)
	s.retitle("new")
	return s
}

func (s *site) doc(dir string) string { return dir + "/" + root + "/issues/c0001/c0001.md" }

func (s *site) retitle(title string) {
	s.t.Helper()
	s.write(s.doc(s.tree), doc("title: old", "title: "+title+"\nslug: one"))
	s.git(s.tree, "commit", "-qam", "tracker: retitle c0001\n\nWhy it is.")
}

func (s *site) onMain(format string, args ...string) string {
	s.t.Helper()
	s.git(s.main, "fetch", "-q", "origin")
	return s.git(s.main, append([]string{"log", "--format=" + format, "origin/main"}, args...)...)
}

// PrepareCapture writes one file of spend, as the real planner does.
func (s *site) PrepareCapture(_ context.Context, env guardutil.Env, _ string, homes map[string]string, ids []string) (*PlannedSpend, error) {
	s.plans++
	if s.planErr != nil {
		return nil, s.planErr
	}
	if !slices.Equal(ids, []string{"c0001"}) {
		s.t.Errorf("planned %v", ids)
	}
	rel := homes["c0001"] + "/spend.d/host.tsv"
	s.write(filepath.Join(env.RepoRoot, rel), "row\n")
	return &PlannedSpend{
		Paths:       []string{rel},
		Restore:     func() error { s.restores++; return os.Remove(filepath.Join(env.RepoRoot, rel)) },
		WriteBuffer: func() error { s.buffers++; return nil },
	}, nil
}

func (s *site) MarkCapture(context.Context, guardutil.Env, []string) { s.marks++ }

func (s *site) run(env []string, broker func(sha string) (bool, string), args ...string) (code int, out string) {
	s.t.Helper()
	var said bytes.Buffer
	opts := Options{Spend: s, WatchKick: func(context.Context, guardutil.Env) error { s.kicks++; return s.kickErr }}
	if broker != nil {
		opts.BrokerPush = func(_ context.Context, _, _, sha string) (bool, string) { return broker(sha) }
	}
	code = RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.tree, Environ: append(slices.Clone(env), s.env...), Stdout: &said, Stderr: &said}, args, opts)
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

// mainMoves puts a commit on origin/main from another clone.
func (s *site) mainMoves() {
	s.t.Helper()
	s.git(s.race, "commit", "-q", "--allow-empty", "-m", "another")
	s.git(s.race, "push", "-q", "origin", "main")
}

func TestLand(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.kickErr = errors.New("no net")
	code, out := s.run(nil, nil)
	s.want(code, 0, out, "gate: true (gate overridden: PICKMAN_LAND_GATE)\n", "git -C "+s.main+" branch -D capture-x (gate overridden)\n", "watch-net: not started (no net)\n")
	if got := s.onMain("%B", "-1"); got != "tracker: retitle c0001\n\nWhy it is." {
		t.Errorf("the message on main is %q", got)
	}
	if got := s.onMain("%s"); strings.Count(got, "\n") != 1 {
		t.Errorf("main has %q: a land is one commit", got)
	}
	if got := s.git(s.main, "show", "origin/main:"+root+"/issues/c0001/spend.d/host.tsv"); got != "row" {
		t.Errorf("the spend that landed is %q", got)
	}
	if s.git(s.tree, "rev-parse", "HEAD") != s.git(s.main, "rev-parse", "origin/main") || s.git(s.tree, "status", "--porcelain") != "" {
		t.Error("the worktree does not stand on the landed commit")
	}
	if s.plans != 1 || s.restores != 0 || s.buffers != 1 || s.marks != 1 || s.kicks != 1 {
		t.Errorf("plans %d, restores %d, buffers %d, marks %d, kicks %d", s.plans, s.restores, s.buffers, s.marks, s.kicks)
	}
}

func TestLandMessageAndNoSpend(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.planErr = errors.New("torn")
	code, out := s.run(nil, nil, "-m", "tracker: say it plainly")
	s.want(code, 0, out, "spend: not recorded (torn)")
	if got := s.onMain("%B", "-1"); got != "tracker: say it plainly" {
		t.Errorf("the message on main is %q", got)
	}
}

func TestLandRefusals(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	before := s.git(s.main, "rev-parse", "origin/main")
	code, out := s.run([]string{"PICKMAN_PUBLISH=0"}, nil)
	s.want(code, 1, out, "publish needs publishing")
	code, out = s.run([]string{"PICKMAN_LAND_GATE=exit 75"}, nil) // c0545: no gate queue, so 75 is a failure like any other
	s.want(code, 1, out, "the gate failed: nothing was pushed")
	code, out = s.run([]string{"PICKMAN_LAND_GATE=exit 3"}, nil)
	s.want(code, 1, out, "the gate failed: nothing was pushed")

	s.write(s.tree+"/new.txt", "x")
	code, out = s.run(nil, nil)
	s.want(code, 1, out, "the tree is not clean")
	s.git(s.tree, "add", "-A")
	s.git(s.tree, "commit", "-qm", "more")
	code, out = s.run([]string{"PICKMAN_LAND_GATE=echo ran"}, nil)
	s.want(code, 1, out, "not a capture change: A new.txt")
	if strings.Contains(out, "ran") {
		t.Error("the gate ran on a branch that may not land")
	}

	s.git(s.tree, "branch", "-m", "x")
	code, out = s.run(nil, nil)
	s.want(code, 1, out, "publish is for capture worktrees")
	if s.plans != 0 || s.onMain("%H", "-1") != before {
		t.Error("a refused land did something")
	}
}

func TestLandGateDefault(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	var ran string
	code := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.tree, Environ: append([]string{"PICKMAN_LAND_GATE= "}, s.env...), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}, nil,
		Options{Spend: s, GateRunner: func(_ context.Context, _ guardutil.Env, gate string) (bool, int) { ran = gate; return false, 1 }})
	if code != 1 || ran != "z-nile/check.sh --static" {
		t.Errorf("exit %d after the gate %q", code, ran)
	}
}

// A race that is lost takes the spend back, merges the new main and plans it again (d0509).
func TestLandRace(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	tries := 0
	code, out := s.run(nil, func(sha string) (bool, string) {
		if tries++; tries < 3 {
			s.mainMoves()
			return false, "not a fast-forward"
		}
		s.git(s.tree, "push", "-q", "origin", sha+":refs/heads/main")
		return true, ""
	})
	s.want(code, 0, out, "merged ")
	if s.plans != 3 || s.restores != 2 || s.buffers != 1 || s.marks != 1 || strings.Count(out, "gate: ") != 1 {
		t.Errorf("plans %d, restores %d, buffers %d, marks %d:\n%s", s.plans, s.restores, s.buffers, s.marks, out)
	}
	if got := s.onMain("%s"); got != "tracker: retitle c0001\nanother\nanother\nseed" {
		t.Errorf("main has %q", got)
	}
}

func TestLandNotPushed(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	clean := func(restores int) {
		t.Helper()
		if s.restores != restores || s.buffers != 0 || s.marks != 0 || s.kicks != 0 || s.git(s.tree, "status", "--porcelain") != "" {
			t.Errorf("restores %d, buffers %d, marks %d, kicks %d", s.restores, s.buffers, s.marks, s.kicks)
		}
	}
	code, out := s.run(nil, func(string) (bool, string) { return false, "denied" })
	s.want(code, 1, out, "the push failed (origin/main did not move): denied")
	clean(1)
	code, out = s.run(nil, func(string) (bool, string) { s.mainMoves(); return false, "late" })
	s.want(code, 1, out, "lost the race to main 10 times: run publish again (last push: late)")
	clean(11)
}

func TestLandAlreadyLandedAndSilentPush(t *testing.T) {
	t.Parallel()
	t.Run("silent_push_already_on_origin", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		code, out := s.run(nil, func(sha string) (bool, string) {
			s.git(s.tree, "push", "-q", "origin", sha+":refs/heads/main")
			return false, "connection reset"
		})
		s.want(code, 0, out, "the push reported a failure; origin/main holds the commit", "remove this worktree")
		if s.plans != 1 || s.restores != 0 || s.buffers != 1 || s.marks != 1 || s.kicks != 1 {
			t.Errorf("plans %d, restores %d, buffers %d, marks %d, kicks %d", s.plans, s.restores, s.buffers, s.marks, s.kicks)
		}
	})
	t.Run("broker_no_answer_stops_immediately", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		tries := 0
		code, out := s.run(nil, func(string) (bool, string) {
			tries++
			s.mainMoves()
			return false, "no answer from the dispatcher's publish broker in 10m0s"
		})
		s.want(code, 1, out, "no answer from the dispatcher's publish broker", "run publish again")
		if tries != 1 || s.restores != 1 {
			t.Errorf("tries %d, restores %d", tries, s.restores)
		}
	})
	t.Run("already_landed_after_sync", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.write(s.doc(s.race), doc("title: old", "title: new\nslug: one"))
		s.git(s.race, "commit", "-qam", "tracker: landed elsewhere")
		s.git(s.race, "push", "-q", "origin", "main")
		s.git(s.tree, "fetch", "-q", "origin", "main")
		s.git(s.tree, "merge", "-q", "--no-edit", "origin/main")
		code, out := s.run([]string{"PICKMAN_LAND_GATE=echo GATE_RAN"}, nil)
		s.want(code, 0, out, "already landed on main: origin/main", "remove this worktree")
		if strings.Contains(out, "GATE_RAN") {
			t.Errorf("gate ran on already-landed branch:\n%s", out)
		}
	})
}

// The scope is checked again on the main that won the race: the ticket was closed there meanwhile.
func TestLandRaceChangesTheScope(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code, out := s.run(nil, func(string) (bool, string) {
		s.write(s.doc(s.race), doc("title: old", "title: old\nslug: one", "status: new-a", "status: closed-a-b-c"))
		s.git(s.race, "commit", "-qam", "close it")
		s.git(s.race, "push", "-q", "origin", "main")
		return false, "late"
	})
	s.want(code, 1, out, "is closed (won't do): its document is never published again")
	if s.restores != 1 {
		t.Errorf("restores %d", s.restores)
	}
}

// An issue that was approved may not be changed by a land, unless its rework is open.
func TestLandApprovedDrift(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	row := "# Approvals\n\nrubbish\n"
	s.write(s.race+"/"+root+"/issues/c0001/approval.md", row)
	s.git(s.race, "add", "-A")
	s.git(s.race, "commit", "-qm", "approve")
	s.git(s.race, "push", "-q", "origin", "main")
	code, out := s.run(nil, nil)
	s.want(code, 1, out, "c0001: "+root+"/issues/c0001/approval.md does not parse")
}

func TestRealSpendPlanner(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	var said bytes.Buffer
	env := guardutil.Env{RepoRoot: s.tree, Environ: s.env, Stdout: &said, Stderr: &said}
	p, err := spendPlanner{}.PrepareCapture(context.Background(), env, s.tree, map[string]string{"c0001": root + "/issues/c0001"}, []string{"c0001"})
	if err != nil || len(p.Paths) != 0 {
		t.Fatalf("expected zero spend.d paths on main: %+v %v", p, err)
	}
	if err := p.WriteBuffer(); err != nil {
		t.Fatalf("WriteBuffer: %v", err)
	}
	listed := s.git(s.tree, "ls-tree", "-r", "--name-only", "refs/zn/state/spend", "items/c0001")
	if listed == "" {
		t.Fatalf("expected items/c0001 on refs/zn/state/spend, got empty")
	}
	raw := s.git(s.tree, "show", "refs/zn/state/spend:"+strings.Split(listed, "\n")[0])
	if !strings.Contains(raw, "capture") || !strings.Contains(raw, "tokens,wall,cpu,ai") {
		t.Errorf("wrote %q", raw)
	}
	if err := p.Restore(); err != nil || s.git(s.tree, "status", "--porcelain") != "" {
		t.Errorf("the tree was not clean: %v", err)
	}
	// the dispatcher records its own steps
	env.Environ = append([]string{"ZN_DISPATCH=1"}, s.env...)
	beforeSHA := s.git(s.tree, "rev-parse", "refs/zn/state/spend")
	if p, err = (spendPlanner{}).PrepareCapture(context.Background(), env, s.tree, map[string]string{"c0001": root + "/issues/c0001"}, []string{"c0001"}); err != nil || len(p.Paths) != 0 {
		t.Errorf("in a dispatched step: %+v %v", p, err)
	}
	if err := p.WriteBuffer(); err != nil {
		t.Errorf("dispatched WriteBuffer: %v", err)
	}
	if afterSHA := s.git(s.tree, "rev-parse", "refs/zn/state/spend"); afterSHA != beforeSHA {
		t.Errorf("dispatched step unexpectedly wrote spend: before=%s after=%s", beforeSHA, afterSHA)
	}
}

func TestCaptureScopeDecisions(t *testing.T) {
	t.Parallel()
	const root = ".trackers/z-nile"
	const docPath = root + "/issues/f0010/f0010.md"
	const decPath = root + "/issues/f0010/decisions.md"
	baseDoc := "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0010: Demo\n"
	validD1 := "# decisions\n\n## D1 | idea | 2026-12-22 | Store walkthrough\n- Trigger: choice\n- Choice: Keep decisions.md\n- Alternatives: Extend guesses.md\n- Pros: No breaking change\n- Cons: Extra file\n- Ref: none\n"
	validD2 := validD1 + "\n## D2 | design | 2026-12-23 | Parser\n- Trigger: assumption\n- Choice: Line parser\n- Alternatives: Monolithic regex\n- Pros: Clear errors\n- Cons: More lines\n- Ref: none\n"
	rewrittenD1 := strings.Replace(validD1, "Keep decisions.md", "Changed", 1)

	makeReader := func(baseDec, headDec string) ScopeReader {
		return ScopeReader{
			RegistryAt: func(string) (projects.Registry, error) {
				return projects.Parse("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
			},
			ModeAtHead: func(string) (string, bool) { return "100644", true },
			Show: func(rev, path string) (string, bool) {
				if path == docPath {
					return baseDoc, true
				}
				if path == decPath {
					if rev == "HEAD" {
						return headDec, headDec != ""
					}
					return baseDec, baseDec != ""
				}
				return "", false
			},
			ListAtBase:        func(string, string) (string, int, bool) { return "", 0, true },
			HasOpenIdeaRework: func(string, string, string) bool { return false },
		}
	}

	diffAdd := "M\t" + docPath + "\nA\t" + decPath + "\n"
	if why := CaptureScope(diffAdd, "origin/main", makeReader("", validD1)); why != "" {
		t.Fatalf("expected valid add decisions.md to pass, got %q", why)
	}
	if why := CaptureScope(diffAdd, "origin/main", makeReader("", "# decisions\n\nbad\n")); !strings.Contains(why, "decisions.md") {
		t.Fatalf("expected malformed decisions.md refusal, got %q", why)
	}
	diffMod := "M\t" + docPath + "\nM\t" + decPath + "\n"
	if why := CaptureScope(diffMod, "origin/main", makeReader(validD1, validD2)); why != "" {
		t.Fatalf("expected append-only decisions.md edit to pass, got %q", why)
	}
	if why := CaptureScope(diffMod, "origin/main", makeReader(validD1, rewrittenD1)); !strings.Contains(why, "append-only") {
		t.Fatalf("expected rewrite refusal, got %q", why)
	}
}

func TestQueuedIdeaRechallengeScope(t *testing.T) {
	t.Parallel()
	const id = "f0042"
	docPath := root + "/issues/" + id + "/" + id + ".md"
	revPath := root + "/issues/" + id + "/idea-review-001.md"
	refPath := root + "/issues/" + id + "/idea-refute-001.md"
	baseQueued := "---\nid: " + id + "\ntype: feature\ntitle: Queued idea\nslug: queued-idea\ndesign: draft\nidea: queued\nstatus: new-a-b-c\n---\n\n# " + id + ": Queued idea\n\n## Problem\n- p\n"
	headChallenged := strings.Replace(baseQueued, "idea: queued", "idea: challenged", 1)
	freshRev := "# Idea review 001\nBasis: " + ideawork.BasisDigest(baseQueued) + "\n\n## Verdict\napprove\n"
	staleRev := "# Idea review 001\nBasis: 0000000000000000000000000000000000000000000000000000000000000000\n\n## Verdict\napprove\n"
	baseUnch := strings.Replace(baseQueued, "idea: queued", "idea: unchallenged", 1)

	makeReader := func(baseDoc, headDoc, rev string) ScopeReader {
		return ScopeReader{
			RegistryAt: func(string) (projects.Registry, error) {
				return projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: root}}}, nil
			},
			ModeAtHead: func(string) (string, bool) { return plainFile, true },
			Show: func(revName, p string) (string, bool) {
				switch {
				case p == docPath && revName == "origin/main":
					return baseDoc, true
				case p == docPath && revName == "HEAD":
					return headDoc, true
				case p == revPath && revName == "HEAD":
					return rev, rev != ""
				default:
					return "", false
				}
			},
			ListAtBase:        func(string, string) (string, int, bool) { return "", 0, true },
			HasOpenIdeaRework: func(string, string, string) bool { return false },
			IsQueuedIdea: func(gotID, _, _ string) bool {
				return gotID == id && strings.Contains(baseDoc, "idea: queued")
			},
			HasFreshHeadIdeaReview: func(gotID, _, _ string) bool {
				return gotID == id && ideawork.ReviewBasis(rev) == ideawork.BasisDigest(baseDoc)
			},
			IdeaRounds: func(string) int { return 1 },
		}
	}

	diffRechallenge := "M\t" + docPath + "\nM\t" + revPath + "\nD\t" + refPath + "\n"
	if why := CaptureScope(diffRechallenge, "origin/main", makeReader(baseQueued, headChallenged, freshRev)); why != "" {
		t.Fatalf("expected queued re-challenge M review + D stale refute to pass, got %q", why)
	}
	if why := CaptureScope(diffRechallenge, "origin/main", makeReader(baseQueued, headChallenged, staleRev)); !strings.Contains(why, "Basis:") {
		t.Fatalf("expected stale Basis: refusal, got %q", why)
	}
	if why := CaptureScope(diffRechallenge, "origin/main", makeReader(baseUnch, headChallenged, freshRev)); !strings.Contains(why, "not a capture change") {
		t.Fatalf("expected unchallenged M/D review refusal, got %q", why)
	}
	// Editing the queued doc without transitioning idea: queued -> idea: challenged must not permit D or M on review files.
	headStillQueued := strings.Replace(baseQueued, "- p", "- p2", 1)
	if why := CaptureScope("M\t"+docPath+"\nD\t"+revPath+"\n", "origin/main", makeReader(baseQueued, headStillQueued, "")); !strings.Contains(why, "queued -> idea: challenged") {
		t.Fatalf("expected refusal when deleting idea-review-001.md while keeping idea: queued, got %q", why)
	}
	if why := CaptureScope("M\t"+docPath+"\nM\t"+revPath+"\n", "origin/main", makeReader(baseQueued, headStillQueued, freshRev)); !strings.Contains(why, "queued -> idea: challenged") {
		t.Fatalf("expected refusal when modifying idea-review-001.md while keeping idea: queued, got %q", why)
	}
	if why := CaptureScope("M\t"+docPath+"\nD\t"+refPath+"\n", "origin/main", makeReader(baseQueued, headStillQueued, "")); !strings.Contains(why, "queued -> idea: challenged") {
		t.Fatalf("expected refusal when deleting idea-refute-001.md while keeping idea: queued, got %q", why)
	}
	isQ := func(gotID, _, _ string) bool { return gotID == id }
	if why := QueuedIdeaSubjectRefusal("M\t"+docPath+"\n", "origin/main", "tracker: capture "+id, []string{root}, isQ); !strings.Contains(why, "tracker: new "+id) {
		t.Fatalf("expected tracker: new subject refusal, got %q", why)
	}
	if why := QueuedIdeaSubjectRefusal("M\t"+docPath+"\n", "origin/main", "tracker: new "+id+" queued-idea", []string{root}, isQ); why != "" {
		t.Fatalf("expected tracker: new subject to pass, got %q", why)
	}
}

func TestRunAliasNormalizesEnvAndDelegates(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.git(s.tree, "branch", "-m", "not-a-capture")
	// nil Stderr exercises env.Normalized() before writing the alias notice.
	code := RunAlias(context.Background(), guardutil.Env{RepoRoot: s.tree, Environ: s.env, Stderr: nil}, nil)
	if code != 1 {
		t.Fatalf("RunAlias with nil Stderr exited %d, want 1", code)
	}
	var out, errOut bytes.Buffer
	code = RunAlias(context.Background(), guardutil.Env{RepoRoot: s.tree, Environ: s.env, Stdout: &out, Stderr: &errOut}, nil)
	if code != 1 {
		t.Fatalf("RunAlias exited %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "note: 'zn land' is now 'zn publish' (alias kept for compatibility)") {
		t.Errorf("RunAlias stderr missing alias notice: %q", errOut.String())
	}
	if !strings.Contains(errOut.String(), "publish is for capture worktrees") {
		t.Errorf("RunAlias stderr missing delegated publish refusal: %q", errOut.String())
	}
}
