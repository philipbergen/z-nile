// The golden-file proof of c0594: every command the Go port takes over runs on a fixture under .cache/ and must print,
// exit and leave behind what the Luau original did. The goldens under testdata/port were captured once from the Luau
// original (ZN_PORT_CAPTURE); a capture never overwrites one. This file is black-box and standard library only, so the
// same bytes run in the ticket's acceptance folder and in z-nile/go/internal/porttest, where `go test ./...` runs it.
//
//	ZN_PORT_BIN      the zn binary under test (default: built once from this module)
//	ZN_PORT_GOLDEN   the goldens' folder (default: testdata/port)
//	ZN_PORT_KEEP     leaves a failed case's fixture in .cache/port
//	ZN_PORT_CAPTURE  a checkout whose Luau engine writes the goldens that are missing, instead of comparing
package porttest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// portHome is the z-nile home this module lies in: the folder whose go/ it is. Fixtures, the binary and the files a
// fixture copies come from there and nowhere above it, so a copy of the home (AC7 of c0524: go/ with the home's files
// beside it, under the checkout's .cache) runs whole inside the copy.
func portHome(t testing.TB) string {
	t.Helper()
	// affected: z-nile/lib, z-nile/bin, z-nile/vendor, z-nile/templates
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	for d := dir; d != "/" && d != "."; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go", "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(d, "go", "cmd", "zn")); err == nil {
				return d
			}
		}
	}
	t.Fatalf("no z-nile home above %s", dir)
	return ""
}

// portTop is the checkout this file lies in (TestPortBothForms alone: it runs both forms on the checkout itself).
func portTop(t testing.TB) string {
	t.Helper()
	// affected: z-nile/lib, z-nile/bin, z-nile/vendor, z-nile/templates
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	for d := dir; d != "/" && d != "."; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "projects.toml")); err == nil {
			if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
				return d
			}
		}
	}
	t.Fatalf("no checkout above %s", dir)
	return ""
}

var (
	portBuild    sync.Once
	portBuilt    string
	portBuildErr error

	portTplOnce sync.Once
	portTplDir  string
	portTplErr  error
)

// portBin is the zn binary under test, built from the home's go/ into its .cache.
func portBin(t testing.TB, home string) string {
	t.Helper()
	if b := os.Getenv("ZN_PORT_BIN"); b != "" {
		return b
	}
	portBuild.Do(func() {
		out := filepath.Join(home, ".cache", "port", fmt.Sprintf("zn-%d", os.Getpid()))
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(home, "go")
		msg, err := cmd.CombinedOutput()
		portBuilt = out
		if err != nil {
			portBuildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, msg)
		}
	})
	if portBuildErr != nil {
		t.Fatal(portBuildErr)
	}
	return portBuilt
}

// TestMain removes the binary portBin built and the once-built fixture template.
func TestMain(m *testing.M) {
	code := m.Run()
	if portBuilt != "" {
		_ = os.Remove(portBuilt)
	}
	if portTplDir != "" {
		for i := 0; i < 20 && os.RemoveAll(portTplDir) != nil; i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	os.Exit(code)
}

// fx is one fixture: a bare origin, a main checkout and a second clone, all under <z-nile home>/.cache/port/<case>.
type fx struct {
	t      *testing.T
	top    string // the real z-nile home (portHome), or the checkout for TestPortBothForms
	base   string // the fixture's folder
	main   string // the fixture's main checkout
	origin string
	other  string
	bin    string // the Go binary under test
	luau   string // the checkout whose Luau engine runs instead ("" when the Go binary does)
	lune   bool   // the Go form may start lune here (the command's job is to start it)
	fake   string // the fake CLIs' folder: modes, script.sh, log
	out    bytes.Buffer
}

const portStub = `#!/bin/sh
# the fixture's zn: the Go binary ZN_PORT_GO (c0524: the Luau engine is gone)
top=$(cd "$(dirname "$0")" && pwd -P)
here=$(pwd -P)
case "$here/" in "$top"/*) rel=${here#"$top"}; rel=${rel#/} ;; *) rel= ;; esac
export ZN_TOP="$top" ZN_CWD="$rel"
exec "$ZN_PORT_GO" "$@"
`

const portRegistry = `retired = []

[[project]]
name = "z-nile"
root = ".trackers/z-nile"

[[project]]
name = "demo"
root = ".trackers/demo"
`

const portModels = `[dispatch]
auto_merge = ["prep"]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[clis.grok]
light = { model = "grok-light", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "light"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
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

// portFake is the fake model CLI: it acts as <fakes>/mode says and runs <fakes>/script.sh as the step.
const portFake = `#!/bin/sh
if [ "$1" = models ]; then exit 0; fi
mode=ok; [ -f "$FAKE_DIR/mode" ] && mode=$(cat "$FAKE_DIR/mode")
name=$(basename "$0")
{ echo "cli=$name mode=$mode cwd=$(pwd -P)"; echo "dir=${ZN_DISPATCH_DIR:-} zncli=${ZN_CLI:-} dispatch=${ZN_DISPATCH:-} headless=${ZN_HEADLESS:-}"
echo "token=${GH_TOKEN:-}/${GITHUB_TOKEN:-} ghdir=${GH_CONFIG_DIR:-} ssh=${SSH_AUTH_SOCK-unset} actor=${ZN_ACTOR:-}"
echo "session=${CLAUDE_CODE_SESSION_ID:-} path0=$(p=$PATH; case "${p%%:*}" in (*/decoy) p=${p#*:} ;; esac; echo "${p%%:*}")"; for a in "$@"; do printf 'arg=%s\n' "$a"; done; } >> "$FAKE_DIR/log"
ok() { echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100,"cache_creation_input_tokens":20,"cache_read_input_tokens":5000,"output_tokens":3},"content":[{"type":"text","text":"ok"}]}}'
echo '{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m":{"inputTokens":100,"cacheCreationInputTokens":20,"cacheReadInputTokens":5000,"outputTokens":3}}}'; }
case "$mode" in
ok) ok ;;
fail) echo boom >&2; exit 1 ;;
quota) echo '{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","resetsAt":1}}'; sleep 20 ;;
cap) echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":20000,"output_tokens":1}}}'; sleep 20 ;;
script) bash "$FAKE_DIR/script.sh" >> "$FAKE_DIR/log" 2>&1; echo "script=$?" >> "$FAKE_DIR/log"; ok ;;
prose) n=1; while [ -f "$FAKE_DIR/said-$n" ]; do n=$((n+1)); done; : > "$FAKE_DIR/said-$n"; cat "$FAKE_DIR/prose-$n" ;;
esac
`

const portGh = `#!/bin/sh
# GitHub for one pull request, 7, of the branch $FAKE_DIR/branch names, on the fixture's bare origin
echo "gh $*" >> "$FAKE_DIR/log"
o="$FAKE_DIR/../origin.git"
if [ "$1" = api ]; then echo "[]"; exit 0; fi
[ "$1" = pr ] && [ -f "$FAKE_DIR/branch" ] || exit 1
head=$(git -C "$o" rev-parse -q --verify "refs/pull/7/head") || exit 1
case "$2/$3" in view/7|view/"$(cat "$FAKE_DIR/branch")"|merge/7) ;; *) exit 1 ;; esac
case "$2" in
view)
  state=OPEN; oid=null
  if [ -f "$FAKE_DIR/merged" ]; then state=MERGED; oid="{\"oid\":\"$(cat "$FAKE_DIR/merged")\"}"; fi
  shown=$head; [ -f "$FAKE_DIR/shown" ] && shown=$(cat "$FAKE_DIR/shown")
  can=MERGEABLE; git -C "$o" merge-tree --write-tree refs/heads/main "$head" >/dev/null || can=CONFLICTING
  text="{\"number\":7,\"state\":\"$state\",\"isDraft\":false,\"mergeable\":\"$can\",\"headRefOid\":\"$shown\",\"headRefName\":\"$(cat "$FAKE_DIR/branch")\",\"mergeCommit\":$oid,\"statusCheckRollup\":[{\"conclusion\":\"SUCCESS\"}]}"
  echo "$text" ;;
