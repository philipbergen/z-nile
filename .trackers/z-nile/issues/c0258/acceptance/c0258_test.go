package c0258_test

// c0258 acceptance tests (sequestered, strictly black-box over the compiled `zn` binary in throwaway git fixtures).
// Standard library only; one test per checked acceptance criterion (c0665).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtZn   string
	builtDir  string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		_ = os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func znBin(t *testing.T) string {
	t.Helper()
	if override := strings.TrimSpace(os.Getenv("C0258_ZN")); override != "" {
		return override
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "c0258-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		builtDir = dir
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		if znRoot := repoRoot(t); znRoot != "" {
			cmd.Dir = filepath.Join(znRoot, "z-nile", "go")
		}
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, b)
			return
		}
		builtZn = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtZn
}

func repoRoot(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"C0258_TOP", "ZN_ROOT"} {
		if top := strings.TrimSpace(os.Getenv(key)); top != "" {
			return top
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/go/go.mod above %s", wd)
		}
	}
}

func realGitPath() string {
	if p := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); p != "" {
		return p
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(dir)
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand
		}
	}
	return "git"
}

func cleanPath(prepend ...string) string {
	var out []string
	out = append(out, prepend...)
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(dir)
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func plainEnv(base string, pathPrepend []string, extra ...string) []string {
	home := filepath.Join(base, "home")
	_ = os.MkdirAll(home, 0o755)
	env := []string{
		"PATH=" + cleanPath(pathPrepend...),
		"HOME=" + home,
		"TMPDIR=" + base,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=c0258-fixture",
		"GIT_AUTHOR_EMAIL=c0258@example.invalid",
		"GIT_COMMITTER_NAME=c0258-fixture",
		"GIT_COMMITTER_EMAIL=c0258@example.invalid",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_PUBLISH=1",
		"ZN_DISPATCH=",
		"ZN_DISPATCH_DIR=",
		"ZN_PUBLISH_BROKER=",
		"ZN_PUBLISH_TOKEN=",
		"ZN_WORK_PROFILE=",
	}
	over := make(map[string]string, len(extra))
	for _, kv := range extra {
		if k, v, ok := strings.Cut(kv, "="); ok {
			over[k] = v
		}
	}
	out := make([]string, 0, len(env)+len(extra))
	seen := make(map[string]bool, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		seen[k] = true
		if v, ok := over[k]; ok {
			out = append(out, k+"="+v)
		} else {
			out = append(out, kv)
		}
	}
	for _, kv := range extra {
		k, _, _ := strings.Cut(kv, "=")
		if !seen[k] {
			out = append(out, kv)
		}
	}
	return out
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func mustGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	code, out, errOut := runCmd(t, dir, env, realGitPath(), args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d): %s\n%s", args, dir, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

type fixture struct {
	base   string
	origin string
	main   string
	other  string
	env    []string
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func issueDoc(id, title, body string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: slug-%s\nraft: \ndepends_on: []\nidea: new\ndesign: draft\nstatus: new-alpha-beta-gamma\n---\n\n# %s: %s\n\n## Problem\n%s\n", id, title, id, id, title, body)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	env := plainEnv(base, nil)
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	otherDir := filepath.Join(base, "other")

	mustGit(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	mustGit(t, base, env, "init", "-q", "-b", "main", mainDir)
	mustGit(t, mainDir, env, "remote", "add", "origin", origin)

	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile", "lib", "fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 10 alpha-beta-gamma\nraft 10 delta-epsilon-zeta\n")
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), issueDoc("c0001", "Initial title", "Line 1 of initial body.\nLine 2 of initial body.\nLine 3 of initial body.\nLine 4 of initial body."))
	writeFile(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0002", "c0002.md"), issueDoc("c0002", "Peer issue", "Peer body."))
	writeFile(t, filepath.Join(mainDir, "README.md"), "# fixture\n")

	mustGit(t, mainDir, env, "add", "-A")
	mustGit(t, mainDir, env, "commit", "-q", "-m", "seed")
	mustGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	mustGit(t, base, env, "clone", "-q", origin, otherDir)

	return &fixture{base: base, origin: origin, main: mainDir, other: otherDir, env: env}
}

func (f *fixture) makeCapture(t *testing.T, slug, newTitle, newBody string) string {
	t.Helper()
	wt := filepath.Join(f.main, ".worktree", "capture-"+slug)
	mustGit(t, f.main, f.env, "worktree", "add", "-q", "-b", "capture-"+slug, wt, "origin/main")
	if newTitle != "" {
		docPath := filepath.Join(wt, ".trackers", "z-nile", "issues", "c0001", "c0001.md")
		writeFile(t, docPath, issueDoc("c0001", newTitle, newBody))
		mustGit(t, wt, f.env, "add", "-A")
		mustGit(t, wt, f.env, "commit", "-q", "-m", "tracker: update c0001 "+slug)
	}
	return wt
}

func (f *fixture) otherCommit(t *testing.T, relPath, content, msg string) string {
	t.Helper()
	mustGit(t, f.other, f.env, "fetch", "-q", "origin", "main")
	mustGit(t, f.other, f.env, "reset", "-q", "--hard", "origin/main")
	writeFile(t, filepath.Join(f.other, relPath), content)
	mustGit(t, f.other, f.env, "add", "-A")
	mustGit(t, f.other, f.env, "commit", "-q", "-m", msg)
	mustGit(t, f.other, f.env, "push", "-q", "origin", "main")
	return mustGit(t, f.other, f.env, "rev-parse", "HEAD")
}

// makeGitWrapper installs a forwarding stand-in git in a fresh temp bin dir.
// onPushScript is bash executed when git is invoked with subcommand "push".
func (f *fixture) makeGitWrapper(t *testing.T, onPushScript string) string {
	t.Helper()
	binDir := filepath.Join(t.TempDir(), "gitwrap")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realGit := realGitPath()
	script := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
if [[ "${C0258_IN_GITWRAP:-}" == "1" ]]; then
  exit 97
fi
export C0258_IN_GITWRAP=1
REAL_GIT=%q
args=("$@")
sub=""
i=0
while (( i < ${#args[@]} )); do
  a="${args[$i]}"
  case "$a" in
    -C|-c|--git-dir|--work-tree|--namespace) i=$((i+2)); continue ;;
    -*) i=$((i+1)); continue ;;
    *) sub="$a"; break ;;
  esac
done
if [[ "$sub" == "push" ]]; then
%s
fi
exec "$REAL_GIT" "$@"
`, realGit, onPushScript)
	gitPath := filepath.Join(binDir, "git")
	if err := os.WriteFile(gitPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir
}

func makeGateCounter(t *testing.T, body string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	countFile := filepath.Join(dir, "gate.count")
	scriptFile := filepath.Join(dir, "gate.sh")
	script := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
c=0
if [[ -f %q ]]; then c=$(cat %q); fi
c=$((c+1))
echo "$c" > %q
%s
`, countFile, countFile, countFile, body)
	if err := os.WriteFile(scriptFile, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return scriptFile, countFile
}

func readIntFile(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(b)), "%d", &n); err != nil {
		t.Fatalf("parse int in %s (%q): %v", path, string(b), err)
	}
	return n
}

func TestC0258AC1_HelpPrintsUsageAndRunsNothing(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	f := newFixture(t)

	// 1. zn -h and zn --help print full usage with `zn`, never `./zn`, exit 0.
	for _, flag := range []string{"-h", "--help"} {
		code, out, errOut := runCmd(t, f.main, f.env, zn, flag)
		if code != 0 || !strings.Contains(out, "usage: zn <command>") || strings.Contains(out+errOut, "./zn") {
			t.Fatalf("zn %s: exit=%d out=%q err=%q", flag, code, out, errOut)
		}
	}

	// 2. publish/land -h and --help in a capture worktree print usage and run no gate or push.
	wt := f.makeCapture(t, "help-noop", "Should not land", "Body.")
	gateScript, gateCount := makeGateCounter(t, "exit 0")
	beforeOrigin := mustGit(t, f.main, f.env, "rev-parse", "origin/main")
	envWithGate := append(append([]string(nil), f.env...), "PICKMAN_LAND_GATE="+gateScript)
	for _, argv := range [][]string{{"publish", "--help"}, {"publish", "-h"}, {"land", "--help"}, {"land", "-h"}} {
		code, out, errOut := runCmd(t, wt, envWithGate, zn, argv...)
		if code != 0 || !strings.Contains(out, "usage: zn "+argv[0]) {
			t.Fatalf("zn %v: exit=%d out=%q err=%q", argv, code, out, errOut)
		}
	}
	if got := readIntFile(t, gateCount); got != 0 {
		t.Fatalf("help ran the gate %d times", got)
	}
	if afterOrigin := mustGit(t, f.main, f.env, "rev-parse", "origin/main"); afterOrigin != beforeOrigin {
		t.Fatalf("help moved origin/main from %s to %s", beforeOrigin, afterOrigin)
	}

	// 3. new --help creates nothing; approve -h/--help succeeds under ZN_DISPATCH=1 and non-TTY; rework -h, wrap -h/--help, early-switch commands, and outcome -h/--help succeed.
	for _, argv := range [][]string{
		{"new", "--help"},
		{"approve", "--help"},
		{"approve", "-h"},
		{"rework", "-h"},
		{"wrap", "--help"},
		{"wrap", "-h"},
		{"version", "--help"},
		{"version", "-h"},
		{"init", "--help"},
		{"init", "-h"},
		{"install", "--help"},
		{"install", "-h"},
		{"live", "--help"},
		{"live", "-h"},
		{"app", "--help"},
		{"app", "-h"},
		{"outcome", "--help"},
		{"outcome", "-h"},
	} {
		dispEnv := append(append([]string(nil), f.env...), "ZN_DISPATCH=1")
		code, out, errOut := runCmd(t, f.main, dispEnv, zn, argv...)
		if code != 0 || !strings.Contains(strings.ToLower(out), "usage:") {
			t.Fatalf("zn %v under ZN_DISPATCH=1: exit=%d out=%q err=%q", argv, code, out, errOut)
		}
	}

	// 4. zn run -h/--help prints runner usage and exits 0; after -- it is the command's arg.
	for _, flag := range []string{"-h", "--help"} {
		code, out, errOut := runCmd(t, f.main, f.env, zn, "run", flag)
		if code != 0 || !strings.Contains(out, "usage: zn run") {
			t.Fatalf("zn run %s: exit=%d out=%q err=%q", flag, code, out, errOut)
		}
	}
	code, out, errOut := runCmd(t, f.main, f.env, zn, "run", "--time", "10", "--", "echo", "--help")
	if code != 0 || strings.TrimSpace(out) != "--help" {
		t.Fatalf("zn run --time 10 -- echo --help: exit=%d out=%q err=%q", code, out, errOut)
	}

	// 5. -h as -m's value is the commit message, not help.
	code, out, errOut = runCmd(t, wt, envWithGate, zn, "publish", "-m", "-h")
	if code != 0 || !strings.Contains(out, "merged ") {
		t.Fatalf("zn publish -m -h: exit=%d out=%q err=%q", code, out, errOut)
	}
	if subj := mustGit(t, f.main, f.env, "log", "-1", "--format=%s", "origin/main"); subj != "-h" {
		t.Fatalf("expected subject -h on origin/main, got %q", subj)
	}

	// 6. Unknown command still exits 1.
	code, _, _ = runCmd(t, f.main, f.env, zn, "no-such-c0258-cmd", "--help")
	if code != 1 {
		t.Fatalf("unknown command --help: exit=%d want 1", code)
	}

	// 7. Every command in nativeGoCommands has a two-space usage entry in cmd/zn/main.go.
	top := repoRoot(t)
	cmdsRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "cmd", "zn", "commands.go"))
	if err != nil {
		t.Fatal(err)
	}
	mainRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "cmd", "zn", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	cmdRe := regexp.MustCompile(`"([a-z0-9-]+)"`)
	usageRe := regexp.MustCompile("(?s)const usage = `([^`]+)`")
	um := usageRe.FindSubmatch(mainRaw)
	if um == nil {
		t.Fatal("could not locate const usage in z-nile/go/cmd/zn/main.go")
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(um[1]), "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			if fields := strings.Fields(line[2:]); len(fields) > 0 {
				listed[fields[0]] = true
			}
		}
	}
	for _, m := range cmdRe.FindAllStringSubmatch(string(cmdsRaw), -1) {
		if !listed[m[1]] {
			t.Errorf("command %q in nativeGoCommands has no entry in main.go usage", m[1])
		}
	}
}

