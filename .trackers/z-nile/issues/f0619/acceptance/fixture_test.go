// Package f0619accept holds f0619's sequestered acceptance tests. check.sh copies these files into a scratch copy of the
// z-nile Go module under <root>/.cache (package internal/f0619accept), builds znlive from that copy, and runs them there:
// nothing here is written into the real repository. Every fixture is a throwaway bare origin and its clones under the
// test's own temporary folder, with git isolated by gittest; every `zn done` runs as a separate process (this test
// binary, re-run as a helper), so several can land at once.
package f0619accept

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/done"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

// helperEnv names the variable that turns this test binary into one `zn done` process (TestHelperDone).
const helperEnv = "F0619_HELPER_DONE"

// TestHelperDone is not a test: run as a helper process it is `zn done` with the arguments in F0619_HELPER_ARGS (tab
// separated) in the current folder, and exits with done's code.
func TestHelperDone(t *testing.T) {
	if os.Getenv(helperEnv) != "1" {
		t.Skip("helper process only")
	}
	dir, _ := os.Getwd()
	args := strings.Split(os.Getenv("F0619_HELPER_ARGS"), "\t")
	code := done.Run(context.Background(), guardutil.Env{RepoRoot: dir, Environ: os.Environ(), Stdout: os.Stdout, Stderr: os.Stderr}, args)
	os.Exit(code)
}

// raftSpec is one raft of a fixture: its number k makes R000k holding c000k on layer R000k/1/c000k, and files are
// what its one work commit writes (path -> content).
type raftSpec struct {
	K     int
	Files map[string]string
	// RaftSh is the raft's check.sh body (default: exit 0).
	RaftSh string
	// Guesses is the issue's guesses.md, when not empty.
	Guesses string
	// Spec is an acceptance spec the issue carries (promoted by done), when not empty.
	Spec string
	// Review is the final review's text (default: an approving one).
	Review string
	// StaleTrace makes the trace cite a commit that is not the finished one.
	StaleTrace bool
	// TwoLayers adds a second member, c0(100+k), on layer R000k/2/c0(100+k) stacked on the first: the top layer is then
	// the second one.
	TwoLayers bool
}

func (s raftSpec) raft() string  { return fmt.Sprintf("R%04d", s.K) }
func (s raftSpec) issue() string { return fmt.Sprintf("c%04d", s.K) }
func (s raftSpec) layer() string { return s.raft() + "/1/" + s.issue() }

// second is the second member of a two-layer raft.
func (s raftSpec) second() string { return fmt.Sprintf("c%04d", 100+s.K) }

// issues is the raft's members in order.
func (s raftSpec) issues() []string {
	if s.TwoLayers {
		return []string{s.issue(), s.second()}
	}
	return []string{s.issue()}
}

// topLayer is the raft's last layer, the one `zn done` lands and its run pull request's head branch.
func (s raftSpec) topLayer() string {
	if s.TwoLayers {
		return s.raft() + "/2/" + s.second()
	}
	return s.layer()
}
func (s raftSpec) raftDir() string {
	return ".trackers/pickman/rafts/active/" + s.raft()
}
func (s raftSpec) issueDir() string {
	return ".trackers/pickman/issues/active/" + s.issue()
}
func (s raftSpec) dirOf(id string) string { return ".trackers/pickman/issues/active/" + id }

// fixture is a bare origin, a main clone, and one worktree per raft, each on its finished, reviewed, traced and pushed
// layer: `zn done` lands any of them.
type fixture struct {
	t       *testing.T
	base    string
	origin  string
	main    string
	env     []string
	rafts   map[int]raftSpec
	wt      map[int]string
	tips    map[int]string
	gateLog string
	gateDir string
	events  string
	bin     string // fake gh and the gate stub's helpers, first on PATH
}

// issueBody is the issue document after its front matter (lines 1-10), so the trace cites the Problem on line 14, the
// Solution on 17 and AC1 on 22 (as deliverytest's does).
func issueBody(id string) string {
	return "# " + id + "\n\n## Problem\n- Fix the sample.\n\n## Solution\n- Update the sample.\n\n## Acceptance criteria\n\n### Checked\n- AC1: " + id + " ok\n"
}