merge)
  main=$(git -C "$o" rev-parse refs/heads/main)
  tree=$(git -C "$o" merge-tree --write-tree refs/heads/main "$head") || exit 1
  new=$(git -C "$o" commit-tree "$tree" -p "$main" -m "tracker: squashed 7") || exit 1
  git -C "$o" update-ref refs/heads/main "$new" "$main" || exit 1
  echo "$new" > "$FAKE_DIR/merged"; echo "merged 7" ;;
esac
`

// portDoc is an issue's document; extra lines go in its frontmatter.
func portDoc(id, title, slug, status, design string, extra ...string) string {
	kind := map[byte]string{'f': "feature", 'd': "defect", 'c': "chore"}[id[0]]
	front := []string{"---", "id: " + id, "type: " + kind, "title: " + title, "slug: " + slug, "raft: ", "depends_on: []",
		"emergent: false", "design: " + design, "created: 2026-01-02", "idea: challenged", "risk: normal", "size: 40"}
	front = append(front, extra...)
	front = append(front, "status: "+status, "---", "")
	return strings.Join(front, "\n") + "\n# " + id + ": " + title + `

## Problem
- The ` + slug + ` is missing.

## Non-goals
- None.

## Solution
- Add the ` + slug + `.

## Design
One small change in ` + "`z-nile/lib/x.sh`" + `.

### Touched modules
- ` + "`z-nile/lib/x.sh`" + `

## Regression guard
Overrides: none

## Test plan
- acceptance/ok.spec.luau :: holds -> AC1
Mutants: mutants.md

## Acceptance criteria

### Checked
- AC1: it holds

### Judged
none

### Observed
none

