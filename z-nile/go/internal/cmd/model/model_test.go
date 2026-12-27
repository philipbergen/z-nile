package model

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/projects"
	"znile/internal/store"
)

func gitInitWithOriginMain(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", p, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit("init", "-b", "main")
	runGit("add", "-A")
	runGit("commit", "-m", "init")
	runGit("update-ref", "refs/remotes/origin/main", "HEAD")
}

func cleanModelEnv() []string {
	skip := map[string]bool{
		"ZN_CLI":                      true,
		"ZN_DISPATCH":                 true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"KIMI_SESSION_ID":             true,
		"GROK_SESSION_ID":             true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
	}
	out := make([]string, 0)
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && !skip[k] {
			out = append(out, kv)
		}
	}
	return out
}

func TestModelLineAndCan(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitInitWithOriginMain(t, dir, map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".models.toml": `[clis.claude]
xlight = { model = "claude-haiku-4-5" }
light = { model = "claude-sonnet-4-6" }
heavy = { model = "claude-opus-4-6", effort = "high" }
ultra = { model = "claude-opus-4-6", effort = "max" }

[activities.idea]
all = "light"
max_tokens = 100000
[activities.idea-challenge]
all = "light"
max_tokens = 100000
[activities.design]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.design-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.raft]
all = "light"
max_tokens = 100000
[activities.raft-review]
all = "light"
max_tokens = 100000
[activities.code]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.code-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.final-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.approve]
all = "light"
max_tokens = 100000
`,
	})
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"code"}, map[string][]string{"--cli": {"claude"}, "--risk": {"normal"}}, query.Options{
		Dir:    dir,
		Env:    cleanModelEnv(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("model code exit %d, stderr=%q", code, errBuf.String())
	}
	got := strings.TrimSpace(out.String())
	want := "activity=code level=normal cli=claude alias=heavy model=claude-opus-4-6 effort=high context=- subagent=opus"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, map[string][]string{"--can": {"true"}, "--cli": {"claude"}}, query.Options{
		Dir:    dir,
		Env:    cleanModelEnv(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("model --can exit %d, stderr=%q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "code/normal") {
		t.Fatalf("expected code/normal in --can output: %q", out.String())
	}
}

func TestModelUsageErrors(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{}, query.Options{
		Dir:    t.TempDir(),
		Env:    []string{"PATH=" + os.Getenv("PATH")},
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 2 || !strings.Contains(errBuf.String(), "name an activity or an alias") {
		t.Fatalf("expected exit 2 usage error, got code=%d stderr=%q", code, errBuf.String())
	}
}

func TestModelForItemRiskDiagnosticsAndRaftIssues(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitInitWithOriginMain(t, dir, map[string]string{
		"z-nile/projects.toml": "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".models.toml": `[clis.claude]
xlight = { model = "claude-haiku-4-5" }
light = { model = "claude-sonnet-4-6" }
heavy = { model = "claude-opus-4-6", effort = "high" }
ultra = { model = "claude-opus-4-6", effort = "max" }

[activities.idea]
all = "light"
max_tokens = 100000
[activities.idea-challenge]
all = "light"
max_tokens = 100000
[activities.design]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.design-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.raft]
all = "light"
max_tokens = 100000
[activities.raft-review]
all = "light"
max_tokens = 100000
[activities.code]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.final-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.approve]
all = "light"
max_tokens = 100000
`,
		".trackers/z-nile/issues/c0010/c0010.md": "---\nid: c0010\ntype: chore\nslug: bad-risk\nrisk: bogus\n---\n",
		".trackers/z-nile/issues/c0011/c0011.md": "---\nid: c0011\ntype: chore\nslug: easy-one\nraft: R0010\nrisk: easy\n---\n",
		".trackers/z-nile/rafts/R0010/R0010.md":  "---\nid: R0010\ntype: chore\nslug: missing-member\nissues: [c0011, c0020]\n---\n",
		".trackers/z-nile/issues/c0012/c0012.md": "---\nid: c0012\ntype: chore\nslug: risky-unlinked\nrisk: risky\n---\n",
		".trackers/z-nile/rafts/R0011/R0011.md":  "---\nid: R0011\ntype: chore\nslug: unlinked-risky\nissues: [c0011, c0012]\n---\n",
	})

	// Invalid risk: must format <item.ID>, not <item.Doc>.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"design"}, map[string][]string{"--for": {"c0010"}, "--cli": {"claude"}}, query.Options{
		Dir:    dir,
		Env:    cleanModelEnv(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 2 || strings.TrimSpace(errBuf.String()) != "model: c0010: risk is bogus: easy, normal or risky" {
		t.Fatalf("invalid risk: code=%d stderr=%q", code, errBuf.String())
	}

	// Raft with an easy member and a missing member enforces normal floor.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"final-review"}, map[string][]string{"--for": {"R0010"}, "--cli": {"claude"}}, query.Options{
		Dir:    dir,
		Env:    cleanModelEnv(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "level=normal ") || !strings.Contains(out.String(), "alias=heavy") {
		t.Fatalf("missing member raft: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	// Raft whose issues: lists an unlinked risky member resolves risky.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"final-review"}, map[string][]string{"--for": {"R0011"}, "--cli": {"claude"}}, query.Options{
		Dir:    dir,
		Env:    cleanModelEnv(),
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "level=risky ") || !strings.Contains(out.String(), "alias=ultra") {
		t.Fatalf("unlinked risky member raft: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestAgentSessionModel(t *testing.T) {
	t.Parallel()
	layer, err := guardutil.Parse(`
[clis.agent]
xlight = { model = "grok-4.7" }
heavy = { model = "gemini-4-neon" }
max_calls = 200
max_minutes = 240
[activities.idea]
max_tokens = 1
all = "xlight"
[activities.idea-challenge]
max_tokens = 1
all = "xlight"
[activities.design]
max_tokens = 1
all = "heavy"
[activities.design-review]
max_tokens = 1
all = "heavy"
[activities.raft]
max_tokens = 1
all = "heavy"
[activities.raft-review]
max_tokens = 1
all = "heavy"
[activities.code]
max_tokens = 1
all = "heavy"
[activities.final-review]
max_tokens = 1
all = "heavy"
[activities.approve]
max_tokens = 1
all = "heavy"
`, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	id := "27e26b4e-1824-4d9f-ab8b-72610963018a"
	dir := filepath.Join(home, ".grok", "agent-host", "sessions", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "grok-session-model"), []byte("grok-4.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOME": home, "GROK_SESSION_ID": id, "ZN_CLI": "agent"}
	named, why, err := SessionModel(env, []guardutil.ModelsLayer{layer}, "agent")
	if err != nil || why != "" || named != "grok-4.7" {
		t.Fatalf("SessionModel = (%q, %q, %v)", named, why, err)
	}
	line, err := dispatchLine("code", "c0557", "R0301", "agent")
	if err != nil || line != "zn dispatch z-code R0301 --cli agent" {
		t.Fatalf("dispatchLine = (%q, %v)", line, err)
	}
}

func TestAuthorsOfRaftPrepAndErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitInitWithOriginMain(t, dir, map[string]string{
		"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/rafts/R0010/R0010.md":  "---\nid: R0010\ntype: chore\ntitle: Sample\nslug: sample\nissues: [c0010]\nstatus: prepared-a-b-c\n---\n# R0010\n",
		".trackers/z-nile/issues/c0010/c0010.md": "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0010\n",
		".trackers/z-nile/issues/c0010/spend.d/host-00000001.tsv": "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
			"2026-12-21 10:00\tprep\t12\t2\tprep\t500\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai\n",
		".trackers/z-nile/rafts/R0020/R0020.md": "---\nid: R0020\ntype: chore\ntitle: Empty\nslug: empty\nissues: []\nstatus: prepared-a-b-c\n---\n# R0020\n",
	})
	reg, err := projects.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	tr := store.NewTracker(dir, reg)
	r10, err := tr.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	authors, note := authorsOf(dir, tr, r10, "raft-review")
	if note != "" || !slices.Equal(authors, []string{"claude-opus-4-6"}) {
		t.Fatalf("authorsOf(R0010, raft-review) = (%v, %q), want ([claude-opus-4-6], \"\")", authors, note)
	}
	r20, err := tr.Get("R0020")
	if err != nil {
		t.Fatal(err)
	}
	missing, missingNote := authorsOf(dir, tr, r20, "raft-review")
	wantNote := "model: the writer's model could not be read (R0020 has no prep spend row with a model): same-model is not reported"
	if len(missing) != 0 || missingNote != wantNote {
		t.Fatalf("authorsOf(R0020, raft-review) = (%v, %q), want (nil, %q)", missing, missingNote, wantNote)
	}
	unknown, unknownNote := authorsOf(dir, tr, r10, "unknown-activity")
	if len(unknown) != 0 || unknownNote != "" {
		t.Fatalf("authorsOf(R0010, unknown-activity) = (%v, %q), want (nil, \"\")", unknown, unknownNote)
	}
}