func TestC0258AC2_LostRaceRegateRules(t *testing.T) {
	t.Parallel()
	zn := znBin(t)

	// Subcase A: tracker-only disjoint race -> 1 gate run, pushes again and succeeds.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "race-tracker", "Tracker race title", "Body A.")
		gateScript, gateCount := makeGateCounter(t, "exit 0")
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
if (( c == 1 )); then
  "$REAL_GIT" -C %q fetch -q origin main
  "$REAL_GIT" -C %q reset -q --hard origin/main
  printf 'updated peer\n' >> %q
  "$REAL_GIT" -C %q add -A
  "$REAL_GIT" -C %q commit -q -m "tracker: peer move"
  "$REAL_GIT" -C %q push -q origin main
  echo "rejected: race" >&2
  exit 1
fi
`, pushCountFile, pushCountFile, pushCountFile, f.other, f.other, filepath.Join(f.other, ".trackers", "z-nile", "issues", "c0002", "c0002.md"), f.other, f.other, f.other))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "merged ") {
			t.Fatalf("tracker-only race: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 1 {
			t.Fatalf("tracker-only race ran gate %d times, want 1", got)
		}
	}

	// Subcase B: non-tracker race -> merges first, regates on merged tree (sees race file), says why, succeeds.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "race-code", "Code race title", "Body B.")
		gateScript, gateCount := makeGateCounter(t, `if (( c == 2 )); then [[ -f race-code.txt ]] || exit 7; fi`)
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
if (( c == 1 )); then
  "$REAL_GIT" -C %q fetch -q origin main
  "$REAL_GIT" -C %q reset -q --hard origin/main
  echo "code" > %q
  "$REAL_GIT" -C %q add -A
  "$REAL_GIT" -C %q commit -q -m "code change"
  "$REAL_GIT" -C %q push -q origin main
  echo "rejected: race" >&2
  exit 1
fi
`, pushCountFile, pushCountFile, pushCountFile, f.other, f.other, filepath.Join(f.other, "race-code.txt"), f.other, f.other, f.other))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "main moved by more than tracker state:") || !strings.Contains(out, "running the gate again") {
			t.Fatalf("code race: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 2 {
			t.Fatalf("code race ran gate %d times, want 2", got)
		}
	}

	// Subcase C: race modifies capture's own file (non-conflicting: title at top vs extra section at bottom separated by 4 unchanged lines) -> regates naming the file.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "race-own", "Own file race title", "Line 1 of initial body.\nLine 2 of initial body.\nLine 3 of initial body.\nLine 4 of initial body.")
		gateScript, gateCount := makeGateCounter(t, "exit 0")
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		otherDoc := filepath.Join(f.other, ".trackers", "z-nile", "issues", "c0001", "c0001.md")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
if (( c == 1 )); then
  "$REAL_GIT" -C %q fetch -q origin main
  "$REAL_GIT" -C %q reset -q --hard origin/main
  printf '\n## Extra\nFrom peer.\n' >> %q
  "$REAL_GIT" -C %q add -A
  "$REAL_GIT" -C %q commit -q -m "tracker: edit c0001"
  "$REAL_GIT" -C %q push -q origin main
  echo "rejected: race" >&2
  exit 1