## Open to the human
none
`
}

const portCheck = "#!/usr/bin/env bash\ncheck \"AC1: it holds\" true\nfinish\n"

// portRaftDoc is a raft's document.
func portRaftDoc(id, title, slug, status, issues string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: " + title + "\nslug: " + slug + "\nissues: [" + issues + "]\ndesign: ready\ncreated: 2026-01-03\nstatus: " + status +
		"\n---\n\n# " + id + ": " + title + "\n\n## Theme\nOne theme.\n\n## Order & dependencies\n1. " + issues + "\n"
}

const (
	portItems = ".trackers/z-nile/issues/"
	portRafts = ".trackers/z-nile/rafts/"
)

// portSeed is every fixture's first commit.
func portSeed() map[string]string {
	return map[string]string{
		"zn":                              portStub,
		".gitignore":                      ".cache/\n.worktree/\n",
		".models.toml":                    portModels,
		"z-nile/projects.toml":            portRegistry,
		"z-nile/check.sh":                 "#!/usr/bin/env bash\necho \"gate $*\"\necho \"gate $*\" >> \"$FAKE_DIR/log\"\n[ ! -f \"$FAKE_DIR/gate-red\" ] || { cat \"$FAKE_DIR/gate-red\"; exit 1; }\n",
		"z-nile/templates/issue/doc.md":   "---\nid: {{ID}}\n---\n\n# {{ID}}\n\n## Problem\n<!-- the problem -->\n",
		"z-nile/templates/issue/check.sh": portCheck,
		"z-nile/templates/raft/doc.md":    "---\nid: {{ID}}\n---\n\n# {{ID}}\n\n## Theme\n<!-- the theme -->\n",
		"z-nile/templates/raft/check.sh":  "#!/usr/bin/env bash\ncheck \"RC0: the layers pass\" true\nfinish\n",
		"z-nile/templates/prompt.md":      "Deliver {{RAFT_ID}}.\n",
		"z-nile/lib/x.sh":                 "# x\n",
		"z-nile/skills/z-work/SKILL.md":   "---\nname: z-work\n---\n# Work\nDo the work.\n",
		"z-nile/tests/a.spec.luau":        "--!strict\n",
		"z-nile/tests/a.watch.txt":        "z-nile/lib/x.sh\nz-nile/tests/a.spec.luau\n",
		"z-nile/tests/acceptance/c0049/spec-isolation.spec.luau": "--!strict\n",
		"z-nile/tests/acceptance/c0049/watch.txt":                "z-nile/projects.toml\nz-nile/tests/acceptance/c0049/spec-isolation.spec.luau\n",
		"demo/src/m.luau":                           "--!strict\nreturn 1\n",
		"demo/tests/m.spec.luau":                    "--!strict\n",
		"demo/tests/m.watch.txt":                    "demo/src/m.luau\ndemo/tests/m.spec.luau\n",
		".trackers/demo/issues/.gitkeep":            "",
		".trackers/demo/rafts/.gitkeep":             "",
		".trackers/next":                            "issue 20 amber-walrus-copper\nraft 20 brisk-otter-quiet\n",
		".trackers/z-nile/tributaries.toml":         "[[tributary]]\nname = \"stream\"\npurpose = \"The first stream.\"\n",
		portItems + "c0010/c0010.md":                portDoc("c0010", "First chore", "first-chore", "new-amber-walrus-copper", "draft", "tributary: stream"),
		portItems + "c0010/check.sh":                portCheck,
		portItems + "c0011/c0011.md":                portDoc("c0011", "Second chore", "second-chore", "prepared-quiet-lucky-otter", "ready", "tributary: stream"),
		portItems + "c0011/check.sh":                portCheck,
		portItems + "c0011/acceptance/ok.spec.luau": "--!strict\n",
		portItems + "d0012/d0012.md":                strings.Replace(portDoc("d0012", "Third defect", "third-defect", "prepared-jolly-indigo-mellow", "ready"), "depends_on: []", "depends_on: [c0011]", 1),
		portItems + "d0012/check.sh":                portCheck,
		portItems + "done/f0005/f0005.md":           portDoc("f0005", "Old feature", "old-feature", "active-sunny-heron-crimson", "ready"),
		portItems + "done/f0005/check.sh":           portCheck,
		portItems + "done/f0005/spend.md":           "date\tphase\ttokens\tmodel\tminutes\tnote\n2026-01-05\tbuild\t1200\tclaude-heavy-high\t7\tbuilt\n",
	}
}

// git runs git in dir, which must lie in the fixture, and returns its trimmed output.
func (f *fx) git(dir string, args ...string) string {
	f.t.Helper()
	f.inside(dir)
	cmd := exec.Command(portGit(f.t), args...)
	cmd.Dir = dir
	cmd.Env = f.env(nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %s in %s: %v\n%s%s", strings.Join(args, " "), dir, err, stdout.String(), stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}

const portMaxXcrunShimBytes = 1048576

var (
	portDarwinGitOnce  sync.Once
	portDarwinGit      string
	portDarwinGitCands = []string{
		"/Library/Developer/CommandLineTools/usr/bin/git",
		"/Applications/Xcode.app/Contents/Developer/usr/bin/git",
	}
)

// portIsXcrunGitShim reports whether path is an executable regular file of 1..1048576 bytes containing Apple's xcrun shim markers.
func portIsXcrunGitShim(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return false
	}
	sz := st.Size()
	if sz < 1 || sz > portMaxXcrunShimBytes {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) < 1 || len(raw) > portMaxXcrunShimBytes {
		return false
	}
	return bytes.Contains(raw, []byte("libxcselect.dylib")) ||
		bytes.Contains(raw, []byte("com.apple.dt.xcode_select.tool-shim"))
}

func portIsRealNonShimGit(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return false
	}
	return !portIsXcrunGitShim(path)
}

func portRealDarwinGit() string {
	portDarwinGitOnce.Do(func() {
		if runtime.GOOS != "darwin" || !portIsXcrunGitShim("/usr/bin/git") {
			return
		}
		for _, cand := range portDarwinGitCands {
			if portIsRealNonShimGit(cand) {
				portDarwinGit = cand
				return
			}
		}
	})
	return portDarwinGit
}

func portNormPathDir(seg string) string {
	if seg == "" {
		return ""
	}
	trimmed := strings.TrimRight(seg, "/")
	if trimmed == "" {
		return "/"
	}
	return trimmed
}

func portPreferRealGit(gitPath string) string {
	if runtime.GOOS != "darwin" || filepath.Clean(gitPath) != "/usr/bin/git" {
		return gitPath
	}
	if real := portRealDarwinGit(); real != "" {
		return real
	}
	return gitPath
}

func portPreferRealGitPath(pathEnv string) string {
	if runtime.GOOS != "darwin" || pathEnv == "" {
		return pathEnv
	}
	real := portRealDarwinGit()
	if real == "" {
		return pathEnv
	}
	sep := string(os.PathListSeparator)
	segs := strings.Split(pathEnv, sep)
	usrNorm := portNormPathDir("/usr/bin")
	usrIdx := -1
	for i, seg := range segs {
		if portNormPathDir(seg) == usrNorm {
			usrIdx = i
			break
		}
	}
	if usrIdx < 0 {
		return pathEnv
	}
	for _, cand := range portDarwinGitCands {
		cdir := portNormPathDir(filepath.Dir(cand))
		for i := 0; i < usrIdx; i++ {
			if portNormPathDir(segs[i]) == cdir && portIsRealNonShimGit(cand) {
				return pathEnv
			}
		}
	}
	chosenDir := filepath.Dir(real)
	chosenNorm := portNormPathDir(chosenDir)
	out := make([]string, 0, len(segs)+1)
	for i, seg := range segs {
		switch {
		case i == usrIdx:
			out = append(out, chosenDir, seg)
		case i > usrIdx:
			if portNormPathDir(seg) != chosenNorm {
				out = append(out, seg)
			}
		default:
			out = append(out, seg)
		}
	}
	return strings.Join(out, sep)
}

// portPath is PATH without the dispatcher's z-nile/bin wrappers, which refuse a fixture's push to its own main (the
// same rule as internal/gittest: the real git runs only in folders inside checked).
func portPath() []string {
	out := []string{}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p != "" && !strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			out = append(out, p)
		}
	}
	rewritten := portPreferRealGitPath(strings.Join(out, string(os.PathListSeparator)))
	if rewritten == "" {
		return out
	}
	return filepath.SplitList(rewritten)
}

func portGitPath() (string, error) {
	for _, p := range portPath() {
		file := filepath.Join(p, "git")
		if st, err := os.Stat(file); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return portPreferRealGit(file), nil
		}
	}
	return "", errors.New("no git on PATH")
}

// portGit is the first git on portPath.
func portGit(t testing.TB) string {
	t.Helper()
	g, err := portGitPath()
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// inside stops a case whose path has left the fixture: nothing here may touch the real repository.
func (f *fx) inside(path string) {
	f.t.Helper()
	root := filepath.Join(f.top, ".cache", "port") + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(path)+string(os.PathSeparator), root) || strings.Contains(path, "..") {
		f.t.Fatalf("%s is outside %s", path, root)
	}
}

// write puts text in a file of the fixture ("" for a folder's path that ends in "/" is not special: parents are made).
func (f *fx) write(path, text string) {
	f.t.Helper()
	f.inside(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if strings.HasPrefix(text, "#!") {
		mode = 0o755
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		f.t.Fatal(err)
	}
}

// seed writes files into the main checkout, commits and pushes them.
func (f *fx) seed(files map[string]string) {
	f.t.Helper()
	for p, text := range files {
		f.write(filepath.Join(f.main, p), text)
	}
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-q", "--allow-empty", "-m", "seed more")
	f.git(f.main, "push", "-q", "origin", "main")
}

// elsewhere commits files on origin's main from the second clone.
func (f *fx) elsewhere(files map[string]string) {
	f.t.Helper()
	f.git(f.other, "pull", "-q", "--ff-only")
	for p, text := range files {
		f.write(filepath.Join(f.other, p), text)
	}
	f.git(f.other, "add", "-A")
	f.git(f.other, "commit", "-q", "-m", "main moves on")
	f.git(f.other, "push", "-q", "origin", "HEAD:main")
}

// worktree makes .worktree/<name> on a branch of that name.
func (f *fx) worktree(name string) string {
	f.t.Helper()
	dir := filepath.Join(f.main, ".worktree", name)
	f.git(f.main, "worktree", "add", "-q", "-b", name, dir, "origin/main")
	return dir
}

// portFence are the configuration entries the repository's fence hands to every git below it.
var portFence = regexp.MustCompile(`^GIT_CONFIG_(COUNT|KEY_\d+|VALUE_\d+)$`)

var portPass = []string{"LANG", "TMPDIR", "USER", "LOGNAME", "TERM"}

// env is a command's whole environment: nothing of the session but the names above and the repository guards' own.
func (f *fx) env(extra []string) []string {
	out := []string{}
	fenced := os.Getenv("PICKMAN_FENCE_HOOKS") != "" // z-nile/lib/fence.sh: its hooks refuse a ref update outside .cache
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		keep := strings.HasPrefix(name, "PICKMAN_FENCE_") || fenced && portFence.MatchString(name)
		for _, p := range portPass {
			keep = keep || name == p
		}
		if keep {
			out = append(out, kv)
		}
	}
	rokit := os.Getenv("ROKIT_ROOT")
	if home, err := os.UserHomeDir(); rokit == "" && err == nil {
		rokit = filepath.Join(home, ".rokit")
	}
	path := []string{filepath.Join(f.base, "bin")}
	if f.luau == "" && !f.lune {
		path = append([]string{filepath.Join(f.base, "decoy")}, path...)
	}
	path = append(path, portPath()...)
	home := filepath.Join(f.base, "home")
	ceiling := filepath.Join(f.top, ".cache", "port")
	if was := os.Getenv("GIT_CEILING_DIRECTORIES"); was != "" {
		ceiling = was + ":" + ceiling
	}
	out = append(out, "PATH="+strings.Join(path, ":"), "HOME="+home, "XDG_CONFIG_HOME="+home+"/.config", "ZN_CACHE="+home+"/.cache",
		"ROKIT_ROOT="+rokit, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+ceiling, "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=port", "GIT_AUTHOR_EMAIL=port@example.invalid", "GIT_COMMITTER_NAME=port", "GIT_COMMITTER_EMAIL=port@example.invalid",
		"ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "FAKE_DIR="+f.fake, "ZN_AGENT_TOKEN_FILE="+filepath.Join(f.base, "token"),
		"ZN_PORT_GO="+f.bin, "ZN_PORT_LUAU="+f.luau, "ZN_PORT_LUNE="+portLune(f.t, f.luau != "" || f.lune))
	return append(out, extra...)
}

func portLune(t testing.TB, need bool) string {
	if !need {
		return ""
	}
	p, err := exec.LookPath("lune")
	if err != nil {
		t.Skip("no lune on PATH: the Luau original, or a command that starts lune, cannot run here")
	}
	return p
}

// step is one command of a case.
type step struct {
	in    string // the folder it runs in, relative to the fixture's main checkout
	env   []string
	stdin string
	cpu   int  // a hard CPU limit in seconds, when above 0
	tty   bool // at a terminal where every question is answered y (script(1), as the Luau approve specs do)
	args  []string
}

// scripts are the commands zn never had in Luau: each ran as its own Lune script.
var scripts = map[string]bool{"affected": true, "roots": true, "local-limit": true, "reach-check": true, "watch-check": true,
	"watch-trace": true, "vacuous-exempt": true, "guard-bash": true, "specs": true,
	"settings": true, "proof-cache": true, "static-cache": true}

// zn runs one command and adds its command line, exit code and output to the record.
func (f *fx) zn(s step) int {
	f.t.Helper()
	dir := filepath.Join(f.main, s.in)
	f.inside(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	name, args := filepath.Join(dir, "zn"), s.args
	if _, err := os.Stat(name); err != nil {
		name = filepath.Join(f.main, "zn")
	}
	if scripts[s.args[0]] {
		if f.luau != "" {
			engine := f.luau
			if s.args[0] == "vacuous-exempt" { // it reads the checkout it lies in
				engine = f.main
			}
			name = portLune(f.t, true)
			args = append([]string{"run", filepath.Join(engine, "z-nile", s.args[0]), "--"}, s.args[1:]...)
		} else {
			name = f.bin
		}
	}
	if s.tty {
		line := name
		for _, a := range args {
			line += " '" + a + "'"
		}
		// an answer a second until the command ends: a question drops what was typed before it was asked
		form := "script -q /dev/null sh -c \"$PORT_LINE\""
		if runtime.GOOS != "darwin" {
			form = "script -q -c \"$PORT_LINE\" /dev/null"
		}
		s.env = append(s.env, "PORT_LINE=stty -echo; "+line+`; echo "zn-exit=$?"`)
		name, args = "sh", []string{"-c", "(n=0; while [ $n -lt 100 ]; do sleep 1; printf 'y\\n' || exit 0; n=$((n+1)); done) | " + form}
	}
	if s.cpu > 0 {
		// a lower hard limit inherited (AC7 of c0524 runs the suite under 360 s) is kept: the step's limit cannot rise above it
		name, args = "sh", append([]string{"-c", fmt.Sprintf("{ ulimit -t %d || ulimit -t \"$(ulimit -Ht)\"; } 2>/dev/null && exec \"$@\"", s.cpu), "sh", name}, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, f.env(s.env)
	cmd.Stdin = strings.NewReader(s.stdin)
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		f.t.Fatalf("zn %s: %v", strings.Join(s.args, " "), err)
	}
	if ctx.Err() != nil {
		f.t.Fatalf("zn %s did not end in 120 s\n%s%s", strings.Join(s.args, " "), stdout.String(), stderr.String())
	}
	code := cmd.ProcessState.ExitCode()
	if s.tty { // the terminal's own echo of the answers is not the command's output
		said := portEcho.ReplaceAllString(strings.ReplaceAll(stdout.String(), "\r", ""), "")
		m := portExit.FindStringSubmatch(said)
		if m == nil {
			f.t.Fatalf("zn %s did not end at the terminal:\n%s%s", strings.Join(s.args, " "), said, stderr.String())
		}
		fmt.Sscanf(m[1], "%d", &code)
		stdout.Reset()
		stdout.WriteString(portExit.ReplaceAllString(said, ""))
	}
	if s.args[0] == "dispatch" { // its status prints the state file
		text := unmeasured(stdout.Bytes())
		stdout.Reset()
		stdout.Write(text)
	}
	fmt.Fprintf(&f.out, "$ zn %s", strings.Join(s.args, " "))
	if s.in != "" {
		fmt.Fprintf(&f.out, "  (in %s)", s.in)
	}
	fmt.Fprintf(&f.out, "\nexit %d\n--- stdout\n%s--- stderr\n%s", code, portLines(stdout.String()), portLines(stderr.String()))
	return code
}

// unmeasured drops the measured times from a state file's text, and the comma the last of them leaves behind.
func unmeasured(text []byte) []byte {
	return portComma.ReplaceAll(portMeasured.ReplaceAll(text, nil), []byte("$1"))
}

func portLines(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}

// show records the text of files in the main checkout, or that one is absent.
func (f *fx) show(paths ...string) {
	for _, p := range paths {
		text, err := os.ReadFile(filepath.Join(f.main, p))
		if err != nil {
			fmt.Fprintf(&f.out, "--- file %s: absent\n", p)
			continue
		}
		if strings.HasSuffix(p, "/state.json") {
			text = unmeasured(text)
		}
		fmt.Fprintf(&f.out, "--- file %s\n%s", p, portLines(string(text)))
	}
}

// showGit records what a git command prints in a folder of the fixture.
func (f *fx) showGit(in string, args ...string) {
	fmt.Fprintf(&f.out, "--- git %s\n%s", strings.Join(args, " "), portLines(f.git(filepath.Join(f.main, in), args...)))
}

// remote records origin's main: its subjects and its tree's names under .trackers.
func (f *fx) remote() {
	fmt.Fprintf(&f.out, "--- origin main\n%s", portLines(f.git(f.origin, "log", "--format=%an: %s", "main")))
	fmt.Fprintf(&f.out, "%s", portLines(f.git(f.origin, "ls-tree", "-r", "--name-only", "main", "--", ".trackers")))
}

var (
	portExit     = regexp.MustCompile(`(?m)^zn-exit=(\d+)\n?`)
	portMeasured = regexp.MustCompile(`(?m)^ *"(wall|cpu|minutes)": .*\n`) // absent when a kill came first
	portComma    = regexp.MustCompile(`,(\n *[}\]])`)
	portEcho     = regexp.MustCompile(`\A[y\n]+|\^D\x08\x08`)
)

var portRules = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`\b(new|preparing|prepared|active|closed)-[a-z]+-[a-z]+-[a-z]+\b`), "$1-<WORDS>"},
	{regexp.MustCompile(`(?m)^(issue|raft) (\d+) [a-z]+-[a-z]+-[a-z]+$`), "$1 $2 <WORDS>"},
	{regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`), "<UUID>"},
	{regexp.MustCompile(`\b\d{4}-\d\d-\d\dT\d\d:\d\d(:\d\d)?(\.\d+)?(Z|[+-]\d\d:?\d\d)?`), "<TIME>"},
	{regexp.MustCompile(`\b20\d\d-\d\d-\d\d( \d\d:\d\d(:\d\d)?Z?)?\b`), "<DAY>"},
	{regexp.MustCompile(`\b(wall|cpu) [\d.]+`), "$1 <N>"},
	{regexp.MustCompile(`\b([0-9a-f]{64}|[0-9a-f]{40})\b`), "<SHA>"},
	{regexp.MustCompile(`\b(synced to|rev|main at) [0-9a-f]{7,12}\b`), "$1 <SHA>"},
	{regexp.MustCompile(`\b\d{10}\b`), "<EPOCH>"},
	{regexp.MustCompile(`spend\.d/[^\s"/]+\.tsv`), "spend.d/<HOST>.tsv"},
	{regexp.MustCompile(`\b\d{8}T\d{6}Z-[0-9a-f]+\b`), "<RUN>"},
	{regexp.MustCompile(`(?m)^bounded: the caller's CPU limit .*\n`), ""}, // the caller's own limit, not the command's
	{regexp.MustCompile(`<EPOCH>-\d+`), "<EPOCH>-<PID>"},
	{regexp.MustCompile(`"pgid": \d+`), `"pgid": <PID>`},
	{regexp.MustCompile(`\b[\d.]+ (min|s|ms)\b`), "<N> $1"},
}