// gateStub is the fixture's z-nile/check.sh, run by `zn done` in raft k's worktree (wt-<k>). It logs every run (which
// raft, which commit, its arguments, its end), fails when the checked-out tree holds gate-fails-<k>.txt, and, when the tree
// holds gate-waits-<k>.txt naming another raft's number, holds until that raft's gate has started (a bounded poll on a
// marker, never a sleep that hopes): two gates that never overlap fail it.
const gateStub = `#!/usr/bin/env bash
set -u
k="$(basename "$PWD")"; k="${k#wt-}"
tag="$(git rev-parse HEAD)"
echo "start $k $tag $*" >> "$F0619_GATE_LOG"
: > "$F0619_GATE_DIR/started-$k-$$"
if [[ -f gate-waits-$k.txt ]]; then
  want="$(cat "gate-waits-$k.txt")"
  for _ in $(seq 1 400); do
    ls "$F0619_GATE_DIR"/started-"$want"-* >/dev/null 2>&1 && break
    sleep 0.05
  done
  ls "$F0619_GATE_DIR"/started-"$want"-* >/dev/null 2>&1 || { echo "end $k $tag no-overlap" >> "$F0619_GATE_LOG"; exit 1; }
fi
if [[ -f gate-fails-$k.txt ]]; then echo "end $k $tag fail" >> "$F0619_GATE_LOG"; exit 1; fi
echo "end $k $tag ok" >> "$F0619_GATE_LOG"
exit 0
`

// ghStub is a recording gh: every call is appended to the events log (shared with origin's push hook, so their order is
// the order they happened). F0619_GH_VIEW names a file `gh pr view F0619_GH_VIEW_BRANCH` prints (the dispatcher's view
// of a pull request), and `gh pr view` of any other branch finds none, as GitHub answers;
// `gh pr merge` always fails, so a merge on GitHub is never what lands a raft. F0619_GH_FAIL=1 makes it fail.
// F0619_GH_HOLD=<n> makes it hold until n pushes of main are in the log (a bounded poll): a landing that waits for
// pull-request reconciliation before the next push never gets there, and the stub logs gh-hold-timeout.
const ghStub = `#!/usr/bin/env bash
echo "gh $*" >> "$F0619_EVENTS"
if [[ "$1 $2" == "pr view" && -n ${F0619_GH_VIEW:-} ]]; then
  [[ "$3" == "${F0619_GH_VIEW_BRANCH:-}" ]] || { echo "no pull requests found for branch \"$3\"" >&2; exit 1; }
  cat "$F0619_GH_VIEW"; exit 0
fi
if [[ "$1 $2" == "pr merge" ]]; then echo "gh: no merge here (fixture)" >&2; exit 1; fi
if [[ -n ${F0619_GH_HOLD:-} ]]; then
  for _ in $(seq 1 400); do
    (( $(grep -c '^push ' "$F0619_EVENTS") >= F0619_GH_HOLD )) && break
    sleep 0.05
  done
  (( $(grep -c '^push ' "$F0619_EVENTS") >= F0619_GH_HOLD )) || echo "gh-hold-timeout" >> "$F0619_EVENTS"
fi
[[ ${F0619_GH_FAIL:-} == 1 ]] && { echo "gh: refused (fixture)" >&2; exit 1; }
echo '{"data":{"repository":{}}}'
exit 0
`

