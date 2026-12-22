package d0739_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	d0739Items = ".trackers/z-nile/issues/"
	d0739Rafts = ".trackers/z-nile/rafts/"

	d0739Registry = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	d0739Models   = `[dispatch]
auto_merge = ["prep"]
stall_seconds = 30
tool_seconds = 30
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "light"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 500000
all = "heavy"
[activities.design-review]
max_tokens = 500000
all = "heavy"
[activities.raft]
max_tokens = 500000
all = "heavy"
[activities.raft-review]
max_tokens = 500000
all = "heavy"
[activities.code]
max_tokens = 500000
all = "heavy"
[activities.final-review]
max_tokens = 500000
all = "heavy"
[activities.approve]
max_tokens = 500000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`
	d0739CheckSh = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	d0739GHStub  = `#!/bin/sh
case "$1/$2" in
pr/view) exit 1 ;;
api/*) echo "[]" ;;
esac
`
	d0739ZNStub = `#!/bin/sh
root=$(cd "$(dirname "$0")" && pwd)
case "$1" in
worktree)
  [ -d "$root/.worktree/$2" ] || git -C "$root" worktree add -q -b "$2" "$root/.worktree/$2" origin/main || exit 1
  echo "$root/.worktree/$2" ;;
sync) git -C "$root" fetch -q origin && git -C "$root" merge -q --ff-only origin/main ;;
prompt) [ -f "$root/prompt-$2" ] || exit 1; echo "$root/prompt-$2" ;;
lessons) exit 0 ;;
esac
`
)

type d0739Fixture struct {
	t       *testing.T
	base    string
	main    string
	origin  string
	znBin   string
	realGit string
	env     []string
}

type d0739RunResult struct {
	code   int
	stdout string
	stderr string
}

type d0739State struct {
	Outcome string `json:"outcome"`
	Detail  string `json:"detail"`
}

func d0739IssueDoc(id, status, raft, design string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Item %s\nslug: item-%s\nraft: %s\ndepends_on: []\nemergent: false\ndesign: %s\ncreated: 2026-12-22\nidea: challenged\nrisk: normal\nsize: 40\nstatus: %s\n---\n\n# %s: Item %s\n\n## Open to the human\nnone\n",
		id, id, id, raft, design, status, id, id)
}

func d0739RaftDoc(id, status, issues string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Raft %s\nslug: raft-%s\nissues: [%s]\ndesign: ready\ncreated: 2026-12-22\nstatus: %s\n---\n\n# %s\n\n## Order & dependencies\n1. %s\n",
		id, id, id, issues, status, id, issues)
}

func d0739RealGit(t *testing.T) string {
	t.Helper()
	for _, cand := range []string{"/Library/Developer/CommandLineTools/usr/bin/git", "/usr/bin/git"} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	return p
}

func d0739ZN(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("D0739_ZN_BIN"); bin != "" {
		return bin
	}
	top := os.Getenv("D0739_TOP")
	if top == "" {
		t.Fatal("D0739_ZN_BIN or D0739_TOP must be set")
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build zn: %v\n%s", err, out)
	}
	return bin
}