// text is the case's record with the fixture's paths and every value that differs from run to run replaced.
func (f *fx) text() string {
	s := f.out.String()
	for _, p := range [][2]string{{f.base, "<FX>"}, {f.luau, "<TOP>"}, {f.top, "<TOP>"}, {f.bin, "<ZN>"}} {
		if p[0] != "" {
			s = strings.ReplaceAll(s, p[0], p[1])
		}
	}
	for _, r := range portRules {
		s = r.re.ReplaceAllString(s, r.to)
	}
	return s
}

// portCase is one golden: name is <command>/<what>, and run acts on a fresh fixture.
type portCase struct {
	name string
	lune bool // the command's own job starts lune, in both forms
	run  func(f *fx)
}

var portTplRewrites = []string{
	"main/.git/config",
	"main/.git/FETCH_HEAD",
	"origin.git/config",
	"other/.git/config",
}

func portInsideErr(top, path string) error {
	root := filepath.Join(top, ".cache", "port") + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(path)+string(os.PathSeparator), root) || strings.Contains(path, "..") {
		return fmt.Errorf("%s is outside %s", path, root)
	}
	return nil
}

func portWriteErr(top, path, text string) error {
	if err := portInsideErr(top, path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if strings.HasPrefix(text, "#!") {
		mode = 0o755
	}
	return os.WriteFile(path, []byte(text), mode)
}

// portFilesHome is the home a fixture copies the home's own files (lib, bin, vendor, templates) from: top itself, or,
// when top is a bare copy of go/ (f0618's check.sh copies go/ alone under the checkout's .cache), the nearest z-nile
// home above it that has them. The binary and the fixtures still come from and lie in top.
func portFilesHome(top string) string {
	if _, err := os.Stat(filepath.Join(top, "lib", "fence.sh")); err == nil {
		return top
	}
	for d := filepath.Dir(top); d != "/" && d != "."; d = filepath.Dir(d) {
		_, mod := os.Stat(filepath.Join(d, "go", "go.mod"))
		_, zn := os.Stat(filepath.Join(d, "go", "cmd", "zn"))
		_, fence := os.Stat(filepath.Join(d, "lib", "fence.sh"))
		if mod == nil && zn == nil && fence == nil {
			return d
		}
	}
	return top
}

func portCopyFilesErr(top, dstMain, rel string, keep func(string) bool) error {
	home := portFilesHome(top)
	src := filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(rel, "z-nile"), "/"))
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() || !keep(d.Name()) {
			return nil
		}
		sub, err := filepath.Rel(home, p)
		if err != nil {
			return err
		}
		text, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return portWriteErr(top, filepath.Join(dstMain, "z-nile", sub), string(text))
	})
}