// newFixture makes the fixture with rafts claimed on origin/main (one ready commit each, in order) and each raft built in
// its own worktree up to the point `zn done` lands it.
func newFixture(t *testing.T, specs ...raftSpec) *fixture {
	t.Helper()
	base := t.TempDir()
	f := &fixture{t: t, base: base, origin: filepath.Join(base, "origin.git"), main: filepath.Join(base, "main"),
		rafts: map[int]raftSpec{}, wt: map[int]string{}, tips: map[int]string{},
		gateLog: filepath.Join(base, "gate.log"), events: filepath.Join(base, "events.log"), bin: filepath.Join(base, "bin")}
	gateDir := filepath.Join(base, "gate")
	f.gateDir = gateDir
	for _, d := range []string{f.main, gateDir, f.bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(f.bin, "gh"), ghStub, 0o755)
	f.env = gittest.Env(t, "ZN_LIVE=off", "PICKMAN_FENCE_SPECS=1", "ZN_ACTOR=agent:test effort high",
		"ZN_TRAIN=", "ZN_LIVE_DIR=", "ZN_LIVE_ROOT=", "ZN_LIVE_BIN=", "ZN_LIVE_NO_START=1", "ZN_WORKER=",
		"CLAUDE_CODE_SESSION_ID=", "KIMI_SESSION_ID=", "GROK_SESSION_ID=", "ANTIGRAVITY_CONVERSATION_ID=",
		"F0619_GATE_LOG="+f.gateLog, "F0619_GATE_DIR="+gateDir, "F0619_EVENTS="+f.events, "ZN_PROOF_CACHE=off")
	f.env = setEnv(f.env, "PATH", f.bin+string(os.PathListSeparator)+envOf(f.env, "PATH"))
	f.git(f.main, "init", "-q", "-b", "main")
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	f.write(f.main, "z-nile/check.sh", gateStub, 0o755)
	f.write(f.main, "shared.txt", "one\ntwo\nthree\n", 0o644)
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-q", "-m", "seed")
	f.git(base, "init", "-q", "--bare", "-b", "main", f.origin)
	f.git(f.main, "remote", "add", "origin", f.origin)
	f.git(f.main, "push", "-q", "-u", "origin", "main")
	f.git(f.main, "remote", "set-head", "origin", "main")
	for _, s := range specs {
		f.claim(s)
	}
	for _, s := range specs {
		f.build(s)
	}
	f.git(f.main, "fetch", "-q", "origin")
	return f
}

// claim writes the raft and its issue on main with one active- stamp and publishes them (one ready commit).
func (f *fixture) claim(s raftSpec) {
	f.t.Helper()
	stamp, err := cli.CryptoStamp("active")
	if err != nil {
		f.t.Fatal(err)
	}
	f.rafts[s.K] = s
	raftSh := s.RaftSh
	if raftSh == "" {
		raftSh = "#!/usr/bin/env bash\nexit 0\n"
	}
	order := ""
	for i, id := range s.issues() {
		order += strconv.Itoa(i+1) + ". " + id + "\n"
	}
	f.write(f.main, s.raftDir()+"/"+s.raft()+".md", "---\nid: "+s.raft()+"\nslug: sample-raft-"+strconv.Itoa(s.K)+
		"\ntitle: sample raft "+strconv.Itoa(s.K)+"\nstatus: "+stamp+"\nissues: ["+strings.Join(s.issues(), ", ")+"]\n---\n# "+s.raft()+
		"\n\n## Order & dependencies\n"+order, 0o644)
	f.write(f.main, s.raftDir()+"/check.sh", raftSh, 0o755)
	for _, id := range s.issues() {
		f.write(f.main, s.dirOf(id)+"/"+id+".md", "---\nid: "+id+"\nslug: sample-"+id+
			"\ntype: chore\nrisk: normal\ndesign: ready\nstatus: "+stamp+"\nraft: "+s.raft()+"\ntitle: sample layer "+
			id+"\n---\n"+issueBody(id), 0o644)
		f.write(f.main, s.dirOf(id)+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	}
	if s.Guesses != "" {
		f.write(f.main, s.issueDir()+"/guesses.md", s.Guesses, 0o644)
	}
	if s.Spec != "" {
		f.write(f.main, s.issueDir()+"/acceptance/ok.spec.luau", s.Spec, 0o644)
	}
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-q", "-m", "tracker: ready "+s.raft()+" sample raft "+strconv.Itoa(s.K))
	f.git(f.main, "push", "-q", "origin", "main")
}

// build makes the raft's worktree on its layer: the start commit, the work commit, `zn finish`, an approving final review
// and the trace, pushed.
func (f *fixture) build(s raftSpec) {
	f.t.Helper()
	wt := filepath.Join(f.base, "wt-"+strconv.Itoa(s.K))
	f.git(f.main, "worktree", "add", "-q", "-b", s.layer(), wt, "origin/main")
	f.wt[s.K] = wt
	f.git(wt, "commit", "-q", "--allow-empty", "-m", "tracker: start "+s.raft()+" sample raft "+strconv.Itoa(s.K))
	work := "work-" + strconv.Itoa(s.K) + ".txt"
	f.write(wt, work, "hello "+strconv.Itoa(s.K)+"\n", 0o644)
	paths := make([]string, 0, len(s.Files))
	for p := range s.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		f.write(wt, p, s.Files[p], 0o644)
	}
	f.git(wt, "add", "-A")
	f.git(wt, "commit", "-q", "-m", "wip "+s.raft())
	f.finish(wt, s.issue())
	works := map[string]string{s.issue(): work}
	if s.TwoLayers {
		f.git(wt, "push", "-q", "origin", s.layer())
		f.git(wt, "switch", "-q", "-c", s.topLayer())
		f.git(wt, "commit", "-q", "--allow-empty", "-m", "tracker: start "+s.raft()+" sample raft "+strconv.Itoa(s.K))
		works[s.second()] = "work-" + strconv.Itoa(s.K) + "-2.txt"
		f.write(wt, works[s.second()], "hello again "+strconv.Itoa(s.K)+"\n", 0o644)
		f.git(wt, "add", "-A")
		f.git(wt, "commit", "-q", "-m", "wip "+s.raft()+" layer 2")
		f.finish(wt, s.second())
	}
	review := s.Review
	if review == "" {
		review = "# Review 001\n\nVerdict: approve\n"
	}
	f.write(wt, s.raftDir()+"/final-review-001.md", review, 0o644)
	sha := f.git(wt, "rev-parse", "HEAD")
	if s.StaleTrace {
		sha = "0000000000000000000000000000000000000000"
	}
	claims, sources := "", ""
	for _, id := range s.issues() {
		doc, chk, w := s.dirOf(id)+"/"+id+".md", s.dirOf(id)+"/check.sh", works[id]
		claims += "| " + id + ":P1 | " + doc + ":14 | " + chk + ":2 | " + w + ":1 |\n" +
			"| " + id + ":S1 | " + doc + ":17 | " + chk + ":2 | " + w + ":1 |\n" +
			"| " + id + ":AC1 | " + doc + ":22 | " + chk + ":2 | " + w + ":1 |\n"
		sources += "| " + w + " | " + id + ":P1, " + id + ":S1, " + id + ":AC1 |\n"
	}
	for _, p := range paths {
		if strings.HasSuffix(p, ".watch.txt") { // a watch file is not a source file of the trace
			continue
		}
		sources += "| " + p + " | " + s.issue() + ":S1 |\n"
	}
	f.write(wt, s.raftDir()+"/trace.md", "# Trace: "+s.raft()+"\n\nCommit: "+sha+"\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n"+
		claims+"\n## Source files\n\n| file | claims |\n|---|---|\n"+sources, 0o644)
	f.git(wt, "add", "-A")
	f.git(wt, "commit", "-q", "-m", s.raft()+": final review and trace")
	f.git(wt, "push", "-q", "origin", s.topLayer())
	f.tips[s.K] = f.git(wt, "rev-parse", "HEAD")
}

