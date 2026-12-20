package work

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// The embedded skill is the live file, byte for byte.
func TestDefaultWorkSkill(t *testing.T) {
	t.Parallel()
	// affected: z-nile/skills/z-work/SKILL.md
	skills := filepath.Join("..", "..", "..", "..", "skills")
	if !guardutil.IsDir(skills) {
		t.Skip("the module stands alone, without z-nile's skills")
	}
	live, err := os.ReadFile(filepath.Join(skills, "z-work", "SKILL.md"))
	if err != nil || string(live) != DefaultWorkSkill {
		t.Errorf("z-work.md is not z-nile/skills/z-work/SKILL.md (%v): copy it again", err)
	}
}

func TestSkillText(t *testing.T) {
	t.Parallel()
	repo, live := t.TempDir(), t.TempDir()
	env := guardutil.Env{RepoRoot: repo, Environ: []string{"ZN_LIVE_ROOT=" + live}}
	want := func(want string) {
		t.Helper()
		if got, err := skillText(env); err != nil || got != want {
			t.Errorf("got %.40q (%v), want %.40q", got, err, want)
		}
	}
	want(DefaultWorkSkill)
	write(t, filepath.Join(live, skillFile), "live", 0o644)
	want("live")
	write(t, filepath.Join(repo, skillFile), "own", 0o644)
	want("own")
	for text, body := range map[string]string{"---\na: b\n---\n# X\n": "# X\n", "# X\n": "# X\n", "---\nnever closed\n": "---\nnever closed\n"} {
		if got := skillBody(text); got != body {
			t.Errorf("the body of %q is %q, want %q", text, got, body)
		}
	}
}

func TestCarriers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	old := time.Now().Add(-time.Hour).Unix()
	write(t, carriersPath(root), "R0002\tother\t"+strconv.FormatInt(old, 10)+"\nnot a row\nR0001\tme\t"+strconv.FormatInt(old, 10)+"\n", 0o644)
	step := func(id, session string, carries bool) {
		t.Helper()
		if err := carry(root, id, session, carries); err != nil {
			t.Fatal(err)
		}
	}
	step("R0002", "me", false) // another session's row stays
	step("R0001", "me", false)
	step("c0003", "me", true)
	got, err := Carriers(root)
	if err != nil || len(got) != 2 || got["R0002"].Session != "other" || got["R0002"].Age < 3600 || got["c0003"].Session != "me" || got["c0003"].Age > 60 {
		t.Errorf("carriers %+v (%v)", got, err)
	}
	if got, err := Carriers(t.TempDir()); err != nil || len(got) != 0 {
		t.Errorf("no file: %+v (%v)", got, err)
	}
}

func TestPullRequest(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	r := &reader{ctx: context.Background(), mainRoot: t.TempDir(), env: guardutil.Env{Environ: []string{"PATH=" + bin + ":/usr/bin:/bin"}}}
	for _, c := range []struct {
		script, state string
		number        int
	}{
		{`echo '[{"number":7,"state":"CLOSED"},{"number":8,"state":"MERGED"},{"number":9,"state":"OPEN"}]'`, "open", 9},
		{`echo '[{"number":7,"state":"CLOSED"},{"number":8,"state":"MERGED"}]'`, "merged", 8},
		{`echo '[{"number":7,"state":"CLOSED"}]'`, "closed", 7},
		{`echo '[]'`, "none", 0},
		{`exit 1`, "none", 0},
	} {
		write(t, filepath.Join(bin, "gh"), "#!/bin/sh\n"+c.script+"\n", 0o755)
		if state, number := r.pullRequest("b"); state != c.state || number != c.number {
			t.Errorf("%s: %s #%d, want %s #%d", c.script, state, number, c.state, c.number)
		}
	}
	if state, _ := r.pullRequest(""); state != "none" {
		t.Errorf("no branch: %s", state)
	}
}

// liveStub is a live binary that logs its calls and answers each op with the file of its name, and its exit code.
func liveStub(t *testing.T, answers map[string]string) (bin string, calls func() string) {
	t.Helper()
	dir := t.TempDir()
	bin = filepath.Join(dir, "znlive")
	write(t, bin, `#!/bin/sh
echo "$*" >> "$0.calls"
n=$(grep -c "^$1 " "$0.calls")
for f in "$0.$1.$n" "$0.$1"; do
  [ -f "$f" ] && { cat "$f"; [ -f "$f.code" ] && exit 1; exit 0; }
done
exit 0
`, 0o755)
	for op, answer := range answers {
		answer, refused := strings.CutPrefix(answer, "!")
		write(t, bin+"."+op, answer+"\n", 0o644)
		if refused {
			write(t, bin+"."+op+".code", "", 0o644)
		}
	}
	return bin, func() string {
		raw, _ := os.ReadFile(bin + ".calls")
		return string(raw)
	}
}