fi
`, pushCountFile, pushCountFile, pushCountFile, f.other, f.other, otherDoc, f.other, f.other, f.other))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "main changed this capture's") || !strings.Contains(out, "c0001.md") || !strings.Contains(out, "running the gate again") {
			t.Fatalf("own-file race: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 2 {
			t.Fatalf("own-file race ran gate %d times, want 2", got)
		}
	}

	// Subcase D: race lands capture's exact change -> already landed, exit 0, 1 gate run.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "race-already", "Already title", "Same body.")
		gateScript, gateCount := makeGateCounter(t, "exit 0")
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		otherDoc := filepath.Join(f.other, ".trackers", "z-nile", "issues", "c0001", "c0001.md")
		sameContent := issueDoc("c0001", "Already title", "Same body.")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
if (( c == 1 )); then
  "$REAL_GIT" -C %q fetch -q origin main
  "$REAL_GIT" -C %q reset -q --hard origin/main
  cat <<'EOF' > %q
%sEOF
  "$REAL_GIT" -C %q add -A
  "$REAL_GIT" -C %q commit -q -m "tracker: same change"
  "$REAL_GIT" -C %q push -q origin main
  echo "rejected: race" >&2
  exit 1
fi
`, pushCountFile, pushCountFile, pushCountFile, f.other, f.other, otherDoc, sameContent, f.other, f.other, f.other))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "already landed on main:") {
			t.Fatalf("mid-loop already landed: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 1 {
			t.Fatalf("mid-loop already landed ran gate %d times, want 1", got)
		}
	}

	// Subcase E: failing regate pushes nothing and leaves worktree clean.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "race-failgate", "Fail gate title", "Body E.")
		gateScript, gateCount := makeGateCounter(t, `if (( c == 2 )); then exit 1; fi`)
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
if (( c == 1 )); then
  "$REAL_GIT" -C %q fetch -q origin main
  "$REAL_GIT" -C %q reset -q --hard origin/main
  echo "code" > %q
  "$REAL_GIT" -C %q add -A
  "$REAL_GIT" -C %q commit -q -m "code change"
  "$REAL_GIT" -C %q push -q origin main
  echo "rejected: race" >&2
  exit 1