// finish runs `zn finish <id>` in wt.
func (f *fixture) finish(wt, id string) {
	f.t.Helper()
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: wt, Environ: f.env, Stdout: &out, Stderr: &errBuf}, []string{id}); code != 0 {
		f.t.Fatalf("finish %s: code=%d\n%s\n%s", id, code, out.String(), errBuf.String())
	}
}

// result is what one `zn done` printed and its exit code.
type result struct {
	K      int
	Code   int
	Stdout string
	Stderr string
}

// done runs `zn done <R-id> extra...` for raft k in its worktree as its own process, with env's changes over the fixture's.
func (f *fixture) done(k int, env []string, extra ...string) result {
	f.t.Helper()
	args := append([]string{f.rafts[k].raft()}, extra...)
	e := f.env
	e = setEnv(e, "PICKMAN_DONE_GATE", "1")
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		e = setEnv(e, name, value)
	}
	e = setEnv(e, helperEnv, "1")
	e = setEnv(e, "F0619_HELPER_ARGS", strings.Join(args, "\t"))
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperDone$", "-test.count=1")
	cmd.Dir, cmd.Env = f.wt[k], e
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		code = -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	return result{K: k, Code: code, Stdout: out.String(), Stderr: errBuf.String()}
}

// together runs `zn done` for every raft in ks at once and returns their results in the same order.
func (f *fixture) together(env []string, ks ...int) []result {
	f.t.Helper()
	out := make([]result, len(ks))
	var wg sync.WaitGroup
	for i, k := range ks {
		wg.Add(1)
		go func(i, k int) {
			defer wg.Done()
			out[i] = f.done(k, env)
		}(i, k)
	}
	wg.Wait()
	return out
}

// mainLog is origin's main, newest first: one line per commit, "<sha> <parents...>".
func (f *fixture) mainLog() []string {
	f.t.Helper()
	return strings.Split(f.git(f.origin, "log", "--format=%H %P", "main"), "\n")
}