func portTplEnv(top, base string) []string {
	out := []string{}
	fenced := os.Getenv("PICKMAN_FENCE_HOOKS") != ""
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		keep := strings.HasPrefix(name, "PICKMAN_FENCE_") || fenced && portFence.MatchString(name)
		for _, p := range portPass {
			keep = keep || name == p
		}
		if keep {
			out = append(out, kv)
		}
	}
	rokit := os.Getenv("ROKIT_ROOT")
	if home, err := os.UserHomeDir(); rokit == "" && err == nil {
		rokit = filepath.Join(home, ".rokit")
	}
	path := append([]string{filepath.Join(base, "bin")}, portPath()...)
	home := filepath.Join(base, "home")
	ceiling := filepath.Join(top, ".cache", "port")
	if was := os.Getenv("GIT_CEILING_DIRECTORIES"); was != "" {
		ceiling = was + ":" + ceiling
	}
	return append(out, "PATH="+strings.Join(path, ":"), "HOME="+home, "XDG_CONFIG_HOME="+home+"/.config", "ZN_CACHE="+home+"/.cache",
		"ROKIT_ROOT="+rokit, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+ceiling, "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=port", "GIT_AUTHOR_EMAIL=port@example.invalid", "GIT_COMMITTER_NAME=port", "GIT_COMMITTER_EMAIL=port@example.invalid",
		"ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "FAKE_DIR="+filepath.Join(base, "fakes"), "ZN_AGENT_TOKEN_FILE="+filepath.Join(base, "token"))
}

func portGitErr(top, base, dir string, args ...string) error {
	if err := portInsideErr(top, dir); err != nil {
		return err
	}
	gitBin, err := portGitPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitBin, args...)
	cmd.Dir = dir
	cmd.Env = portTplEnv(top, base)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s in %s: %w\n%s", strings.Join(args, " "), dir, err, out)
	}
	return nil
}

func portAuditTemplate(tpl string) error {
	allowed := make(map[string]bool, len(portTplRewrites))
	for _, rel := range portTplRewrites {
		allowed[rel] = true
		p := filepath.Join(tpl, filepath.FromSlash(rel))
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("porttest template missing expected rewrite file %s: %w", rel, err)
		}
	}
	needles := []string{tpl}
	if real, err := filepath.EvalSymlinks(tpl); err == nil && real != "" && real != tpl {
		needles = append(needles, real)
	}
	var leaks []string
	err := filepath.WalkDir(tpl, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "objects" || d.Name() == "logs") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(tpl, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			for _, needle := range needles {
				if strings.Contains(target, needle) {
					leaks = append(leaks, rel)
					break
				}
			}
			return nil
		}
		if !d.Type().IsRegular() || allowed[rel] {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, needle := range needles {
			if bytes.Contains(raw, []byte(needle)) {
				leaks = append(leaks, rel)
				break
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(leaks) > 0 {
		sort.Strings(leaks)
		return fmt.Errorf("porttest template leaks its path in unlisted files: %s", strings.Join(leaks, ", "))
	}
	return nil
}

func portBuildTemplate(top string) (string, error) {
	tpl := filepath.Join(top, ".cache", "port", fmt.Sprintf("tpl-%d", os.Getpid()))
	if err := portInsideErr(top, tpl); err != nil {
		return "", err
	}
	if err := os.RemoveAll(tpl); err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(tpl)
		}
	}()
	mainDir := filepath.Join(tpl, "main")
	originDir := filepath.Join(tpl, "origin.git")
	otherDir := filepath.Join(tpl, "other")
	for _, d := range []string{mainDir, filepath.Join(tpl, "fakes"), filepath.Join(tpl, "home", ".config"), filepath.Join(tpl, "bin"), filepath.Join(tpl, "decoy")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", err
		}
	}
	if err := portWriteErr(top, filepath.Join(tpl, "token"), "fake-agent-token\n"); err != nil {
		return "", err
	}
	for _, name := range []string{"claude", "grok"} {
		if err := portWriteErr(top, filepath.Join(tpl, "bin", name), portFake); err != nil {
			return "", err
		}
	}
	if err := portWriteErr(top, filepath.Join(tpl, "bin", "gh"), portGh); err != nil {
		return "", err
	}
	for _, name := range []string{"open", "xdg-open"} {
		if err := portWriteErr(top, filepath.Join(tpl, "bin", name), "#!/bin/sh\necho \"open $*\" >> \"$FAKE_DIR/log\"\n"); err != nil {
			return "", err
		}
	}
	if err := portWriteErr(top, filepath.Join(tpl, "decoy", "lune"), "#!/bin/sh\necho \"lune $*\" >> \"$FAKE_DIR/../fallback.log\"\nexit 97\n"); err != nil {
		return "", err
	}
	if perl, err := exec.LookPath("perl"); err == nil {
		if err := portWriteErr(top, filepath.Join(tpl, "decoy", "perl"), "#!/bin/sh\ncase \"$*\" in *z-nile/lib/*.pl*) echo \"perl $*\" >> \"$FAKE_DIR/../fallback.log\"; exit 97 ;; esac\nexec "+perl+" \"$@\"\n"); err != nil {
			return "", err
		}
	}
	for p, text := range portSeed() {
		if err := portWriteErr(top, filepath.Join(mainDir, p), text); err != nil {
			return "", err
		}
	}
	for _, rel := range []string{"z-nile/lib", "z-nile/bin", "z-nile/vendor"} {
		if err := portCopyFilesErr(top, mainDir, rel, func(name string) bool { return !strings.HasSuffix(name, ".luau") && !strings.HasSuffix(name, ".pl") }); err != nil {
			return "", err
		}
	}
	if err := portCopyFilesErr(top, mainDir, "z-nile/templates", func(name string) bool { return name == "board.html" }); err != nil {
		return "", err
	}
	for _, tool := range []string{"git", "gh"} {
		if err := portWriteErr(top, filepath.Join(mainDir, "z-nile", "bin", tool), "#!/bin/sh\nexec \"$ZN_REAL_"+strings.ToUpper(tool)+"\" \"$@\"\n"); err != nil {
			return "", err
		}
	}
	steps := []struct {
		dir  string
		args []string
	}{
		{mainDir, []string{"init", "-q", "-b", "main"}},
		{mainDir, []string{"config", "user.name", "port"}},
		{mainDir, []string{"config", "user.email", "port@example.invalid"}},
		{mainDir, []string{"add", "-A"}},
		{mainDir, []string{"commit", "-q", "-m", "seed"}},
		{tpl, []string{"clone", "-q", "--bare", mainDir, originDir}},
		{mainDir, []string{"remote", "add", "origin", originDir}},
		{mainDir, []string{"fetch", "-q", "origin"}},
		{mainDir, []string{"branch", "-q", "--set-upstream-to=origin/main", "main"}},
		{tpl, []string{"clone", "-q", originDir, otherDir}},
	}
	for _, st := range steps {
		if err := portGitErr(top, tpl, st.dir, st.args...); err != nil {
			return "", err
		}
	}
	if err := portAuditTemplate(tpl); err != nil {
		return "", err
	}
	ok = true
	return tpl, nil
}

func portTemplate(t testing.TB, top string) string {
	t.Helper()
	portTplOnce.Do(func() {
		portTplDir, portTplErr = portBuildTemplate(top)
	})
	if portTplErr != nil {
		t.Fatal(portTplErr)
	}
	return portTplDir
}