func readyFact(id string) RaftFact {
	block := ""
	return RaftFact{ID: id, Title: id, Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true, Block: &block, Issues: []string{"c" + id[1:]}}
}

func TestWorkerClaims(t *testing.T) {
	t.Parallel()
	in := Input{Session: "s", Rafts: []RaftFact{readyFact("R0001"), readyFact("R0002")}}
	asked := in
	asked.Asked = "R0001"
	held := `!{"ok":false,"refused":"held","holder":"w2"}`
	for _, c := range []struct {
		name    string
		in      Input
		answers map[string]string
		env     []string
		action  string
		raft    string
		why     string
		calls   []string
		never   string
	}{
		{name: "the unit is claimed", in: in, answers: map[string]string{"claims": `{"claims":[]}`}, action: "ready", raft: "R0001",
			calls: []string{"beat --worker w1", "claims", "claim --worker w1 --unit R0001 --activity ready --raft R0001"}, never: "release"},
		{name: "one lost to another worker: the next", in: in, answers: map[string]string{"claims": `{"claims":[]}`, "claim.1": held}, action: "ready", raft: "R0002",
			calls: []string{"--unit R0001", "--unit R0002"}},
		{name: "another's unit is left alone", in: in, answers: map[string]string{"claims": `{"claims":[{"unit":"R0001","worker":"w2"}]}`}, action: "ready", raft: "R0002", never: "--unit R0001"},
		{name: "the previous action's claim is given up", in: in, answers: map[string]string{"claims": `{"claims":[{"unit":"R0009","worker":"w1","activity":"code"}]}`}, action: "ready", raft: "R0001",
			calls: []string{"release --worker w1 --outcome done"}},
		{name: "a named unit that is held", in: asked, answers: map[string]string{"claims": `{"claims":[]}`, "claim": held}, action: "wait", raft: "R0001", why: "R0001 is held by w2", never: "R0002"},
		{name: "the layer is off", in: in, env: []string{"ZN_LIVE=off"}, action: "ready", raft: "R0001", never: " "},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			bin, calls := liveStub(t, c.answers)
			env := guardutil.Env{RepoRoot: t.TempDir(), Environ: append([]string{"PATH=/usr/bin:/bin", "ZN_DISPATCH=1", "ZN_WORKER=w1", "ZN_LIVE_BIN=" + bin, "ZN_LIVE_CALL_BUDGET=20"}, c.env...)}.Normalized()
			d := newWorker(context.Background(), env).decide(context.Background(), c.in)
			if d.Action != c.action || d.Raft != c.raft || !strings.Contains(d.Why, c.why) {
				t.Errorf("decided %+v", d)
			}
			rest := calls()
			for _, call := range c.calls {
				before, after, found := strings.Cut(rest, call)
				if !found {
					t.Errorf("no call %q in order in\n%s", call, calls())
				}
				_, rest = before, after
			}
			if c.never != "" && strings.Contains(calls(), c.never) {
				t.Errorf("called %q:\n%s", c.never, calls())
			}
		})
	}
}

// A session whose daemon holds it to another model is handed nothing; one with a bad account label is registered without it.
func TestWorkerRegisters(t *testing.T) {
	t.Parallel()
	try := func(answer string) (d Decision, calls, said string) {
		bin, log := liveStub(t, map[string]string{"register": answer, "claims": `{"claims":[]}`})
		var stderr bytes.Buffer
		env := guardutil.Env{RepoRoot: t.TempDir(), Stderr: &stderr, Environ: []string{"PATH=/usr/bin:/bin", "ZN_CLI=kimi", "ZN_WORKER_PID=" + strconv.Itoa(os.Getpid()), "ZN_ACCOUNT=not a label",
			"ZN_LIVE_BIN=" + bin, "ZN_LIVE_CALL_BUDGET=20"}}.Normalized()
		d = newWorker(context.Background(), env).decide(context.Background(), Input{Rafts: []RaftFact{readyFact("R0001")}})
		return d, log(), stderr.String()
	}
	d, _, said := try(`!{"ok":false,"refused":"model","why":"it runs another model"}`)
	if d.Action != "none" || !strings.HasPrefix(d.Why, "it runs another model: this session is not registered") || !strings.Contains(said, d.Why) {
		t.Errorf("another model: %+v, said %q", d, said)
	}
	d, calls, said := try(`{"ok":true,"worker":"w7"}`)
	if d.Action != "ready" || !strings.Contains(calls, "register --cli kimi --pid "+strconv.Itoa(os.Getpid())+" --mode session") || !strings.Contains(calls, "claim --worker w7") {
		t.Errorf("registered: %+v, calls\n%s", d, calls)
	}
	if strings.Contains(calls, "--account") || !strings.Contains(said, "ZN_ACCOUNT is not a short label") {
		t.Errorf("the account: calls\n%s\nsaid %q", calls, said)
	}
}