// originMain is origin's main.
func (f *fixture) originMain() string { return f.git(f.origin, "rev-parse", "main") }

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	return gittest.Run(f.t, dir, f.env, args...)
}

func (f *fixture) tryGit(dir string, args ...string) (string, error) {
	cmd := exec.Command(gittest.RealGit(f.t), args...)
	cmd.Dir, cmd.Env = dir, f.env
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func (f *fixture) write(dir, rel, content string, mode os.FileMode) {
	f.t.Helper()
	writeFile(f.t, filepath.Join(dir, filepath.FromSlash(rel)), content, mode)
}

// elsewhere pushes a commit writing files onto origin's main from a clone of its own (another worker landing).
func (f *fixture) elsewhere(files map[string]string, msg string) string {
	f.t.Helper()
	other := filepath.Join(f.base, "other-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	f.git(f.base, "clone", "-q", f.origin, other)
	for p, c := range files {
		f.write(other, p, c, 0o644)
	}
	f.git(other, "add", "-A")
	f.git(other, "commit", "-q", "-m", msg)
	f.git(other, "push", "-q", "origin", "HEAD:main")
	return f.git(other, "rev-parse", "HEAD")
}

// gateRuns is the gate log's lines that start with prefix.
func (f *fixture) gateRuns(prefix string) []string {
	raw, _ := os.ReadFile(f.gateLog)
	out := make([]string, 0)
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, prefix) {
			out = append(out, line)
		}
	}
	return out
}