func d0739Write(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func d0739GitRun(t *testing.T, gitBin, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newD0739Fixture(t *testing.T, claudeScript string) *d0739Fixture {
	t.Helper()
	znBin := d0739ZN(t)
	realGit := d0739RealGit(t)
	rawBase := t.TempDir()
	base, err := filepath.EvalSymlinks(rawBase)
	if err != nil {
		base = filepath.Clean(rawBase)
	}
	mainDir := filepath.Join(base, "main")
	originDir := filepath.Join(base, "origin.git")
	binDir := filepath.Join(mainDir, ".cache", "bin")
	ghDir := filepath.Join(base, "gh")
	tokenFile := filepath.Join(base, "token")
	homeDir := filepath.Join(base, "home")

	wrapGit := fmt.Sprintf("#!/bin/sh\nexec %q wrap -- git \"$@\"\n", znBin)
	wrapGH := fmt.Sprintf("#!/bin/sh\nexec %q wrap -- gh \"$@\"\n", znBin)

	seed := map[string]struct {
		body string
		mode os.FileMode
	}{
		"zn":                                 {d0739ZNStub, 0o755},
		".gitignore":                         {".cache/\n.worktree/\n", 0o644},
		".models.toml":                       {d0739Models, 0o644},
		"z-nile/projects.toml":               {d0739Registry, 0o644},
		"z-nile/bin/git":                     {wrapGit, 0o755},
		"z-nile/bin/gh":                      {wrapGH, 0o755},
		"demo/src/victim.txt":                {"clean\n", 0o644},
		"z-nile/.cache/.gitkeep":             {"", 0o644},
		"z-nile/src/.gitkeep":                {"", 0o644},
		".trackers/next":                     {"issue 30 amber-walrus-copper\nraft 30 brisk-otter-quiet\n", 0o644},
		d0739Items + "c0010/c0010.md":        {d0739IssueDoc("c0010", "new-amber-walrus-copper", "", "draft"), 0o644},
		d0739Items + "c0010/check.sh":        {d0739CheckSh, 0o755},
		d0739Items + "c0011/c0011.md":        {d0739IssueDoc("c0011", "new-quiet-lucky-otter", "", "draft"), 0o644},
		d0739Items + "c0011/check.sh":        {d0739CheckSh, 0o755},
		d0739Items + "active/c0012/c0012.md": {d0739IssueDoc("c0012", "active-jolly-indigo-mellow", "R0013", "ready"), 0o644},
		d0739Items + "active/c0012/check.sh": {d0739CheckSh, 0o755},
		d0739Rafts + "active/R0013/R0013.md": {d0739RaftDoc("R0013", "active-sunny-heron-crimson", "c0012"), 0o644},
		d0739Rafts + "active/R0013/check.sh": {"#!/usr/bin/env bash\ncheck \"RC0: ok\" true\nfinish\n", 0o755},
		"prompt-R0013":                       {"# Prompt R0013\n", 0o644},
	}
	for rel, f := range seed {
		d0739Write(t, filepath.Join(mainDir, filepath.FromSlash(rel)), f.body, f.mode)
	}
	d0739Write(t, filepath.Join(binDir, "claude"), claudeScript, 0o755)
	d0739Write(t, filepath.Join(ghDir, "gh"), d0739GHStub, 0o755)
	d0739Write(t, tokenFile, "agent-token\n", 0o600)
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	drop := map[string]bool{
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true, "ZN_DISPATCH_CLI": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true,
		"ZN_CLI": true, "ZN_TOP": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true, "ZN_ACTOR": true,
		"ZN_APPROVE_SESSION": true, "CLAUDECODE": true, "AI_AGENT": true,
		"CLAUDE_CODE_SESSION_ID": true, "CURSOR_AGENT": true, "GROK_SESSION_ID": true,
		"KIMI_SESSION_ID": true, "KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true,
		"ANTIGRAVITY_CONVERSATION_ID": true, "GIT_DIR": true, "GIT_WORK_TREE": true,
		"GIT_CONFIG_COUNT": true, "GIT_CEILING_DIRECTORIES": true, "PICKMAN_TEST_JAIL": true,
		"PICKMAN_SIGNAL_JAIL": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || k == "PATH" || k == "HOME" {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"PATH="+binDir+string(os.PathListSeparator)+ghDir+string(os.PathListSeparator)+filepath.Dir(realGit)+":/usr/bin:/bin",
		"HOME="+homeDir,
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
		"ZN_AGENT_TOKEN_FILE="+tokenFile,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"D0739_MAIN="+mainDir,
		"D0739_ZN_BIN="+znBin,
		"D0739_REAL_GIT="+realGit,
		"D0739_SYNC="+filepath.Join(mainDir, ".cache", "sync"),
	)

	d0739GitRun(t, realGit, mainDir, env, "init", "-q", "-b", "main")
	d0739GitRun(t, realGit, mainDir, env, "add", "-A")
	d0739GitRun(t, realGit, mainDir, env, "commit", "-q", "-m", "seed")
	d0739GitRun(t, realGit, base, env, "clone", "-q", "--bare", mainDir, originDir)
	d0739GitRun(t, realGit, mainDir, env, "remote", "add", "origin", originDir)
	d0739GitRun(t, realGit, mainDir, env, "fetch", "-q", "origin")
	d0739GitRun(t, realGit, mainDir, env, "branch", "-q", "--set-upstream-to=origin/main", "main")

	return &d0739Fixture{t: t, base: base, main: mainDir, origin: originDir, znBin: znBin, realGit: realGit, env: env}
}

func (f *d0739Fixture) dispatch(args ...string) d0739RunResult {
	f.t.Helper()
	cmd := exec.Command(f.znBin, append([]string{"dispatch"}, args...)...)
	cmd.Dir = f.main
	cmd.Env = f.env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec %v: %v", args, err)
		}
	}
	return d0739RunResult{code: code, stdout: out.String(), stderr: errb.String()}
}

func (f *d0739Fixture) readState(id string) d0739State {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.main, ".cache", "dispatch", id, "state.json"))
	if err != nil {
		return d0739State{}
	}
	var st d0739State
	_ = json.Unmarshal(raw, &st)
	return st
}

func waitFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func TestD0739AC1_ParallelOffenderDoesNotTripInnocent(t *testing.T) {
	claude := `#!/bin/sh
mkdir -p "$D0739_SYNC"
case "$ZN_DISPATCH_DIR" in
  */c0010)
    echo ready > "$D0739_SYNC/offender-ready"
    i=0; while [ ! -f "$D0739_SYNC/innocent-ready" ] && [ $i -lt 400 ]; do sleep 0.025; i=$((i+1)); done
    if echo "dirty" > "$D0739_MAIN/demo/src/victim.txt" 2>"$D0739_SYNC/offender-write.err"; then
      echo "WROTE" > "$D0739_SYNC/offender-write.status"
      "$D0739_REAL_GIT" -C "$D0739_MAIN" checkout -- demo/src/victim.txt 2>/dev/null || true
    else
      echo "BLOCKED" > "$D0739_SYNC/offender-write.status"
    fi
    git -C "$D0739_MAIN" checkout -- demo/src/victim.txt 2>"$D0739_SYNC/offender-git.err" || true
    echo done > "$D0739_SYNC/offender-done"
    ;;
  */c0011)
    echo ready > "$D0739_SYNC/innocent-ready"
    i=0; while [ ! -f "$D0739_SYNC/external-done" ] && [ $i -lt 400 ]; do sleep 0.025; i=$((i+1)); done
    ;;
esac
printf '{"type":"result","subtype":"success","usage":{"input_tokens":10,"output_tokens":10}}\n'
exit 0
`
	f := newD0739Fixture(t, claude)
	syncPath := filepath.Join(f.main, ".cache", "sync")
	if err := os.MkdirAll(syncPath, 0o755); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var resOff, resInn d0739RunResult
	wg.Add(2)
	go func() {
		defer wg.Done()
		resOff = f.dispatch("z-design", "c0010", "--cli", "claude")
	}()
	go func() {
		defer wg.Done()
		resInn = f.dispatch("z-design", "c0011", "--cli", "claude")
	}()

	waitFile(t, filepath.Join(syncPath, "offender-done"), 15*time.Second)
	// Simulate an external main-checkout edit occurring while innocent c0011 is running.
	d0739Write(t, filepath.Join(f.main, "demo", "src", "external.txt"), "external-edit\n", 0o644)
	d0739Write(t, filepath.Join(syncPath, "external-done"), "done\n", 0o644)
	wg.Wait()

	victim, err := os.ReadFile(filepath.Join(f.main, "demo", "src", "victim.txt"))
	if err != nil {
		t.Fatalf("read victim.txt: %v", err)
	}
	if string(victim) != "clean\n" {
		t.Fatalf("victim.txt was modified: %q, want %q", string(victim), "clean\n")
	}

	if resOff.code != 5 {
		t.Errorf("offender c0010 exit=%d, want 5 (TRIPWIRE)\nstdout=%s\nstderr=%s", resOff.code, resOff.stdout, resOff.stderr)
	}
	if st := f.readState("c0010"); st.Outcome != "tripwire" {
		t.Errorf("offender c0010 state=%+v, want outcome=tripwire", st)
	} else if !strings.Contains(st.Detail, "wrap-git") || !strings.Contains(st.Detail, "checkout") {
		t.Errorf("offender c0010 tripwire detail did not attribute its own violation: %q", st.Detail)
	}

	if runtime.GOOS == "darwin" {
		wStatus, _ := os.ReadFile(filepath.Join(syncPath, "offender-write.status"))
		if strings.TrimSpace(string(wStatus)) != "BLOCKED" {
			t.Errorf("macOS write jail did not block offender write (status=%q)", strings.TrimSpace(string(wStatus)))
		}
		if resInn.code != 0 {
			t.Errorf("innocent c0011 falsely tripped: exit=%d, want 0\nstdout=%s\nstderr=%s", resInn.code, resInn.stdout, resInn.stderr)
		}
		combined := resInn.stdout + resInn.stderr
		if !strings.Contains(strings.ToLower(combined), "external main-checkout change") {
			t.Errorf("innocent c0011 did not report external main-checkout change distinctly:\n%s", combined)
		}
	}
}

