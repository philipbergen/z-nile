package escalation

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/handoff"
	"znile/internal/store"
	"znile/internal/trackerfmt"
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

	fx.write(".gitignore", ".cache/\n.worktree/\n")
	fx.write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	fx.write(".trackers/next", "issue 100 alpha-beta\nraft 100 gamma-delta\n")
	fx.write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	fx.write("z-nile/templates/raft/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ndesign: draft\ncreated: {{DATE}}\nstatus: new\n---\n\n# {{ID}}\n\n## Theme\n<!-- t -->\n\n## Order & dependencies\n<!-- o -->\n")
	fx.write("z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: member\" true\nfinish\n")
	fx.write("z-nile/templates/board.html", "<html>{{MARKED}}{{NOTICE}}{{STATS}}<script type=\"application/json\" id=\"board-data\">{{DATA}}</script></html>")
	fx.write("z-nile/templates/prompt.md", "# {{RAFT_ID}} {{RAFT_TITLE}} ({{RAFT_TYPE}})\nProject: {{PROJECT}}\nDoc: {{RAFT_DOC}}\nCheck: {{RAFT_CHECK}}\nArch: {{ARCHITECTURE_PATH}}\nTheme: {{THEME}}\nOrder: {{ORDER}}\nCross: {{CROSS_RAFT}}\nInterfaces: {{INTERFACES}}\nWorkstreams: {{WORKSTREAMS}}\nArchitecture: {{ARCHITECTURE}}\nIssues: {{ISSUE_IDS}}\n{{ISSUES}}\n{{SKILLS}}\n")
	modRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	markedPath := filepath.Join(modRoot, "..", "vendor", "marked.umd.js")
	if os.Getenv("ZN_ROOT") != "" {
		markedPath = filepath.Join(os.Getenv("ZN_ROOT"), "z-nile", "vendor", "marked.umd.js")
	}
	markedBytes, err := os.ReadFile(markedPath)
	if err != nil {
		t.Fatalf("read marked.umd.js: %v", err)
	}
	fx.write("z-nile/vendor/marked.umd.js", string(markedBytes))
	fx.write(".trackers/z-nile/issues/c0010/c0010.md", c0250StubDoc("c0010", "chore", "first issue", "preparing-a-b-c", "draft", "rank: 7\n", ""))
	fx.write(".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/c0020/c0020.md", c0250StubDoc("c0020", "chore", "second issue", "preparing-a-b-c", "ready", "rank: 3\n", "\n## Open to the human\n- F1: first disputed.\n- F2: second disputed.\n"))
	fx.write(".trackers/z-nile/issues/c0020/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/rafts/R0020/R0020.md", c0250StubDoc("R0020", "chore", "draft raft", "preparing-a-b-c", "draft", "issues: [c0030]\n", ""))
	fx.write(".trackers/z-nile/issues/c0030/c0030.md", c0250StubDoc("c0030", "chore", "draft member", "prepared-a-b-c", "ready", "", ""))
	fx.write(".trackers/z-nile/rafts/active/R0010/R0010.md", c0250StubDoc("R0010", "chore", "active raft", "active-red-blue-gold", "ready", "issues: [c0040, c0050]\ngrouped: [c0050@111111111111]\n", ""))
	fx.write(".trackers/z-nile/rafts/active/R0010/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: member\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/done/c0040/c0040.md", c0250StubDoc("c0040", "chore", "landed member", "active-red-blue-gold", "ready", "raft: R0010\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0050/c0050.md", c0250StubDoc("c0050", "chore", "active member", "active-red-blue-gold", "ready", "raft: R0010\nrank: 2\napproval: pre-code\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0050/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/rafts/active/R0010/design-review-001.md", "# Review 001\nGrouped: [c0050@111111111111]\nVerdict: approve\n")

	// Two-active-member raft for missing --layer refusal.
	fx.write(".trackers/z-nile/rafts/active/R0030/R0030.md", c0250StubDoc("R0030", "chore", "two active raft", "active-one-two-six", "ready", "issues: [c0060, c0070]\n", ""))
	fx.write(".trackers/z-nile/rafts/active/R0030/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: member\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/active/c0060/c0060.md", c0250StubDoc("c0060", "chore", "member one", "active-one-two-six", "ready", "raft: R0030\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0060/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/active/c0070/c0070.md", c0250StubDoc("c0070", "chore", "member two", "active-one-two-six", "ready", "raft: R0030\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0070/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")

	// Single-active-member raft (no landed member) for retired/emptied and retry resume checks.
	fx.write(".trackers/z-nile/rafts/active/R0040/R0040.md", c0250StubDoc("R0040", "chore", "solo active raft", "active-sun-sea-sky", "ready", "issues: [c0080]\n", ""))
	fx.write(".trackers/z-nile/rafts/active/R0040/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: member\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/active/c0080/c0080.md", c0250StubDoc("c0080", "chore", "solo member", "active-sun-sea-sky", "ready", "raft: R0040\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0080/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")

	// One-landed + one-active raft for done/ emptied check.
	fx.write(".trackers/z-nile/rafts/active/R0050/R0050.md", c0250StubDoc("R0050", "chore", "half done raft", "active-oak-elm-ash", "ready", "issues: [c0090, c0091]\n", ""))
	fx.write(".trackers/z-nile/rafts/active/R0050/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: member\" true\nfinish\n")
	fx.write(".trackers/z-nile/issues/done/c0090/c0090.md", c0250StubDoc("c0090", "chore", "already done", "active-oak-elm-ash", "ready", "raft: R0050\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0091/c0091.md", c0250StubDoc("c0091", "chore", "last active", "active-oak-elm-ash", "ready", "raft: R0050\n", ""))
	fx.write(".trackers/z-nile/issues/active/c0091/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")

	fx.git(mainDir, "add", ".")
	fx.git(mainDir, "commit", "-m", "seed")
	fx.git(mainDir, "push", "-u", "origin", "main")
	return fx
}

func c0250StubDoc(id, typ, title, status, design, extraFront, extraBody string) string {
	return "---\nid: " + id + "\ntype: " + typ + "\ntitle: " + title + "\nslug: " + id + "\nstatus: " + status + "\ndesign: " + design + "\n" + extraFront + "---\n\n# " + id + ": " + title + "\n\n## Problem\nOriginal problem.\n\n## Solution\nKeep it.\n" + extraBody + "\n## Regression guard\nOverrides: none\n"
}

func c0250DraftNote(question string, withHandoff bool) string {
	hdr := "Stage: design\nAvoidable: not-avoidable\nAvoidable reason: surfaced during design\n\n"
	if withHandoff {
		hdr = "Stage: implementation\n\n"
	}
	s := hdr + "## Question\n" + question + "\n\n## What was tried\nTried fixing directly.\n\n## Open findings or error\nerror verbatim\n\n## Options\n- retry: retry now (recommended)\n- amend-design: revise design\n- approve: accept as is\n- split: split scope\n- abort: stop work\n"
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

func (fx *c0250Fixture) approve(id string) {
	fx.t.Helper()
	tracker, err := store.OpenTracker(fx.main)
	if err != nil {
		fx.t.Fatalf("open tracker: %v", err)
	}
	item, err := tracker.Get(id)
	if err != nil {
		fx.t.Fatalf("get %s: %v", id, err)
	}
	parts, _, err := query.CollectContract(fx.main, tracker.Registry, *item)
	if err != nil {
		fx.t.Fatalf("CollectContract %s: %v", id, err)
	}
	partHashes := trackerfmt.PartHashes(parts)
	partNames := make([]string, 0, len(partHashes))
	for name := range partHashes {
		partNames = append(partNames, name)
	}
	trackerfmt.SortContractNames(partNames)
	partEntries := make([]string, 0, len(partNames))
	for _, name := range partNames {
		partEntries = append(partEntries, name+"="+partHashes[name])
	}
	rel := item.Dir + "/approval.md"
	row := "2026-12-28T00:00:00Z\tAda\t" + trackerfmt.HashContract(parts) + "\t" + strings.Join(partEntries, ";") + "\n"
	fx.write(rel, trackerfmt.ApprovalHeader+row)
	fx.git(fx.main, "add", rel)
	fx.git(fx.main, "commit", "-m", "tracker: approve "+id)
	fx.git(fx.main, "push", "origin", "main")
}

func (fx *c0250Fixture) writeNote(wt, rel, content string) string {
	fx.t.Helper()
	p := filepath.Join(wt, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		fx.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		fx.t.Fatal(err)
	}
	return p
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
	noteFile := fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Which helper?", false))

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
	// Bad note (missing required section / zero recommended) refused.
	fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", "## Question\nOnly question.\n")
	if _, _, code := fx.znRun(wt, nil, "block", "c0010", "design-gap"); code != 1 {
		t.Fatalf("block bad note: code=%d, want 1", code)
	}
	// Already-resolved note refused.
	fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Already resolved?", false)+"\n## Resolution\nDecision: retry\nAnswer: none\nBy: human:Ada\nWhen: 2026-12-20 01:00\n")
	if _, _, code := fx.znRun(wt, nil, "block", "c0010", "design-gap"); code != 1 {
		t.Fatalf("block resolved note: code=%d, want 1", code)
	}
	// Valid block publishes one commit, removes worktree note, stamps blocked-.
	fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Which helper?", false))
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
	// Re-filing a missing/unreadable note on an already-blocked item preserves its status.
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")
	fx.write(".trackers/z-nile/issues/c0010/escalation.md", "corrupt note")
	fx.git(fx.main, "add", ".trackers/z-nile/issues/c0010/escalation.md")
	fx.git(fx.main, "commit", "-m", "corrupt note")
	fx.git(fx.main, "push", "origin", "main")
	beforeDoc, _ := fx.onOrigin(".trackers/z-nile/issues/c0010/c0010.md")
	fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Refiled question?", false))
	if _, stderr, code := fx.znRun(wt, nil, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("re-file block c0010 failed: code=%d stderr=%q", code, stderr)
	}
	afterDoc, _ := fx.onOrigin(".trackers/z-nile/issues/c0010/c0010.md")
	if afterDoc != beforeDoc {
		t.Fatalf("re-file changed item doc status:\nbefore:\n%s\nafter:\n%s", beforeDoc, afterDoc)
	}
	if refiled, _ := fx.onOrigin(".trackers/z-nile/issues/c0010/escalation.md"); !strings.Contains(refiled, "Refiled question?") {
		t.Fatalf("re-filed note missing updated question:\n%s", refiled)
	}
}

func TestC0250CLIBlockActiveRaftAndArchive(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	wt := filepath.Join(fx.main, ".worktree", "R0010")
	fx.git(fx.main, "worktree", "add", "--detach", wt, "origin/main")
	promptPath := filepath.Join(fx.main, ".trackers/z-nile/rafts/active/R0010/prompt.md")
	claimPath := filepath.Join(fx.main, ".cache/tracker-claim-R0010")
	if err := os.MkdirAll(filepath.Dir(claimPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(promptPath, []byte("prompt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claimPath, []byte("claim"), 0o644); err != nil {
		t.Fatal(err)
	}
	fx.git(wt, "checkout", "-b", "R0010/2/c0050")
	fx.git(wt, "commit", "--allow-empty", "-m", "tracker: start R0010/2/c0050")

	fx.writeNote(wt, ".trackers/z-nile/rafts/active/R0010/escalation.md", c0250DraftNote("Layer 2 stuck?", true))
	// Done layer rejected.
	if _, _, code := fx.znRun(wt, nil, "block", "R0010", "red-gate", "--layer", "c0040"); code != 1 {
		t.Fatalf("block done --layer: code=%d, want 1", code)
	}
	// Two-active-member raft refuses missing --layer.
	wt30 := filepath.Join(fx.main, ".worktree", "R0030")
	fx.git(fx.main, "worktree", "add", "--detach", wt30, "origin/main")
	fx.writeNote(wt30, ".trackers/z-nile/rafts/active/R0030/escalation.md", c0250DraftNote("Which layer?", true))
	if _, stderr, code := fx.znRun(wt30, nil, "block", "R0030", "red-gate"); code != 1 || !strings.Contains(stderr, "--layer") {
		t.Fatalf("block 2-active-member raft without --layer: code=%d stderr=%q", code, stderr)
	}

	stdout, stderr, code := fx.znRun(wt, []string{"CLAUDE_CODE_SESSION_ID=sess-B", "CLAUDECODE=1"}, "block", "R0010", "red-gate")
	if code != 0 {
		t.Fatalf("block R0010 failed: code=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "R0010/2/c0050") {
		t.Errorf("block stdout missing parked branch: %q", stdout)
	}
	// prompt.md and claim file removed.
	if _, err := os.Stat(promptPath); !os.IsNotExist(err) {
		t.Error("prompt.md was not removed after blocking active raft")
	}
	if _, err := os.Stat(claimPath); !os.IsNotExist(err) {
		t.Error(".cache/tracker-claim-R0010 was not removed after blocking active raft")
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

	// Second block on an issue after resolving archives the first resolved note to escalation-001.md.
	wt10 := fx.worktree("prep-c0010")
	fx.writeNote(wt10, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("First block?", false))
	if _, stderr, code := fx.znRun(wt10, nil, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("first block c0010: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "c0010", "retry"); code != 0 {
		t.Fatalf("resolve c0010 retry: code=%d stderr=%q", code, stderr)
	}
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")
	if _, stderr, code := fx.znRun(wt10, nil, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("reclaim c0010 preparing: code=%d stderr=%q", code, stderr)
	}
	fx.writeNote(wt10, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Second block?", false))
	if _, stderr, code := fx.znRun(wt10, nil, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("second block c0010: code=%d stderr=%q", code, stderr)
	}
	if arch, ok := fx.onOrigin(".trackers/z-nile/issues/c0010/escalation-001.md"); !ok || !strings.Contains(arch, "First block?") {
		t.Fatalf("expected prior resolved note archived at escalation-001.md:\n%s", arch)
	}
}

func TestC0250CLIResolveGuards(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	wt := fx.worktree("prep-c0010")
	// Resolving a non-blocked item refused.
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "c0010", "retry"); code != 1 {
		t.Error("resolve allowed on non-blocked item")
	}

	fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Guard test?", false))
	if _, stderr, code := fx.znRun(wt, []string{"CLAUDE_CODE_SESSION_ID=sess-B", "CLAUDECODE=1"}, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("block c0010: code=%d stderr=%q", code, stderr)
	}
	if _, _, code := fx.znRun(fx.main, []string{"ZN_DISPATCH=1"}, "resolve", "c0010", "retry"); code != 1 {
		t.Error("resolve allowed under ZN_DISPATCH")
	}
	if _, _, code := fx.znRun(fx.main, []string{"ZN_HEADLESS=1"}, "resolve", "c0010", "retry"); code != 1 {
		t.Error("resolve allowed under ZN_HEADLESS")
	}
	if _, _, code := fx.znRun(fx.main, []string{"CLAUDE_CODE_SESSION_ID=sess-B", "CLAUDECODE=1"}, "resolve", "c0010", "retry", "--said", "go"); code != 1 {
		t.Error("resolve allowed from filing session")
	}
	if _, _, code := fx.znRun(fx.main, []string{"CLAUDECODE=1"}, "resolve", "c0010", "retry"); code != 1 {
		t.Error("resolve allowed in agent session without --said")
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "c0010", "retry", "--answer", "a", "--answer-file", "b"); code != 1 {
		t.Error("resolve allowed both --answer and --answer-file")
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "c0010", "split"); code != 1 {
		t.Error("resolve split allowed without --title")
	}
	// Terminal resolve without --said succeeds.
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "c0010", "approve", "--answer", "terminal ok"); code != 0 {
		t.Fatalf("terminal resolve without --said failed: code=%d stderr=%q", code, stderr)
	}

	// review-exhausted --rule validation (missing and extra refused, exact accepted).
	wt2 := fx.worktree("prep-c0020")
	fx.writeNote(wt2, ".trackers/z-nile/issues/c0020/escalation.md", c0250DraftNote("Two findings open", false))
	if _, stderr, code := fx.znRun(wt2, nil, "block", "c0020", "review-exhausted"); code != 0 {
		t.Fatalf("block c0020 review-exhausted: code=%d stderr=%q", code, stderr)
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "c0020", "retry", "--rule", "F1=keep"); code != 1 {
		t.Error("review-exhausted resolve accepted missing --rule F2")
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "c0020", "retry", "--rule", "F1=keep", "--rule", "F2=fix", "--rule", "F3=extra"); code != 1 {
		t.Error("review-exhausted resolve accepted extra --rule F3")
	}
	if _, stderr, code := fx.znRun(fx.main, []string{"CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=sess-C"}, "resolve", "c0020", "approve", "--answer", "rule both", "--said", "take both rulings", "--rule", "F1=keep", "--rule", "F2=fix"); code != 0 {
		t.Fatalf("review-exhausted resolve with exact rules failed: code=%d stderr=%q", code, stderr)
	}
	doc, _ := fx.onOrigin(".trackers/z-nile/issues/c0020/c0020.md")
	if !strings.Contains(doc, `"take both rulings"`) {
		t.Fatalf("Decided line did not quote --said:\n%s", doc)
	}
}

func TestC0250CLIResolveDecisionsAndRulings(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)

	// Issue amend-design -> design: draft, status: new-.
	wt10 := fx.worktree("prep-c0010")
	fx.writeNote(wt10, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Need redesign?", false))
	if _, stderr, code := fx.znRun(wt10, nil, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("block c0010: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "c0010", "amend-design"); code != 0 {
		t.Fatalf("resolve c0010 amend-design: code=%d stderr=%q", code, stderr)
	}
	d10, _ := fx.onOrigin(".trackers/z-nile/issues/c0010/c0010.md")
	if !strings.Contains(d10, "design: draft") || !strings.Contains(d10, "status: new-") || strings.Contains(d10, "blocked:") {
		t.Fatalf("unexpected c0010 after amend-design:\n%s", d10)
	}

	// Issue split -> new backlog issue + Scope decision line.
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")
	fx.writeNote(wt10, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Split second half?", false))
	if _, stderr, code := fx.znRun(wt10, nil, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("reclaim c0010: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(wt10, nil, "block", "c0010", "needs-decision"); code != 0 {
		t.Fatalf("block c0010 for split: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "c0010", "split", "--title", "Follow-up part", "--answer", "split out part two"); code != 0 {
		t.Fatalf("resolve c0010 split: code=%d stderr=%q", code, stderr)
	}
	d10, _ = fx.onOrigin(".trackers/z-nile/issues/c0010/c0010.md")
	if !strings.Contains(d10, "Scope decision (user,") || !strings.Contains(d10, "c0100") {
		t.Fatalf("c0010 missing Scope decision after split:\n%s", d10)
	}
	if _, ok := fx.onOrigin(".trackers/z-nile/issues/c0100/c0100.md"); !ok {
		t.Fatal("split did not create new backlog issue c0100")
	}

	// Draft raft: approve/amend-design act as retry, split refused.
	wt20 := fx.worktree("prep-R0020")
	fx.writeNote(wt20, ".trackers/z-nile/rafts/R0020/escalation.md", c0250DraftNote("Draft raft stuck?", true))
	if _, stderr, code := fx.znRun(wt20, nil, "block", "R0020", "design-gap"); code != 0 {
		t.Fatalf("block R0020: code=%d stderr=%q", code, stderr)
	}
	if _, _, code := fx.znRun(fx.main, nil, "resolve", "R0020", "split", "--title", "nope"); code != 1 {
		t.Error("draft raft split must be refused")
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "R0020", "approve", "--answer", "ok"); code != 0 {
		t.Fatalf("draft raft approve: code=%d stderr=%q", code, stderr)
	}
	if r20, _ := fx.onOrigin(".trackers/z-nile/rafts/R0020/R0020.md"); !strings.Contains(r20, "status: new-") || strings.Contains(r20, "Decided with the user") {
		t.Fatalf("draft raft approve unexpected:\n%s", r20)
	}

	// Active raft abort leaves raft prepared and prints parked branch.
	wt10R := filepath.Join(fx.main, ".worktree", "R0010")
	fx.git(fx.main, "worktree", "add", "--detach", wt10R, "origin/main")
	fx.git(wt10R, "checkout", "-b", "R0010/2/c0050")
	fx.git(wt10R, "commit", "--allow-empty", "-m", "tracker: start R0010/2/c0050")
	fx.writeNote(wt10R, ".trackers/z-nile/rafts/active/R0010/escalation.md", c0250DraftNote("Abort?", true))
	if _, stderr, code := fx.znRun(wt10R, nil, "block", "R0010", "red-gate"); code != 0 {
		t.Fatalf("block R0010: code=%d stderr=%q", code, stderr)
	}
	stdout, stderr, code := fx.znRun(fx.main, nil, "resolve", "R0010", "abort")
	if code != 0 || !strings.Contains(stdout, "R0010/2/c0050") {
		t.Fatalf("resolve R0010 abort: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if r10, _ := fx.onOrigin(".trackers/z-nile/rafts/R0010/R0010.md"); !strings.Contains(r10, "status: prepared-") {
		t.Fatalf("raft after abort not prepared:\n%s", r10)
	}

	// Emptied raft with zero landed members moves to retired/ (retired: emptied).
	wt40 := filepath.Join(fx.main, ".worktree", "R0040")
	fx.git(fx.main, "worktree", "add", "--detach", wt40, "origin/main")
	fx.writeNote(wt40, ".trackers/z-nile/rafts/active/R0040/escalation.md", c0250DraftNote("Unfold solo?", true))
	if _, stderr, code := fx.znRun(wt40, nil, "block", "R0040", "design-gap"); code != 0 {
		t.Fatalf("block R0040: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "R0040", "amend-design"); code != 0 {
		t.Fatalf("resolve R0040 amend-design: code=%d stderr=%q", code, stderr)
	}
	if r40, ok := fx.onOrigin(".trackers/z-nile/rafts/retired/R0040/R0040.md"); !ok || !strings.Contains(r40, "retired: emptied") {
		t.Fatalf("expected emptied R0040 in retired/ with retired: emptied:\n%s", r40)
	}

	// Emptied raft with a landed member moves to done/.
	wt50 := filepath.Join(fx.main, ".worktree", "R0050")
	fx.git(fx.main, "worktree", "add", "--detach", wt50, "origin/main")
	fx.writeNote(wt50, ".trackers/z-nile/rafts/active/R0050/escalation.md", c0250DraftNote("Unfold last active?", true))
	if _, stderr, code := fx.znRun(wt50, nil, "block", "R0050", "design-gap"); code != 0 {
		t.Fatalf("block R0050: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "R0050", "amend-design"); code != 0 {
		t.Fatalf("resolve R0050 amend-design: code=%d stderr=%q", code, stderr)
	}
	if _, ok := fx.onOrigin(".trackers/z-nile/rafts/done/R0050/R0050.md"); !ok {
		t.Fatal("expected emptied R0050 with landed member c0090 to move to done/")
	}

	// ./zn rulings applies recorded rulings to ## Open to the human.
	wtC20 := fx.worktree("prep-c0020")
	fx.writeNote(wtC20, ".trackers/z-nile/issues/c0020/escalation.md", c0250DraftNote("Review cap reached", false))
	if _, stderr, code := fx.znRun(wtC20, nil, "block", "c0020", "review-exhausted"); code != 0 {
		t.Fatalf("block c0020: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "c0020", "retry", "--rule", "F1=keep", "--rule", "F2=fix"); code != 0 {
		t.Fatalf("resolve c0020 retry: code=%d stderr=%q", code, stderr)
	}
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")
	fx.git(wtC20, "merge", "-q", "origin/main")
	if _, stderr, code := fx.znRun(wtC20, nil, "rulings", "c0020"); code != 0 {
		t.Fatalf("zn rulings c0020 failed: code=%d stderr=%q", code, stderr)
	}
	c20bytes, err := os.ReadFile(filepath.Join(wtC20, ".trackers/z-nile/issues/c0020/c0020.md"))
	if err != nil {
		t.Fatal(err)
	}
	c20text := string(c20bytes)
	if !strings.Contains(c20text, "Ruled (user,") || !strings.Contains(c20text, "keep") || !strings.Contains(c20text, "fix") {
		t.Fatalf("zn rulings did not apply Ruled lines:\n%s", c20text)
	}
}

func TestC0250CLIReadyAndResumeAfterResolve(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	doneBefore, _ := fx.onOrigin(".trackers/z-nile/issues/done/c0040/c0040.md")

	wt := filepath.Join(fx.main, ".worktree", "R0010")
	fx.git(fx.main, "worktree", "add", "--detach", wt, "origin/main")
	fx.git(wt, "checkout", "-b", "R0010/2/c0050")
	fx.git(wt, "commit", "--allow-empty", "-m", "tracker: start R0010/2/c0050")
	fx.writeNote(wt, ".trackers/z-nile/rafts/active/R0010/escalation.md", c0250DraftNote("Need approve?", true))
	if _, stderr, code := fx.znRun(wt, nil, "block", "R0010", "needs-decision"); code != 0 {
		t.Fatalf("block R0010: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, []string{"CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=sess-D"}, "resolve", "R0010", "approve", "--answer", "accept", "--said", "approved"); code != 0 {
		t.Fatalf("resolve R0010 approve: code=%d stderr=%q", code, stderr)
	}
	// grouped: and design-review-001.md Grouped: re-recorded (old placeholder hash replaced).
	r10, _ := fx.onOrigin(".trackers/z-nile/rafts/R0010/R0010.md")
	if strings.Contains(r10, "c0050@111111111111") {
		t.Fatalf("grouped: was not re-recorded on R0010:\n%s", r10)
	}
	rev, _ := fx.onOrigin(".trackers/z-nile/rafts/R0010/design-review-001.md")
	if strings.Contains(rev, "c0050@111111111111") {
		t.Fatalf("Grouped: was not re-recorded on design-review-001.md:\n%s", rev)
	}
	// ready refuses before c0050 is re-approved after Decided line.
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")
	if _, rErr, code := fx.znRun(fx.main, nil, "ready", "R0010"); code == 0 || !strings.Contains(strings.ToLower(rErr), "approv") {
		t.Fatalf("ready R0010 before re-approval: code=%d stderr=%q, want non-zero mentioning approval", code, rErr)
	}
	// After re-approving c0050 with its post-Decided contract hash, ready R0010 passes and start resumes at layer 2.
	fx.approve("c0050")
	if _, stderr, code := fx.znRun(fx.main, nil, "ready", "R0010"); code != 0 {
		t.Fatalf("ready R0010 after re-approval failed (grouped:/Grouped: mismatch?): code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(wt, nil, "start", "R0010"); code != 0 {
		t.Fatalf("start R0010 after re-approval failed: code=%d stderr=%q", code, stderr)
	}
	if br := fx.git(wt, "rev-parse", "--abbrev-ref", "HEAD"); br != "R0010/2/c0050" {
		t.Fatalf("expected resumed branch R0010/2/c0050, got %q", br)
	}
	if doneAfter, _ := fx.onOrigin(".trackers/z-nile/issues/done/c0040/c0040.md"); doneAfter != doneBefore {
		t.Fatal("landed member c0040 changed byte-for-byte")
	}

	// Ready and start resume on parked branch after resolve retry (on R0040 with solo active member).
	wt40 := filepath.Join(fx.main, ".worktree", "R0040")
	fx.git(fx.main, "worktree", "add", "--detach", wt40, "origin/main")
	fx.git(wt40, "checkout", "-b", "R0040/1/c0080")
	fx.git(wt40, "commit", "--allow-empty", "-m", "tracker: start R0040/1/c0080")
	fx.writeNote(wt40, ".trackers/z-nile/rafts/active/R0040/escalation.md", c0250DraftNote("Transient error?", true))
	if _, stderr, code := fx.znRun(wt40, nil, "block", "R0040", "red-gate"); code != 0 {
		t.Fatalf("block R0040: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(fx.main, nil, "resolve", "R0040", "retry"); code != 0 {
		t.Fatalf("resolve R0040 retry: code=%d stderr=%q", code, stderr)
	}
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")
	fx.approve("c0080")
	if _, stderr, code := fx.znRun(fx.main, nil, "ready", "R0040"); code != 0 {
		t.Fatalf("ready R0040 after retry failed: code=%d stderr=%q", code, stderr)
	}
	if _, stderr, code := fx.znRun(wt40, nil, "start", "R0040"); code != 0 {
		t.Fatalf("start R0040 after retry failed: code=%d stderr=%q", code, stderr)
	}
	if br := fx.git(wt40, "rev-parse", "--abbrev-ref", "HEAD"); br != "R0040/1/c0080" {
		t.Fatalf("expected resumed branch R0040/1/c0080, got %q", br)
	}
}

func TestC0250CLIBoardListStatusRaftPlanFold(t *testing.T) {
	t.Parallel()
	fx := c0250NewFixture(t)
	wt := fx.worktree("prep-c0010")
	fx.writeNote(wt, ".trackers/z-nile/issues/c0010/escalation.md", c0250DraftNote("Which helper?", false))
	if _, stderr, code := fx.znRun(wt, nil, "block", "c0010", "design-gap"); code != 0 {
		t.Fatalf("block c0010: code=%d stderr=%q", code, stderr)
	}
	wtR := filepath.Join(fx.main, ".worktree", "R0010")
	fx.git(fx.main, "worktree", "add", "--detach", wtR, "origin/main")
	fx.writeNote(wtR, ".trackers/z-nile/rafts/active/R0010/escalation.md", c0250DraftNote("Raft stuck?", true))
	if _, stderr, code := fx.znRun(wtR, nil, "block", "R0010", "red-gate"); code != 0 {
		t.Fatalf("block R0010: code=%d stderr=%q", code, stderr)
	}
	fx.git(fx.main, "fetch", "-q", "origin")
	fx.git(fx.main, "merge", "-q", "--ff-only", "origin/main")

	// list and status print blocked items first.
	listOut, listErr, code := fx.znRun(fx.main, nil, "list", "backlog")
	if code != 0 {
		t.Fatalf("list backlog: code=%d stderr=%q", code, listErr)
	}
	if i1, i2 := strings.Index(listOut, "c0010"), strings.Index(listOut, "c0020"); i1 < 0 || i2 < 0 || i1 > i2 {
		t.Fatalf("list backlog did not print blocked c0010 before c0020:\n%s", listOut)
	}
	stOut, stErr, code := fx.znRun(fx.main, nil, "status")
	if code != 0 {
		t.Fatalf("status: code=%d stderr=%q", code, stErr)
	}
	if i1, i2 := strings.Index(stOut, "c0010"), strings.Index(stOut, "c0020"); i1 < 0 || i2 < 0 || i1 > i2 {
		t.Fatalf("status did not print blocked c0010 before c0020:\n%s", stOut)
	}

	// board JSON model carries blocked reason and blockedQuestion.
	boardPath := filepath.Join(fx.base, "board.html")
	if _, stderr, code := fx.znRun(fx.main, nil, "board", "--out", boardPath); code != 0 {
		t.Fatalf("zn board --out: code=%d stderr=%q", code, stderr)
	}
	htmlBytes, err := os.ReadFile(boardPath)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)<script type="application/json" id="board-data">(.*?)</script>`)
	m := re.FindSubmatch(htmlBytes)
	if m == nil {
		t.Fatal("board HTML missing board-data JSON")
	}
	var payload struct {
		Issues []struct {
			ID              string `json:"id"`
			Column          string `json:"column"`
			Blocked         string `json:"blocked"`
			BlockedQuestion string `json:"blockedQuestion"`
		} `json:"issues"`
		Rafts []struct {
			ID              string `json:"id"`
			Blocked         string `json:"blocked"`
			BlockedQuestion string `json:"blockedQuestion"`
		} `json:"rafts"`
	}
	if err := json.Unmarshal(m[1], &payload); err != nil {
		t.Fatalf("unmarshal board-data: %v", err)
	}
	foundIssue := false
	for _, it := range payload.Issues {
		if it.ID == "c0010" {
			foundIssue = it.Column == "blocked" && it.Blocked == "design-gap" && strings.Contains(it.BlockedQuestion, "Which helper?")
		}
	}
	if !foundIssue {
		t.Fatalf("board-data missing blocked c0010 reason/question: %+v", payload.Issues)
	}
	foundRaft := false
	for _, rt := range payload.Rafts {
		if rt.ID == "R0010" {
			foundRaft = rt.Blocked == "red-gate" && strings.Contains(rt.BlockedQuestion, "Raft stuck?")
		}
	}
	if !foundRaft {
		t.Fatalf("board-data missing blocked R0010 reason/question: %+v", payload.Rafts)
	}

	// raft-plan skips issues listed in a blocked raft.
	rpOut, rpErr, code := fx.znRun(fx.main, nil, "raft-plan")
	if code != 0 {
		t.Fatalf("raft-plan: code=%d stderr=%q", code, rpErr)
	}
	if strings.Contains(rpOut, "c0050") {
		t.Fatalf("raft-plan proposed blocked raft member c0050:\n%s", rpOut)
	}

	// fold refuses issues listed in a blocked raft.
	if _, _, code := fx.znRun(fx.main, nil, "fold", "R0020", "c0050"); code != 1 {
		t.Error("fold accepted issue c0050 from blocked raft R0010")
	}
}