func writeFile(t *testing.T, p, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func envOf(env []string, name string) string {
	for _, kv := range env {
		if n, v, _ := strings.Cut(kv, "="); n == name {
			return v
		}
	}
	return ""
}

// setEnv returns env with name set to value, every earlier value of name dropped (commands read the first one).
func setEnv(env []string, name, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if n, _, _ := strings.Cut(kv, "="); n != name {
			out = append(out, kv)
		}
	}
	return append(out, name+"="+value)
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

// release writes the marker a gate-waits-<k>.txt naming name waits for: the test, not another gate, lets that gate go on.
func (f *fixture) release(name string) {
	f.t.Helper()
	writeFile(f.t, filepath.Join(f.gateDir, "started-"+name+"-0"), "", 0o644)
}

// waitFor polls cond every 50 ms until it holds or limit passes (a bounded wait on a condition, never a sleep that hopes).
func waitFor(limit time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return cond()
}

// onGitHub makes origin look like a GitHub remote (so done reconciles pull requests with the fake gh) while git still
// reaches the fixture's bare repository.
func (f *fixture) onGitHub() {
	f.t.Helper()
	url := "https://github.com/zn-fixture/f0619.git"
	for _, dir := range append([]string{f.main}, f.worktrees()...) {
		f.git(dir, "config", "url."+f.origin+".insteadOf", url)
	}
	f.git(f.main, "remote", "set-url", "origin", url)
}

func (f *fixture) worktrees() []string {
	out := make([]string, 0, len(f.wt))
	for _, k := range f.sortedKs() {
		out = append(out, f.wt[k])
	}
	return out
}

func (f *fixture) sortedKs() []int {
	ks := make([]int, 0, len(f.wt))
	for k := range f.wt {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	return ks
}

// logPushes makes origin append "push <old> <new>" to the events log for every update of main.
func (f *fixture) logPushes() {
	f.t.Helper()
	writeFile(f.t, filepath.Join(f.origin, "hooks", "post-receive"), "#!/usr/bin/env bash\nwhile read -r old new ref; do\n"+
		"  if [[ $ref == refs/heads/main ]]; then echo \"push $old $new\" >> '"+f.events+"'; fi\ndone\nexit 0\n", 0o755)
}

// lines is a file's non-empty lines.
func lines(path string) []string {
	raw, _ := os.ReadFile(path)
	out := make([]string, 0)
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

// znlive is the binary check.sh built from the scratch copy of the module under test.
func znlive(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("F0619_ZNLIVE")
	if bin == "" {
		t.Fatal("F0619_ZNLIVE is not set: check.sh builds znlive from the module under test and names it")
	}
	return bin
}

// daemon is one znlive started for a fixture on a named state folder; its git commands are logged.
type daemon struct {
	f      *fixture
	dir    string
	gitLog string
	cmd    *exec.Cmd
	done   chan struct{}
}

// startDaemon starts `znlive serve --dir <named> [--repo-root root] <extra>` with a recording git first on its PATH, waits
// until it answers, and stops it (shutdown, then the wait) when the test ends.
func (f *fixture) startDaemon(root string, env []string, extra ...string) *daemon {
	f.t.Helper()
	d := &daemon{f: f, dir: filepath.Join(f.base, "live-"+strconv.FormatInt(time.Now().UnixNano(), 36)), gitLog: filepath.Join(f.base, "daemon-git.log"), done: make(chan struct{})}
	rec := filepath.Join(f.base, "daemon-bin")
	writeFile(f.t, filepath.Join(rec, "git"), "#!/usr/bin/env bash\nprintf '%s\\t%s\\n' \"$PWD\" \"$*\" >> '"+d.gitLog+"'\nexec '"+gittest.RealGit(f.t)+"' \"$@\"\n", 0o755)
	args := []string{"serve", "--dir", d.dir}
	if root != "" {
		args = append(args, "--repo-root", root)
	}
	args = append(args, "--idle-exit", "120", "--tick-every", "0.3")
	args = append(args, extra...)
	e := setEnv(f.env, "PATH", rec+string(os.PathListSeparator)+envOf(f.env, "PATH"))
	// f0617's bus sync is not this ticket's: off, so it neither fetches nor pushes (its local refs/zn/* writes are
	// allowed by daemonWrites)
	e = setEnv(e, "ZN_LIVE_BUS_SYNC", "off")
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		e = setEnv(e, name, value)
	}
	d.cmd = exec.Command(znlive(f.t), args...)
	d.cmd.Dir, d.cmd.Env = f.base, e
	var out bytes.Buffer
	d.cmd.Stdout, d.cmd.Stderr = &out, &out
	if err := d.cmd.Start(); err != nil {
		f.t.Fatalf("znlive serve: %v", err)
	}
	go func() { _ = d.cmd.Wait(); close(d.done) }()
	f.t.Cleanup(func() {
		_, _ = d.live("shutdown")
		select {
		case <-d.done:
		case <-time.After(15 * time.Second):
			_ = d.cmd.Process.Kill()
			<-d.done
			f.t.Errorf("znlive did not stop on shutdown within 15 s:\n%s", out.String())
		}
	})
	exited := func() bool {
		select {
		case <-d.done:
			return true
		default:
			return false
		}
	}
	if !waitFor(15*time.Second, func() bool {
		if exited() {
			return true
		}
		_, err := d.live("status")
		return err == nil
	}) || exited() {
		f.t.Fatalf("znlive serve %s did not answer (it exited, or 15 s passed):\n%s", strings.Join(args, " "), out.String())
	}
	return d
}

// live runs `znlive <op> --dir <d.dir> args...` and returns its stdout (an error for a non-zero exit, carrying the code).
func (d *daemon) live(op string, args ...string) (string, error) {
	out, _, err := d.liveCode(op, args...)
	return out, err
}

func (d *daemon) liveCode(op string, args ...string) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, znlive(d.f.t), append([]string{op, "--dir", d.dir}, args...)...)
	cmd.Dir, cmd.Env = d.f.base, d.f.env
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		code = -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		return out.String(), code, fmt.Errorf("znlive %s: exit %d: %s%s", op, code, out.String(), errBuf.String())
	}
	return out.String(), code, nil
}

// env is what a `zn done` needs to land through this daemon.
func (d *daemon) env() []string {
	return []string{"ZN_LIVE=", "ZN_LIVE_DIR=" + d.dir, "ZN_LIVE_BIN=" + znlive(d.f.t), "ZN_LIVE_NO_START=1", "ZN_TRAIN="}
}

// slot is one slot as train-status prints it.
type slot struct {
	Raft   string `json:"raft"`
	Slot   string `json:"slot"`
	State  string `json:"state"`
	Gen    int64  `json:"gen"`
	Base   string `json:"base"`
	Bind   string `json:"bind"`
	Spec   string `json:"spec"`
	Error  string `json:"error"`
	LandMs *int64 `json:"land_ms"`
}

// trainStatus is train-status's one JSON object.
type trainStatus struct {
	OK      bool   `json:"ok"`
	Queue   []slot `json:"queue"`
	History []slot `json:"history"`
}