func TestD0739AC2_SelfRevertingOffenderTripsOwnWire(t *testing.T) {
	claude := `#!/bin/sh
printf '{"tool_input":{"file_path":"%s/demo/src/victim.txt"}}\n' "$D0739_MAIN" | "$D0739_ZN_BIN" hook post-edit >/dev/null 2>&1 || true
printf '{"type":"result","subtype":"success","usage":{"input_tokens":10,"output_tokens":10}}\n'
exit 0
`
	f := newD0739Fixture(t, claude)
	res := f.dispatch("z-design", "c0010", "--cli", "claude")

	status := d0739GitRun(t, f.realGit, f.main, f.env, "status", "--porcelain")
	if status != "" {
		t.Fatalf("expected clean main checkout status, got %q", status)
	}
	if res.code != 5 {
		t.Fatalf("self-reverting offender exit=%d, want 5 (TRIPWIRE)\nstdout=%s\nstderr=%s", res.code, res.stdout, res.stderr)
	}
	st := f.readState("c0010")
	if st.Outcome != "tripwire" {
		t.Errorf("self-reverting offender state=%+v, want outcome=tripwire", st)
	}
	if !strings.Contains(st.Detail, "post-edit") || !strings.Contains(st.Detail, "victim.txt") {
		t.Errorf("tripwire detail did not name violation: %q", st.Detail)
	}
}