fi
`, pushCountFile, pushCountFile, pushCountFile, f.other, f.other, filepath.Join(f.other, "fail-gate.txt"), f.other, f.other, f.other))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code == 0 || !strings.Contains(out+errOut, "the gate failed: nothing was pushed") {
			t.Fatalf("failing regate: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 2 {
			t.Fatalf("failing regate ran gate %d times, want 2", got)
		}
		if st := mustGit(t, wt, f.env, "status", "--porcelain"); st != "" {
			t.Fatalf("failing regate left dirty tree: %q", st)
		}
	}
}

func TestC0258AC3_RetryBoundAndStopConditions(t *testing.T) {
	t.Parallel()
	zn := znBin(t)

	// Subcase A: failed push while origin/main did not move -> fails immediately.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "unmoved", "Unmoved title", "Body.")
		gateScript, _ := makeGateCounter(t, "exit 0")
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
echo "permission denied" >&2
exit 1
`, pushCountFile, pushCountFile, pushCountFile))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code == 0 || !strings.Contains(out+errOut, "the push failed (origin/main did not move):") {
			t.Fatalf("unmoved push: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, pushCountFile); got != 1 {
			t.Fatalf("unmoved push made %d attempts, want 1", got)
		}
	}

	// Subcase B: broker returns no-answer -> stops immediately without retrying even if main moved.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "broker-noanswer", "Broker title", "Body.")
		gateScript, _ := makeGateCounter(t, "exit 0")
		brokerDir := filepath.Join(t.TempDir(), "broker")
		if err := os.MkdirAll(brokerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var reqCount int
		var mu sync.Mutex
		go func() {
			for ctx.Err() == nil {
				ents, _ := os.ReadDir(brokerDir)
				for _, e := range ents {
					if stem, ok := strings.CutSuffix(e.Name(), ".req"); ok {
						mu.Lock()
						reqCount++
						n := reqCount
						mu.Unlock()
						_ = os.Remove(filepath.Join(brokerDir, e.Name()))
						_, _, _ = runCmd(t, f.other, f.env, realGitPath(), "fetch", "-q", "origin", "main")
						_, _, _ = runCmd(t, f.other, f.env, realGitPath(), "reset", "-q", "--hard", "origin/main")
						_ = os.WriteFile(filepath.Join(f.other, ".trackers", "z-nile", "issues", "c0002", "c0002.md"), []byte(issueDoc("c0002", fmt.Sprintf("Moved %d", n), fmt.Sprintf("During broker %d.", n))), 0o644)
						_, _, _ = runCmd(t, f.other, f.env, realGitPath(), "add", "-A")
						_, _, _ = runCmd(t, f.other, f.env, realGitPath(), "commit", "-q", "-m", fmt.Sprintf("tracker: move %d", n))
						_, _, _ = runCmd(t, f.other, f.env, realGitPath(), "push", "-q", "origin", "main")
						resp, _ := json.Marshal(map[string]any{
							"ok":      false,
							"message": "no answer from the dispatcher's publish broker in 10m0s",
						})
						_ = os.WriteFile(filepath.Join(brokerDir, stem+".res"), resp, 0o600)
					}
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		env := plainEnv(f.base, nil, "PICKMAN_LAND_GATE="+gateScript, "ZN_PUBLISH_BROKER="+brokerDir, "ZN_PUBLISH_TOKEN=tok")
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		cancel()
		if code == 0 || !strings.Contains(out+errOut, "no answer from the dispatcher's publish broker") || !strings.Contains(out+errOut, "run publish again") {
			t.Fatalf("broker no-answer: exit=%d out=%q err=%q", code, out, errOut)
		}
		mu.Lock()
		gotReqs := reqCount
		mu.Unlock()
		if gotReqs != 1 {
			t.Fatalf("broker no-answer retried: %d requests, want 1", gotReqs)
		}
	}

	// Subcase C: 10 consecutive tracker-only races -> 10 pushes, 1 gate run, clean give-up naming last push; rerun lands.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "ten-races", "Ten races title", "Body.")
		gateScript, gateCount := makeGateCounter(t, "exit 0")
		pushCountFile := filepath.Join(t.TempDir(), "push.count")
		wrapDir := f.makeGitWrapper(t, fmt.Sprintf(`
c=0; [[ -f %q ]] && c=$(cat %q); c=$((c+1)); echo "$c" > %q
"$REAL_GIT" -C %q fetch -q origin main
"$REAL_GIT" -C %q reset -q --hard origin/main
printf 'race %%d\n' "$c" >> %q
"$REAL_GIT" -C %q add -A
"$REAL_GIT" -C %q commit -q -m "tracker: race $c"
"$REAL_GIT" -C %q push -q origin main
echo "non-fast-forward attempt $c" >&2
exit 1
`, pushCountFile, pushCountFile, pushCountFile, f.other, f.other, filepath.Join(f.other, ".trackers", "z-nile", "issues", "c0002", "c0002.md"), f.other, f.other, f.other))
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code == 0 || !strings.Contains(out+errOut, "lost the race to main 10 times: run publish again (last push:") || !strings.Contains(out+errOut, "non-fast-forward attempt 10") {
			t.Fatalf("10 races: exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, pushCountFile); got != 10 {
			t.Fatalf("10 races made %d pushes, want 10", got)
		}
		if got := readIntFile(t, gateCount); got != 1 {
			t.Fatalf("10 tracker-only races ran gate %d times, want 1", got)
		}
		if st := mustGit(t, wt, f.env, "status", "--porcelain"); st != "" {
			t.Fatalf("10 races left dirty tree: %q", st)
		}
		// Rerun without wrapper succeeds.
		plainGateEnv := plainEnv(f.base, nil, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut = runCmd(t, wt, plainGateEnv, zn, "publish")
		if code != 0 || !strings.Contains(out, "merged ") {
			t.Fatalf("rerun after 10 races: exit=%d out=%q err=%q", code, out, errOut)
		}
	}
}

func TestC0258AC4_AlreadyLandedAndSilentPush(t *testing.T) {
	t.Parallel()
	zn := znBin(t)

	// Subcase A: silent push (push actually succeeds on origin/main, but exits 1 with an error).
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "silent-push", "Silent push title", "Silent body.")
		gateScript, _ := makeGateCounter(t, "exit 0")
		wrapDir := f.makeGitWrapper(t, `
"$REAL_GIT" "$@"
echo "connection reset after push" >&2
exit 1
`)
		env := plainEnv(f.base, []string{wrapDir}, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "the push reported a failure; origin/main holds the commit") || !strings.Contains(out, "remove this worktree") {
			t.Fatalf("silent push: exit=%d out=%q err=%q", code, out, errOut)
		}
		head := mustGit(t, wt, f.env, "rev-parse", "HEAD")
		originTip := mustGit(t, f.main, f.env, "rev-parse", "origin/main")
		if head != originTip {
			t.Fatalf("silent push worktree HEAD %s != origin/main %s", head, originTip)
		}
	}

	// Subcase B: branch whose own change origin/main already holds -> already landed, exit 0, 0 gates.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "already-unmerged", "Already title", "Already body.")
		f.otherCommit(t, ".trackers/z-nile/issues/c0001/c0001.md", issueDoc("c0001", "Already title", "Already body."), "tracker: landed elsewhere")
		gateScript, gateCount := makeGateCounter(t, "exit 0")
		env := plainEnv(f.base, nil, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "already landed on main: origin/main") || !strings.Contains(out, "remove this worktree") {
			t.Fatalf("already landed (unmerged): exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 0 {
			t.Fatalf("already landed ran gate %d times, want 0", got)
		}
	}

	// Subcase C: branch merged origin/main holding its change (as zn sync does) -> still already landed, exit 0, 0 gates.
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "already-synced", "Synced title", "Synced body.")
		f.otherCommit(t, ".trackers/z-nile/issues/c0001/c0001.md", issueDoc("c0001", "Synced title", "Synced body."), "tracker: landed elsewhere")
		mustGit(t, wt, f.env, "fetch", "-q", "origin", "main")
		mustGit(t, wt, f.env, "merge", "-q", "--no-edit", "origin/main")
		gateScript, gateCount := makeGateCounter(t, "exit 0")
		env := plainEnv(f.base, nil, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code != 0 || !strings.Contains(out, "already landed on main: origin/main") || !strings.Contains(out, "remove this worktree") {
			t.Fatalf("already landed (after merge): exit=%d out=%q err=%q", code, out, errOut)
		}
		if got := readIntFile(t, gateCount); got != 0 {
			t.Fatalf("already landed (after merge) ran gate %d times, want 0", got)
		}
	}

	// Subcase D: empty capture branch with no commits of its own -> still fails "nothing to publish".
	{
		f := newFixture(t)
		wt := f.makeCapture(t, "empty-branch", "", "")
		gateScript, _ := makeGateCounter(t, "exit 0")
		env := plainEnv(f.base, nil, "PICKMAN_LAND_GATE="+gateScript)
		code, out, errOut := runCmd(t, wt, env, zn, "publish")
		if code == 0 || !strings.Contains(out+errOut, "nothing to publish") {
			t.Fatalf("empty branch: exit=%d out=%q err=%q", code, out, errOut)
		}
	}
}