// portCloneDarwin clones src to dst via macOS APFS clonefileat(2) (syscall 462) with zero subprocesses.
func portCloneDarwin(src, dst string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("clonefileat is darwin-only")
	}
	s, err := syscall.BytePtrFromString(src)
	if err != nil {
		return err
	}
	d, err := syscall.BytePtrFromString(dst)
	if err != nil {
		return err
	}
	const (
		atFDCWD        = -2
		sysClonefileat = 462
	)
	cwd := atFDCWD
	_, _, errno := syscall.Syscall6(sysClonefileat, uintptr(cwd), uintptr(unsafe.Pointer(s)), uintptr(cwd), uintptr(unsafe.Pointer(d)), 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func portCopyTree(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("portCopyTree: %s already exists", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		if err := portCloneDarwin(src, dst); err == nil {
			return nil
		}
		_ = os.RemoveAll(dst)
	}
	if runtime.GOOS == "linux" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		cmd := exec.CommandContext(ctx, "cp", "-a", "--reflink=auto", src, dst)
		err := cmd.Run()
		cancel()
		if err == nil {
			return nil
		}
		_ = os.RemoveAll(dst)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cp", "-Rp", src, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("cp -Rp %s %s: %w\n%s", src, dst, err, out)
	}
	return nil
}

func portRewriteTemplate(tpl, dst string) error {
	needles := []string{tpl}
	if real, err := filepath.EvalSymlinks(tpl); err == nil && real != "" && real != tpl {
		if len(real) > len(tpl) {
			needles = []string{real, tpl}
		} else {
			needles = []string{tpl, real}
		}
	}
	for _, rel := range portTplRewrites {
		p := filepath.Join(dst, filepath.FromSlash(rel))
		st, err := os.Stat(p)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := string(raw)
		for _, needle := range needles {
			text = strings.ReplaceAll(text, needle, dst)
		}
		if err := os.WriteFile(p, []byte(text), st.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func newFx(t *testing.T, c portCase, luau string) *fx {
	t.Helper()
	top := portHome(t)
	form := "go"
	if luau != "" {
		form = "luau"
	}
	f := &fx{t: t, top: top, luau: luau, lune: c.lune}
	f.base = filepath.Join(top, ".cache", "port", fmt.Sprintf("%s-%d-%s", form, os.Getpid(), strings.ReplaceAll(c.name, "/", "-")))
	f.main, f.origin, f.other = f.base+"/main", f.base+"/origin.git", f.base+"/other"
	f.fake = f.base + "/fakes"
	if luau == "" {
		f.bin = portBin(t, top)
	}
	f.inside(f.base)
	tpl := portTemplate(t, top)
	if err := os.RemoveAll(f.base); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() && os.Getenv("ZN_PORT_KEEP") != "" {
			return // the fixture stays for the person who asked to look at the failure
		}
		for i := 0; i < 20 && os.RemoveAll(f.base) != nil; i++ { // a detached child may still be closing
			time.Sleep(100 * time.Millisecond)
		}
	})
	if err := portCopyTree(tpl, f.base); err != nil {
		t.Fatal(err)
	}
	if err := portRewriteTemplate(tpl, f.base); err != nil {
		t.Fatal(err)
	}
	return f
}

// openers puts a recording open and xdg-open first on PATH: no test opens a person's browser.
func (f *fx) openers() {
	f.t.Helper()
	for _, name := range []string{"open", "xdg-open"} {
		f.write(f.base+"/bin/"+name, "#!/bin/sh\necho \"open $*\" >> \"$FAKE_DIR/log\"\n")
	}
}

// copyFiles copies the real home's files under rel (a checkout path, z-nile/...) that keep names, into the same place
// in the fixture's checkout.
func (f *fx) copyFiles(rel string, keep func(string) bool) {
	f.t.Helper()
	home := portFilesHome(f.top)
	src := filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(rel, "z-nile"), "/"))
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) { // a later cutover may have removed it
				return nil
			}
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() || !keep(d.Name()) {
			return nil
		}
		sub, err := filepath.Rel(home, p)
		if err != nil {
			return err
		}
		text, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f.write(filepath.Join(f.main, "z-nile", sub), string(text))
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// portQuestionsCases are the cases whose record holds the dispatch prompt's questions.md instruction (c0633).
var portQuestionsCases = map[string]bool{
	"dispatch/chain-design": true, "dispatch/design-step": true, "dispatch/files-a-review": true, "dispatch/new": true,
	"dispatch/new-in-a-project": true,
}

// The span c0633 masks, on one line of the record: from the sentence that names questions.md up to the sentence that
// starts portQuestionsTo. A sentence added inside it keeps the golden; every byte outside it stays pinned.
const (
	portQuestionsFrom = "When a decision still needs the user"
	portQuestionsTo   = "A review that leaves a refutation"
	portQuestionsMask = "<QUESTIONS> "
)

// portQuestionsMust are what the capture span must still say: where the questions go, c0528's 2 to 3 alternatives with a
// recommendation, and the stop. Item steps (c0250) direct to escalation.md + ./zn block instead of questions.md.
var (
	portQuestionsMust     = []string{"/questions.md`", "2 to 3 concrete alternatives", "recommendation", ", and stop."}
	portQuestionsItemMust = []string{"escalation.md", "./zn block", ", and stop."}
	portCaptureCases      = map[string]bool{"dispatch/new": true, "dispatch/new-in-a-project": true}
)

// portQuestions replaces the questions.md / escalation.md span of a record of portQuestionsCases with portQuestionsMask,
// and returns any other case's record as it is.
func portQuestions(name, got string) (string, error) {
	if !portQuestionsCases[name] {
		return got, nil
	}
	for _, anchor := range []string{portQuestionsFrom, portQuestionsTo} {
		if n := strings.Count(got, anchor); n != 1 {
			return "", fmt.Errorf("%s: the questions.md span's anchor %q is in the record %d times, want once", name, anchor, n)
		}
	}
	from, to := strings.Index(got, portQuestionsFrom), strings.Index(got, portQuestionsTo)
	if to < from {
		return "", fmt.Errorf("%s: the questions.md span's end %q comes before its start %q", name, portQuestionsTo, portQuestionsFrom)
	}
	span := got[from:to]
	if strings.Contains(span, "\n") {
		return "", fmt.Errorf("%s: the questions.md span runs over more than one line:\n%s", name, span)
	}
	mustList := portQuestionsItemMust
	if portCaptureCases[name] {
		mustList = portQuestionsMust
	}
	for _, must := range mustList {
		if !strings.Contains(span, must) {
			return "", fmt.Errorf("%s: the questions.md span no longer says %q:\n%s", name, must, span)
		}
	}
	return got[:from] + portQuestionsMask + got[to:], nil
}

// portIdeaHint strips the optional non-blocking tributary-sibling hint printed after s.write() in
// idea/draft-and-challenge (f0715, narrowed by c0716). Pre-f0715 records have no hint and pass through
// unchanged; when present, the hint must be 1..3 non-error lines naming c0011, cohort, and stream/tributary.
const (
	portIdeaHintFrom = "idea: verdict revise; commit these and push them to origin/main before zn status c0010 preparing\n"
	portIdeaHintTo   = "--- stderr\n"
)