func (d *daemon) status() trainStatus {
	d.f.t.Helper()
	out, err := d.live("train-status")
	if err != nil {
		d.f.t.Fatalf("train-status: %v", err)
	}
	var st trainStatus
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(out)), &st); jerr != nil {
		d.f.t.Fatalf("train-status printed no JSON object: %v\n%s", jerr, out)
	}
	return st
}

// queued reports whether raft holds a slot in the queue (any state).
func (st trainStatus) queued(raft string) bool {
	for _, s := range st.Queue {
		if s.Raft == raft {
			return true
		}
	}
	return false
}

// ended is raft's newest slot in the history ("" state when it has none).
func (st trainStatus) ended(raft string) slot {
	for i := len(st.History) - 1; i >= 0; i-- {
		if st.History[i].Raft == raft {
			return st.History[i]
		}
	}
	return slot{}
}

// gitCommands is every git command the daemon ran: its arguments, one entry each.
func (d *daemon) gitCommands() []string {
	out := make([]string, 0)
	for _, l := range lines(d.gitLog) {
		_, args, _ := strings.Cut(l, "\t")
		out = append(out, args)
	}
	return out
}

// async starts `zn done` for raft k in the background; wait returns its result.
func (f *fixture) async(k int, env []string, extra ...string) func() result {
	ch := make(chan result, 1)
	go func() { ch <- f.done(k, env, extra...) }()
	return func() result { return <-ch }
}

// firstParent is the first parent of commit sha in repository dir.
func (f *fixture) firstParent(sha string) string { return f.git(f.origin, "rev-parse", sha+"^1") }

// parents is the parents of sha on origin.
func (f *fixture) parents(sha string) []string {
	return strings.Fields(f.git(f.origin, "log", "-1", "--format=%P", sha))
}

// bindOf is the commit on origin's main whose subject is "<raft>: bind ...", "" when there is none.
func (f *fixture) bindOf(raft string) string {
	for _, l := range strings.Split(f.git(f.origin, "log", "--first-parent", "--format=%H %s", "main"), "\n") {
		sha, subj, _ := strings.Cut(l, " ")
		if strings.HasPrefix(subj, raft+": bind ") {
			return sha
		}
	}
	return ""
}

// onMain reports whether sha is reachable from origin's main.
func (f *fixture) onMain(sha string) bool {
	_, err := f.tryGit(f.origin, "merge-base", "--is-ancestor", sha, "main")
	return err == nil
}

// daemonWrites is every git command the daemon ran that writes a ref, the index, a working tree or the configuration, or
// talks to a remote to change it (forbiddenForDaemon), except one whose every named ref is f0617's bus state
// (refs/zn/state/*, refs/zn/remote/*): the train itself writes only objects and reads origin with ls-remote.
func (d *daemon) daemonWrites() []string {
	out := make([]string, 0)
	for _, c := range d.gitCommands() {
		if forbiddenForDaemon[subcommand(c)] && !onlyBusRefs(c) {
			out = append(out, c)
		}
	}
	return out
}

// onlyBusRefs reports whether a logged git argument line names at least one ref and every ref it names (in an argument,
// a refspec's either side or an option's value) is under refs/zn/state/ or refs/zn/remote/.
func onlyBusRefs(args string) bool {
	refs := 0
	for _, field := range strings.Fields(args) {
		for _, part := range strings.FieldsFunc(field, func(r rune) bool { return r == ':' || r == '=' }) {
			part = strings.TrimPrefix(part, "+")
			if !strings.HasPrefix(part, "refs/") && part != "HEAD" {
				continue
			}
			refs++
			if !strings.HasPrefix(part, "refs/zn/state/") && !strings.HasPrefix(part, "refs/zn/remote/") {
				return false
			}
		}
	}
	return refs > 0
}

// snapshot is what no daemon may change in a fixture: the main clone's branches, remote-tracking refs, HEAD, working
// tree, index and local configuration, and origin's branches, tags and configuration (f0617's refs/zn/* are not in it).
func (f *fixture) snapshot() string {
	f.t.Helper()
	return strings.Join([]string{
		f.git(f.main, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/remotes", "refs/tags"),
		f.git(f.main, "rev-parse", "HEAD"),
		f.git(f.main, "status", "--porcelain", "--untracked-files=all"),
		f.git(f.main, "config", "--local", "--list"),
		f.git(f.origin, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags"),
		f.git(f.origin, "config", "--local", "--list"),
	}, "\n--\n")
}
