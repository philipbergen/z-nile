package escalation

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/handoff"
)

func c0250BuildZN(t *testing.T) string {
	t.Helper()
	modRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = modRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

type c0250Fixture struct {
	t      *testing.T
	zn     string
	base   string
	origin string
	main   string
	ghLog  string
	binDir string
}

func c0250NewFixture(t *testing.T) *c0250Fixture {
	t.Helper()
	zn := c0250BuildZN(t)
	base := t.TempDir()
	// Include "github.com" in origin path so gh PR calls exercise the stub.
	origin := filepath.Join(base, "github.com", "owner", "repo.git")
	mainDir := filepath.Join(base, "main")
	binDir := filepath.Join(base, "bin")
	ghLog := filepath.Join(base, "gh.log")
	if err := os.MkdirAll(filepath.Dir(origin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ghStub := "#!/usr/bin/env bash\necho \"$@\" >>\"" + ghLog + "\"\nif [[ \"$1 $2\" == \"pr list\" ]]; then\n  echo \"https://github.com/owner/repo/pull/42\"\nfi\nif [[ \"$1 $2\" == \"pr create\" ]]; then\n  echo \"https://github.com/owner/repo/pull/42\"\nfi\nexit 0\n"
	ghPath := filepath.Join(binDir, "gh")
	if err := os.WriteFile(ghPath, []byte(ghStub), 0o755); err != nil {
		t.Fatal(err)
	}

	fx := &c0250Fixture{t: t, zn: zn, base: base, origin: origin, main: mainDir, ghLog: ghLog, binDir: binDir}
	fx.git(base, "init", "--bare", "-b", "main", origin)
	fx.git(base, "clone", origin, mainDir)
	fx.git(mainDir, "config", "user.name", "Ada Tester")
	fx.git(mainDir, "config", "user.email", "ada@example.invalid")

	fx.write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	fx.write(".trackers/next", "issue 100 alpha-beta\nraft 100 gamma-delta\n")
	fx.write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	fx.write("z-nile/templates/raft/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ndesign: draft\ncreated: {{DATE}}\nstatus: new\n---\n\n# {{ID}}\n\n## Theme\n<!-- t -->\n\n## Order & dependencies\n<!-- o -->\n")
	fx.write("z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\nfinish\n")
	fx.write(".trackers/z-nile/issues/c0010/c0010.md", c0250StubDoc("c0010", "chore", "first issue", "preparing-a-b-c", "draft", "rank: 7\n", ""))
	fx.write(".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/c0020/c0020.md", c0250StubDoc("c0020", "chore", "second issue", "preparing-a-b-c", "ready", "rank: 3\n", "\n## Open to the human\n- F1: disputed point.\n"))
	fx.write(".trackers/z-nile/issues/c0020/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/rafts/R0020/R0020.md", c0250StubDoc("R0020", "chore", "draft raft", "preparing-a-b-c", "draft", "issues: [c0030]\n", ""))
	fx.write(".trackers/z-nile/issues/c0030/c0030.md", c0250StubDoc("c0030", "chore", "draft member", "prepared-a-b-c", "ready", "", ""))
	fx.write(".trackers/z-nile/rafts/active/R0010/R0010.md", c0250StubDoc("R0010", "chore", "active raft", "active-red-blue-gold", "ready", "issues: [c0040, c0050]\ngrouped: [c0050@111111111111]\n", ""))
	fx.write(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\nfinish\n")
	fx.write(".trackers/z-nile/issues/done/c0040/c0040.md", c0250StubDoc("c0040", "chore", "landed member", "active-red-blue-gold", "ready", "raft: R0010\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0050/c0050.md", c0250StubDoc("c0050", "chore", "active member", "active-red-blue-gold", "ready", "raft: R0010\nrank: 2\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0050/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/rafts/active/R0010/design-review-001.md", "# Review 001\nGrouped: c0050@111111111111\nVerdict: approve\n")

	fx.git(mainDir, "add", ".")
	fx.git(mainDir, "commit", "-m", "seed")
	fx.git(mainDir, "push", "-u", "origin", "main")
	return fx
}

func c0250StubDoc(id, typ, title, status, design, extraFront, extraBody string) string {
	return "---\nid: " + id + "\ntype: " + typ + "\ntitle: " + title + "\nslug: " + id + "\nstatus: " + status + "\ndesign: " + design + "\n" + extraFront + "---\n\n# " + id + ": " + title + "\n\n## Problem\nOriginal problem.\n\n## Solution\nKeep it.\n" + extraBody + "\n## Regression guard\nOverrides: none\n"
}

func c0250DraftNote(question string, withHandoff bool) string {
	s := "## Question\n" + question + "\n\n## What was tried\nTried fixing directly.\n\n## Open findings or error\nerror verbatim\n\n## Options\n- retry: retry now (recommended)\n- amend-design: revise design\n- approve: accept as is\n- split: split scope\n- abort: stop work\n"
	if withHandoff {
		s += "\n" + handoff.Render(2, [4]string{"kept interface", "layer 2 open", "internal/a.go", "first attempt failed"})
	}
	return s
}

func (fx *c0250Fixture) write(rel, content string) {
	fx.t.Helper()
	full := filepath.Join(fx.main, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		fx.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		fx.t.Fatal(err)
	}
}

func (fx *c0250Fixture) git(dir string, args ...string) string {
	fx.t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		fx.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (fx *c0250Fixture) znRun(dir string, extraEnv []string, args ...string) (stdout, stderr string, code int) {
	fx.t.Helper()
	cmd := exec.Command(fx.zn, args...)
	cmd.Dir = dir
	env := make([]string, 0, len(os.Environ())+len(extraEnv)+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ZN_") || strings.HasPrefix(kv, "CLAUDE") || strings.HasPrefix(kv, "AI_AGENT=") || strings.HasPrefix(kv, "ANTIGRAVITY_") || strings.HasPrefix(kv, "GROK_") || strings.HasPrefix(kv, "KIMI_") || strings.HasPrefix(kv, "CURSOR_") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			kept := []string{fx.binDir}
			for _, dir := range filepath.SplitList(strings.TrimPrefix(kv, "PATH=")) {
				if dir != "" && !strings.HasSuffix(filepath.ToSlash(dir), "/z-nile/bin") {
					kept = append(kept, dir)
				}
			}
			env = append(env, "PATH="+strings.Join(kept, string(filepath.ListSeparator)))
			continue
		}
		env = append(env, kv)
	}
	env = append(env, extraEnv...)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			fx.t.Fatalf("run zn %v: %v", args, err)
		}
	}
	return outBuf.String(), errBuf.String(), code
}

func (fx *c0250Fixture) onOrigin(rel string) (string, bool) {
	cmd := exec.Command("git", "show", "main:"+rel)
	cmd.Dir = fx.origin
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}

func (fx *c0250Fixture) worktree(name string) string {
	fx.t.Helper()
	wt := filepath.Join(fx.main, ".worktree", name)
	fx.git(fx.main, "worktree", "add", "-b", name, wt, "origin/main")
	return wt
}

func TestC0250CLIStatusRefusesBlockAndUnblock(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	wt := fx.worktree("prep-c0010")
	_, stderr, code := fx.znRun(wt, nil, "status", "c0010", "blocked")
	if code != 1 || !strings.Contains(stderr, "./zn block") {
		t.Fatalf("status blocked: code=%d stderr=%q", code, stderr)
	}
}

func TestC0250CLIBlockPreparingIssue(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	wt := fx.worktree("prep-c0010")
	noteFile := filepath.Join(wt, ".trackers/z-nile/issues/c0010/escalation.md")
	if err := os.WriteFile(noteFile, []byte(c0250DraftNote("Which helper?", false)), 0o644); err != nil {
		t.Fatal(err)
	}

	// Main checkout refused.
	if _, stderr, code := fx.znRun(fx.main, nil, "block", "c0010", "design-gap"); code != 1 || !strings.Contains(stderr, "worktree") {
		t.Fatalf("block in main: code=%d stderr=%q", code, stderr)
	}
	// Unknown reason refused.
	if _, _, code := fx.znRun(wt, nil, "block", "c0010", "bad-reason"); code != 1 {
		t.Fatalf("block bad reason: code=%d, want 1", code)
	}
	// Member of active raft refused naming raft and --layer.
	if _, stderr, code := fx.znRun(wt, nil, "block", "c0050", "design-gap"); code != 1 || !strings.Contains(stderr, "R0010") || !strings.Contains(stderr, "--layer") {
		t.Fatalf("block active member: code=%d stderr=%q", code, stderr)
	}
	// Tripwire refused in agent session.
	if _, _, code := fx.znRun(wt, []string{"CLAUDECODE=1"}, "block", "c0010", "tripwire"); code != 1 {
		t.Fatalf("block tripwire in agent: code=%d, want 1", code)
	}
	// Valid block publishes one commit, removes worktree note, stamps blocked-.
	if _, stderr, code := fx.znRun(wt, []string{"CLAUDE_CODE_SESSION_ID=sess-A", "CLAUDECODE=1"}, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("block c0010 failed: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(noteFile); !os.IsNotExist(err) {
		t.Error("worktree copy of escalation.md was not removed")
	}
	doc, ok := fx.onOrigin(".trackers/z-nile/issues/c0010/c0010.md")
	if !ok || !strings.Contains(doc, "status: blocked-") || !strings.Contains(doc, "blocked: design-gap") {
		t.Fatalf("origin doc not blocked:\n%s", doc)
	}
	note, ok := fx.onOrigin(".trackers/z-nile/issues/c0010/escalation.md")
	if !ok || !strings.Contains(note, "Session: sess-A") || !strings.Contains(note, "## Resume") {
		t.Fatalf("origin escalation.md missing Session or Resume:\n%s", note)
	}
	// status refuses to unblock and names resolve.
	if _, stderr, code := fx.znRun(wt, nil, "status", "c0010", "new"); code != 1 || !strings.Contains(stderr, "./zn resolve") {
		t.Fatalf("status unblock: code=%d stderr=%q", code, stderr)
	}
}

func TestC0250CLIBlockActiveRaftAndResolveGuards(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	wt := fx.worktree("R0010")
	// Write readied prompt.md and claim file.
	promptPath := filepath.Join(fx.main, ".trackers/z-nile/rafts/active/R0010/prompt.md")
	if err := os.WriteFile(promptPath, []byte("prompt"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Create a layer branch and commit so parked branch exists.
	fx.git(wt, "checkout", "-b", "R0010/2/c0050")
	fx.git(wt, "commit", "--allow-empty", "-m", "tracker: start R0010/2/c0050")

	noteFile := filepath.Join(wt, ".trackers/z-nile/rafts/active/R0010/escalation.md")
	if err := os.MkdirAll(filepath.Dir(noteFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(noteFile, []byte(c0250DraftNote("Layer 2 stuck?", true)), 0o644); err != nil {
		t.Fatal(err)
	}
	// Done layer rejected.
	if _, _, code := fx.znRun(wt, nil, "block", "R0010", "red-gate", "--layer", "c0040"); code != 1 {
		t.Fatalf("block done --layer: code=%d, want 1", code)
	}
	stdout, stderr, code := fx.znRun(wt, []string{"CLAUDE_CODE_SESSION_ID=sess-B", "CLAUDECODE=1"}, "block", "R0010", "red-gate")
	if code != 0 {
		t.Fatalf("block R0010 failed: code=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "R0010/2/c0050") {
		t.Errorf("block stdout missing parked branch: %q", stdout)
	}
	// Active raft and active member moved to backlog; done member stayed in done/.
	if _, ok := fx.onOrigin(".trackers/z-nile/rafts/R0010/R0010.md"); !ok {
		t.Fatal("R0010 did not move to backlog")
	}
	if _, ok := fx.onOrigin(".trackers/z-nile/issues/c0050/c0050.md"); !ok {
		t.Fatal("c0050 did not move to backlog")
	}
	if _, ok := fx.onOrigin(".trackers/z-nile/issues/done/c0040/c0040.md"); !ok {
		t.Fatal("landed member c0040 did not stay in done/")
	}
	if ghBytes, _ := os.ReadFile(fx.ghLog); !strings.Contains(string(ghBytes), "pr comment") {
		t.Errorf("expected gh pr comment on Layer PR, got: %q", string(ghBytes))
	}

	// Resolve guards.
	if _, _, code := fx.znRun(fx.main, []string{"ZN_DISPATCH=1"}, "resolve", "R0010", "retry"); code != 1 {
		t.Error("resolve allowed under ZN_DISPATCH")
	}
	if _, _, code := fx.znRun(fx.main, []string{"ZN_HEADLESS=1"}, "resolve", "R0010", "retry"); code != 1 {
		t.Error("resolve allowed under ZN_HEADLESS")
	}
	if _, _, code := fx.znRun(fx.main, []string{"CLAUDE_CODE_SESSION_ID=sess-B", "CLAUDECODE=1"}, "resolve", "R0010", "retry", "--said", "go"); code != 1 {
		t.Error("resolve allowed from filing session")
	}
	if _, _, code := fx.znRun(fx.main, []string{"CLAUDECODE=1"}, "resolve", "R0010", "retry"); code != 1 {
		t.Error("resolve allowed in agent session without --said")
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "R0010", "retry", "--answer", "a", "--answer-file", "b"); code != 1 {
		t.Error("resolve allowed both --answer and --answer-file")
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "R0010", "split"); code != 1 {
		t.Error("resolve split allowed without --title")
	}

	// Agent resolve approve with --said writes Decided line quoting --said and one unblocked row.
	if _, stderr, code := fx.znRun(fx.main, []string{"CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=sess-C"}, "resolve", "R0010", "approve", "--answer", "accept dep", "--said", "approve it now"); code != 0 {
		t.Fatalf("resolve approve failed: code=%d stderr=%q", code, stderr)
	}
	memDoc, _ := fx.onOrigin(".trackers/z-nile/issues/c0050/c0050.md")
	if !strings.Contains(memDoc, `Decided with the user`) || !strings.Contains(memDoc, `"approve it now"`) || !strings.Contains(memDoc, "rank: 2") {
		t.Fatalf("member doc after resolve approve unexpected:\n%s", memDoc)
	}
	prov, _ := fx.onOrigin(".trackers/z-nile/rafts/R0010/provenance.md")
	if strings.Count(prov, "| unblocked |") != 1 {
		t.Fatalf("expected exactly one unblocked row in provenance.md:\n%s", prov)
	}
}