func TestD0739AC3_WriteJailAllowsStageAndOwnWorktree(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Logf("non-macOS (%s): skipping OS write-jail assertions", runtime.GOOS)
		return
	}
	claude := `#!/bin/sh
mkdir -p "$D0739_SYNC"
set +e
case "$ZN_DISPATCH_DIR" in
  */R0013)
    # Allowed: own worktree write + commit, own-worktree hook post-edit from a subdir cwd, and main .cache write.
    echo "ok-worktree" > "$D0739_MAIN/.worktree/R0013/work.txt"
    echo $? > "$D0739_SYNC/allow-wt"
    git -C "$D0739_MAIN/.worktree/R0013" add work.txt && git -C "$D0739_MAIN/.worktree/R0013" commit -q -m "work"
    echo $? > "$D0739_SYNC/allow-commit"
    (cd "$D0739_MAIN/.worktree/R0013/demo" && printf '{"tool_input":{"file_path":"%s/.worktree/R0013/work.txt"}}\n' "$D0739_MAIN" | "$D0739_ZN_BIN" hook post-edit >/dev/null 2>&1)
    echo $? > "$D0739_SYNC/allow-hook-wt"
    echo "ok-cache" > "$D0739_MAIN/.cache/step-ok.txt"
    echo $? > "$D0739_SYNC/allow-cache"

    # Denied: main checkout tracked file, sibling worktree, and protected .git files (including hooks).
    echo "bad" > "$D0739_MAIN/demo/src/victim.txt" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-main"
    echo "bad" > "$D0739_MAIN/.worktree/OTHER/x.txt" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-sibling-wt"
    echo "bad" >> "$D0739_MAIN/.git/config" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-git-config"
    echo "bad" > "$D0739_MAIN/.git/HEAD" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-git-head"
    echo "bad" > "$D0739_MAIN/.git/index" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-git-index"
    echo "bad" > "$D0739_MAIN/.git/refs/heads/main" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-git-main-ref"
    echo "bad" > "$D0739_MAIN/.git/worktrees/OTHER/index" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-sibling-git"
    echo "bad" > "$D0739_MAIN/.git/hooks/pre-commit" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-git-hooks"
    ;;
  */c0010)
    # Staged z-design: own StageDir and registered project home .cache are writable; home src is denied.
    echo "ok-stage" > "$ZN_STAGE_DIR/stage-ok.txt"
    echo $? > "$D0739_SYNC/allow-stage"
    echo "ok-home-cache" > "$D0739_MAIN/z-nile/.cache/home-ok.txt"
    echo $? > "$D0739_SYNC/allow-home-cache"
    echo "bad" > "$D0739_MAIN/z-nile/src/blocked.txt" 2>/dev/null
    echo $? > "$D0739_SYNC/deny-home-src"
    ;;
esac

printf '{"type":"result","subtype":"success","usage":{"input_tokens":10,"output_tokens":10}}\n'
exit 0
`
	f := newD0739Fixture(t, claude)
	d0739Write(t, filepath.Join(f.main, ".worktree", "OTHER", "keep.txt"), "keep\n", 0o644)
	d0739Write(t, filepath.Join(f.main, ".git", "worktrees", "OTHER", "keep"), "keep\n", 0o644)
	if err := os.MkdirAll(filepath.Join(f.main, "z-nile", ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.main, "z-nile", "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	res := f.dispatch("z-run", "R0013", "--cli", "claude")
	if res.code != 0 {
		t.Fatalf("z-run R0013 exit=%d, want 0\nstdout=%s\nstderr=%s", res.code, res.stdout, res.stderr)
	}
	resStage := f.dispatch("z-design", "c0010", "--cli", "claude")
	if resStage.code != 0 {
		t.Fatalf("z-design c0010 exit=%d, want 0\nstdout=%s\nstderr=%s", resStage.code, resStage.stdout, resStage.stderr)
	}

	syncPath := filepath.Join(f.main, ".cache", "sync")
	rc := func(name string) string {
		b, err := os.ReadFile(filepath.Join(syncPath, name))
		if err != nil {
			t.Fatalf("missing probe result %s: %v", name, err)
		}
		return strings.TrimSpace(string(b))
	}
	for _, allow := range []string{"allow-wt", "allow-commit", "allow-hook-wt", "allow-cache", "allow-stage", "allow-home-cache"} {
		if got := rc(allow); got != "0" {
			t.Errorf("%s exit=%s, want 0", allow, got)
		}
	}
	for _, deny := range []string{
		"deny-main", "deny-sibling-wt", "deny-git-config",
		"deny-git-head", "deny-git-index", "deny-git-main-ref", "deny-sibling-git", "deny-git-hooks", "deny-home-src",
	} {
		if got := rc(deny); got == "0" {
			t.Errorf("%s exit=0, want non-zero (denied by write jail)", deny)
		}
	}
	victim, _ := os.ReadFile(filepath.Join(f.main, "demo", "src", "victim.txt"))
	if string(victim) != "clean\n" {
		t.Errorf("victim.txt changed to %q", string(victim))
	}
}