func TestC0258AC5_DocsAndLessonRules(t *testing.T) {
	t.Parallel()
	top := repoRoot(t)

	rulesRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	rules := string(rulesRaw)
	if strings.Contains(rules, "a lost push retries the push, not the gate") {
		t.Errorf("zz-rules/SKILL.md still contains retired rule 'a lost push retries the push, not the gate'")
	}
	// Check Merging a change step 2 anchor phrases (without pinning full prose).
	start := strings.Index(rules, "## Merging a change")
	if start < 0 {
		t.Fatal("zz-rules/SKILL.md missing '## Merging a change'")
	}
	end := strings.Index(rules[start+1:], "\n## ")
	section := rules[start:]
	if end > 0 {
		section = rules[start : start+1+end]
	}
	lowerSection := strings.ToLower(section)
	for _, anchor := range []string{"tracker", "already landed", "-h", "--help"} {
		if !strings.Contains(lowerSection, anchor) {
			t.Errorf("zz-rules Merging a change section missing %q", anchor)
		}
	}
	if !strings.Contains(lowerSection, "ten") && !strings.Contains(lowerSection, "10") {
		t.Errorf("zz-rules Merging a change section missing ten/10 push bound")
	}

	lessonRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "z-idea", "lessons", "confirm-landed-before-removing.md"))
	if err != nil {
		t.Fatal(err)
	}
	lesson := string(lessonRaw)
	lowerLesson := strings.ToLower(lesson)
	if strings.Contains(lowerLesson, "three times") {
		t.Errorf("confirm-landed-before-removing.md still says 'three times'")
	}
	if !strings.Contains(lowerLesson, "ten times") {
		t.Errorf("confirm-landed-before-removing.md missing 'ten times'")
	}
	if !strings.Contains(lowerLesson, "already landed on main") {
		t.Errorf("confirm-landed-before-removing.md missing 'already landed on main'")
	}
}