func portIdeaHint(name, got string) (string, error) {
	if name != "idea/draft-and-challenge" {
		return got, nil
	}
	for _, anchor := range []string{portIdeaHintFrom, portIdeaHintTo} {
		if n := strings.Count(got, anchor); n != 1 {
			return "", fmt.Errorf("%s: the idea sibling-hint anchor %q is in the record %d times, want once", name, anchor, n)
		}
	}
	from := strings.Index(got, portIdeaHintFrom) + len(portIdeaHintFrom)
	to := strings.Index(got, portIdeaHintTo)
	if to < from {
		return "", fmt.Errorf("%s: the idea sibling-hint end anchor comes before its start anchor", name)
	}
	hint := got[from:to]
	if hint == "" {
		return got, nil
	}
	if !strings.HasSuffix(hint, "\n") {
		return "", fmt.Errorf("%s: the idea sibling hint lacks a trailing newline:\n%s", name, hint)
	}
	lines := strings.Split(strings.TrimSuffix(hint, "\n"), "\n")
	if len(lines) > 3 {
		return "", fmt.Errorf("%s: the idea sibling hint spans %d lines, want at most 3:\n%s", name, len(lines), hint)
	}
	lower := strings.ToLower(hint)
	for _, bad := range []string{"error:", "fatal:", "panic:", "idea:"} {
		if strings.Contains(lower, bad) {
			return "", fmt.Errorf("%s: unexpected marker %q in idea sibling hint:\n%s", name, bad, hint)
		}
	}
	if !strings.Contains(lower, "c0011") || !strings.Contains(lower, "cohort") ||
		(!strings.Contains(lower, "stream") && !strings.Contains(lower, "tributary")) {
		return "", fmt.Errorf("%s: idea sibling hint must name c0011, cohort, and stream/tributary:\n%s", name, hint)
	}
	return got[:from] + got[to:], nil
}

// portKzoneLine matches the optional macOS kernel-zone warning emitted on stderr by zn work next (d0426).
var portKzoneLine = regexp.MustCompile(`^data\.kalloc\.1024: [0-9]+ \(warn [0-9]+, refuse [0-9]+\)(?: — (?:a reboot is due|not started: reboot now) \(panicked at [0-9]+, d0426\))?$`)

// portKzoneStderr strips optional well-formed data.kalloc.1024 warning lines inside stderr blocks of work/
// golden cases (c0769). Records without such lines, stdout blocks, other stderr lines, and non-work cases
// pass through unchanged. Any malformed data.kalloc.1024: line in a work/ stderr block returns an error.
func portKzoneStderr(name, got string) (string, error) {
	if !strings.HasPrefix(name, "work/") {
		return got, nil
	}
	var out strings.Builder
	out.Grow(len(got))
	inStderr := false
	for _, part := range strings.SplitAfter(got, "\n") {
		if part == "" {
			continue
		}
		line := strings.TrimSuffix(part, "\n")
		switch {
		case line == "--- stderr":
			inStderr = true
			out.WriteString(part)
		case strings.HasPrefix(line, "$ zn ") || strings.HasPrefix(line, "--- "):
			inStderr = false
			out.WriteString(part)
		case inStderr && strings.HasPrefix(line, "data.kalloc.1024:"):
			if !strings.HasSuffix(part, "\n") {
				return "", fmt.Errorf("%s: data.kalloc.1024 stderr line lacks a trailing newline: %q", name, line)
			}
			if !portKzoneLine.MatchString(line) {
				return "", fmt.Errorf("%s: malformed data.kalloc.1024 stderr line: %q", name, line)
			}
		default:
			out.WriteString(part)
		}
	}
	return out.String(), nil
}

var (
	portContractCases = map[string]bool{
		"approve/apply":               true,
		"approve/publish":             true,
		"approve/records":             true,
		"dispatch/chain-ready":        true,
		"dispatch/flushes-a-run-row":  true,
		"dispatch/other-review-modes": true,
		"dispatch/rafting-gate":       true,
		"work/takes-a-ready-raft":     true,
	}
	portContractDigestRe = regexp.MustCompile(`contract ([0-9a-f]{12})`)
)

// portContractDigest masks the 12-hex contract digest token in the 8 approval-bearing golden cases
// so they stay stable across contract heading layout changes (c0766 / f0704).
func portContractDigest(name, got string) (string, error) {
	if !portContractCases[name] {
		return got, nil
	}
	matches := portContractDigestRe.FindAllStringSubmatch(got, -1)
	if len(matches) == 0 {
		return "", fmt.Errorf("%s: expected at least one 'contract <12-hex>' digest in record", name)
	}
	first := matches[0][1]
	for _, m := range matches[1:] {
		if m[1] != first {
			return "", fmt.Errorf("%s: mismatched contract digests in record: %s vs %s", name, first, m[1])
		}
	}
	return portContractDigestRe.ReplaceAllString(got, "contract <CONTRACT12>"), nil
}

// goldenName is the file of a case's golden.
func goldenName(name string) string { return "golden-" + strings.ReplaceAll(name, "/", "__") + ".txt" }

// TestPortGolden compares every command's record with its golden, and fails when a golden has no case or a listed
// command has none.
func TestPortGolden(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("ZN_PORT_GOLDEN")
	if dir == "" {
		dir = filepath.Join("testdata", "port")
	}
	luau := os.Getenv("ZN_PORT_CAPTURE")
	cases := portCases()
	limit := make(chan struct{}, max(2, runtime.NumCPU()))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			limit <- struct{}{}
			defer func() { <-limit }()
			file := filepath.Join(dir, goldenName(c.name))
			want, err := os.ReadFile(file)
			if luau != "" && err == nil && os.Getenv("ZN_PORT_AGAIN") == "" {
				t.Skip("captured already: a golden is captured once")
			}
			if luau == "" && err != nil {
				t.Fatalf("no golden: %v", err)
			}
			if luau != "" && !scripts[strings.SplitN(c.name, "/", 2)[0]] {
				t.Skip("the engine's commands have no Luau form to capture since c0524: only the scripts' do")
			}
			f := newFx(t, c, luau)
			c.run(f)
			got := f.text()
			if got, err = portQuestions(c.name, got); err != nil {
				t.Fatal(err)
			}
			if got, err = portIdeaHint(c.name, got); err != nil {
				t.Fatal(err)
			}
			if got, err = portKzoneStderr(c.name, got); err != nil {
				t.Fatal(err)
			}
			if got, err = portContractDigest(c.name, got); err != nil {
				t.Fatal(err)
			}
			if log, err := os.ReadFile(f.base + "/fallback.log"); err == nil {
				t.Errorf("the Go form started the Luau engine or a Perl helper:\n%s", log)
			}
			if strings.Contains(got, "[Stack Begin]") || strings.Contains(got, "stack traceback") {
				t.Fatalf("a crash is not an answer to match:\n%s", got)
			}
			if luau != "" && len(want) == 0 {
				if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			if got != string(want) {
				t.Errorf("%s differs from %s\n%s", c.name, file, portDiff(string(want), got))
			}
		})
	}
	t.Run("every command has a case and every golden a case", func(t *testing.T) {
		t.Parallel()
		if luau != "" {
			t.Skip("the goldens are being written")
		}
		have := map[string]bool{}
		files := map[string]bool{}
		for _, c := range cases {
			have[strings.SplitN(c.name, "/", 2)[0]] = true
			files[goldenName(c.name)] = true
		}
		for _, name := range portCommands {
			if !have[name] {
				t.Errorf("no case runs %s", name)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		ran := map[string]bool{} // "<command> <word>" of every command line a golden records
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), "golden-") {
				continue
			}
			if !files[e.Name()] {
				t.Errorf("the golden %s has no case", e.Name())
			}
			text, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(text), "\n") {
				if words := strings.Fields(line); len(words) > 3 && words[0] == "$" && words[1] == "zn" {
					for _, w := range words[3:] {
						ran[words[2]+" "+w] = true
					}
				}
			}
		}
		for name, words := range portWords {
			for _, w := range strings.Fields(words) {
				if !ran[name+" "+w] {
					t.Errorf("no golden runs zn %s with %s", name, w)
				}
			}
		}
	})
}

// TestPortBothForms runs both forms of every read-only command on this checkout and compares them: real data, and the
// facts no golden can hold because they depend on today. It needs the Luau original, so it runs only when asked
// (ZN_PORT_BOTH=1, as c0594's check.sh does) and goes with the Luau engine.
func TestPortBothForms(t *testing.T) {
	t.Parallel()
	if os.Getenv("ZN_PORT_BOTH") == "" {
		t.Skip("ZN_PORT_BOTH is not set")
	}
	top := portTop(t)
	dir := filepath.Join(top, ".cache", "port", fmt.Sprintf("both-%d", os.Getpid()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if os.Getenv("PICKMAN_FENCE_REAL_GIT") == "" {
		t.Fatal("both forms run on this checkout itself: run them inside the repository's fence (a check.sh, which sources z-nile/lib/ac.sh)")
	}
	f := &fx{t: t, top: top, base: dir, main: top, fake: dir, bin: portBin(t, filepath.Join(top, "z-nile")), lune: true}
	f.openers()
	real := func() string { // what a read-only command must leave as it was: this checkout's files, commit and branch
		text := ""
		for _, args := range [][]string{{"status", "--short"}, {"rev-parse", "HEAD"}, {"rev-parse", "--abbrev-ref", "HEAD"}, {"config", "--local", "--get-regexp", "^(remote|core|user)[.]"}} {
			cmd := exec.Command(portGit(t), args...)
			cmd.Dir, cmd.Env = top, f.env(nil)
			said, err := cmd.Output()
			if err != nil {
				t.Fatalf("git %s: %v", strings.Join(args, " "), err)
			}
			text += "git " + strings.Join(args, " ") + "\n" + string(said)
		}
		return text
	}
	before := real()
	defer func() {
		if after := real(); after != before {
			t.Errorf("a read-only command changed this checkout\n%s", portDiff(before, after))
		}
		if log, err := os.ReadFile(f.fake + "/log"); err == nil {
			t.Errorf("a run opened a browser:\n%s", log)
		}
	}()
	form := func(t *testing.T, luau bool, args []string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		name, argv := f.bin, args
		if luau {
			name, argv = portLune(t, true), append([]string{"run", "z-nile/engine/main", "--"}, args...)
			if scripts[args[0]] {
				argv = append([]string{"run", "z-nile/" + args[0], "--"}, args[1:]...)
			}
		}
		cmd := exec.CommandContext(ctx, name, argv...)
		cmd.Dir, cmd.Env = top, f.env([]string{"ZN_TOP=" + top, "ZN_CWD="})
		cmd.WaitDelay = 5 * time.Second
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("exit %d\n%s--- stderr\n%s", cmd.ProcessState.ExitCode(), portLines(stdout.String()), portLines(stderr.String()))
	}
	for _, args := range [][]string{{"go-status"}, {"roots"}, {"roots", "--projects"}, {"local-limit"}, {"reach-check"}, {"watch-check"}, {"vacuous-exempt"},
		{"affected", "--", "z-nile/engine/board.luau", "z-nile/lib/ac.sh"}, {"affected", "--", "pickman/default.project.json", "z-nile/go/go.mod"}} {
		// serial: defer verifies this checkout stays clean after the read-only subtests finish
		t.Run(strings.ReplaceAll(strings.Join(args, " "), "/", "."), func(t *testing.T) {
			if want, got := form(t, true, args), form(t, false, args); want != got {
				t.Errorf("the forms differ\n%s", portDiff(want, got))
			}
		})
	}
	// serial: defer verifies this checkout stays clean after the read-only subtests finish
	t.Run("board", func(t *testing.T) {
		var want, got string
		for i := 0; i < 2 && (i == 0 || want != got); i++ { // twice: main or the minute may move between the two
			for _, luau := range []bool{true, false} {
				page := filepath.Join(dir, fmt.Sprintf("board-%v.html", luau))
				if said := form(t, luau, []string{"board", "-O", "--out", page}); !strings.HasPrefix(said, "exit 0\n") {
					t.Fatalf("board (luau %v): %s", luau, said)
				}
				if luau {
					want = portBoard(t, page, true)
				} else {
					got = portBoard(t, page, true)
				}
			}
		}
		if want != got {
			t.Errorf("the forms differ\n%.4000s", portDiff(want, got))
		}
	})
}

// TestPortHostRefusal: in a repository that is not z-nile's own, every ported command is refused with exit 4 and
// nothing is written (the front door's rule for a command that has no host form).
func TestPortHostRefusal(t *testing.T) {
	t.Parallel()
	if os.Getenv("ZN_PORT_CAPTURE") != "" {
		t.Skip("the front door's rule, not the Luau engine's")
	}
	top := portHome(t)
	bin := portBin(t, top)
	base := filepath.Join(top, ".cache", "port", fmt.Sprintf("host-%d", os.Getpid()))
	if err := portInsideErr(top, base); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(base); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() && os.Getenv("ZN_PORT_KEEP") != "" {
			return
		}
		for i := 0; i < 20 && os.RemoveAll(base) != nil; i++ {
			time.Sleep(100 * time.Millisecond)
		}
	})
	hostTpl := filepath.Join(base, "host-tpl")
	if err := portCopyTree(portTemplate(t, top), hostTpl); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"main", "origin.git", "other"} {
		if err := os.RemoveAll(filepath.Join(hostTpl, sub)); err != nil {
			t.Fatal(err)
		}
	}
	hostDir := filepath.Join(hostTpl, "host")
	if err := portWriteErr(top, filepath.Join(hostDir, "README.md"), "a host\n"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"commit", "-qm", "a host"},
	} {
		if err := portGitErr(top, hostTpl, hostDir, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range portCommands {
		name := name
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			subBase := filepath.Join(base, "cmd-"+name)
			if err := portCopyTree(hostTpl, subBase); err != nil {
				t.Fatal(err)
			}
			host := filepath.Join(subBase, "host")
			sf := &fx{t: t, top: top, base: subBase, main: host, fake: filepath.Join(subBase, "fakes"), bin: bin}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			cmd := exec.CommandContext(ctx, sf.bin, name)
			cmd.Dir, cmd.Env, cmd.WaitDelay = host, sf.env(nil), time.Second
			said, err := cmd.CombinedOutput()
			cancel()
			if cmd.ProcessState == nil {
				t.Fatalf("zn %s: %v", name, err)
			}
			if code := cmd.ProcessState.ExitCode(); code != 4 {
				t.Errorf("zn %s in a host repository: exit %d, want 4\n%s", name, code, said)
			}
			if dirt := sf.git(host, "status", "--short", "--ignored"); dirt != "" {
				t.Errorf("zn %s wrote in a host repository:\n%s", name, dirt)
			}
			if log, err := os.ReadFile(filepath.Join(subBase, "fallback.log")); err == nil {
				t.Errorf("zn %s refusal started lune or perl:\n%s", name, log)
			}
		})
	}
}

// portDiff names the first lines that differ, with the whole record after them.
func portDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, c string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			c = g[i]
		}
		if a != c {
			fmt.Fprintf(&b, "first difference at line %d:\n  golden: %s\n  now:    %s\n", i+1, a, c)
			break
		}
	}
	return b.String() + "--- now\n" + got
}

// portWords are the options and subcommands each command's Luau form reads: a golden runs every one.
var portWords = map[string]string{
	"sync": "--fetch", "land": "-m", "compact": "--force", "board": "--out --open -O", "idea": "--text --cli",
	"approve": "--check --publish --walk --queue --ruling --stage --guess --note --lesson --ask --into --apply --help",
	"work":    "--ui --released --gave --one next graph queue status", "watch-kick": "--wait --start --limit",
	"watch-net": "--ready --start --limit", "dispatch": "--mode --cli --project --dry-run new stop retry status",
	"affected": "--base --project --static --touches --own-acceptance --graph-only", "roots": "--projects --luau-dirs",
	"local-limit": "--dir --max", "reach-check": "--root --base", "watch-trace": "--dry-run --watch",
	"vacuous-exempt": "--write --check --gate-needed", "specs": "run scope --project --out --all --slow",
	"settings": "--gate", "proof-cache": "check-gate record-gate check-item record-item validate-done parity-key --projects --go-checks --app-page --key --head --blast-sha --script --json",
	"static-cache": "luau-targets check record --mode --base --dirs --kind --home --key",
}

// portCommands are the commands c0594 ports: each needs a case.
var portCommands = func() []string {
	list := []string{"sync", "land", "approve", "go-status", "renumber", "compact", "remap", "migrate", "board", "work", "idea",
		"watch-bootstrap", "watch-kick", "watch-net", "affected", "roots", "local-limit", "reach-check", "watch-check",
		"watch-trace", "vacuous-exempt", "guard-bash", "specs", "dispatch"}
	sort.Strings(list)
	return list
}()
