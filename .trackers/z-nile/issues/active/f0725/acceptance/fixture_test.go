package f0725_acceptance_test

// Shared black-box fixture for f0725's acceptance tests: compiles ./cmd/zn once, sets up a throwaway tracker repository with
// its own bare origin, isolated HOME, fake claude CLI, and check-run marker (PICKMAN_FENCE_SPECS=1), all under TMPDIR inside
// z-nile/.cache. Nothing here modifies the real repository; repoFile reads z-nile/skills/zz-rules/SKILL.md read-only.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtZn   string
	buildErr  string
)

func goModuleRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(filepath.Dir(goModuleRoot(t)))
}

func repoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

// buildZn returns ZN_F0725_STUB_ZN if set (used for prep stub-fixture sanity checks), otherwise compiles ./cmd/zn once.
func buildZn(t *testing.T) string {
	t.Helper()
	if stub := os.Getenv("ZN_F0725_STUB_ZN"); stub != "" {
		return stub
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0725-zn-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		bin := filepath.Join(dir, "zn-bin")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = goModuleRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			buildErr = "go build ./cmd/zn: " + err.Error() + "\n" + out.String()
			return
		}
		builtZn = bin
	})
	if buildErr != "" {
		t.Fatal(buildErr)
	}
	return builtZn
}

const (
	dreamSpendHeader = "when\tsubject\tadded\tremoved\tminutes\trecords\ttokens\tmodel\twall\tcpu\tai\ttest\tcost_usd\tunmeasured"
	dreamLogRef      = "refs/heads/dream-log"
	dreamSpendPath   = "z-nile/dream/spend.tsv"

	fixtureModels = `[dispatch]
auto_merge = []
stall_seconds = 60
tool_seconds = 60

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.agy]
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

	agentsDoc = "# demo\n" +
		"Run `./zn sync` first and read `z-nile/skills/zz-demo/SKILL.md`.\n" +
		"Every reviewer runs once per raft.\n"
	readmeDoc = "# z-nile\nThere is no per-layer code review.\n5. **z-work**: one final review of the stack.\n"
	skillDoc  = "# zz-demo\nEvery reviewer runs once per layer.\n"
	acSh      = "#!/usr/bin/env bash\nfinish() { exit 0; }\n"
	pairsAns  = "### C1\nA: AGENTS.md:3\nB: z-nile/skills/zz-demo/SKILL.md:2\nWhy: per raft vs per layer.\n" +
		"```diff\n-Every reviewer runs once per layer.\n+Every reviewer runs once per raft.\n```\n"
)

var systemTools = []string{"git", "bash", "sh", "env", "id", "cat", "mkdir", "find", "sort", "sed", "touch", "rm", "tr", "ls",
	"dirname", "basename", "head", "tail", "grep", "awk", "uname", "mktemp", "date", "wc", "sleep", "cut", "printf",
	"cp", "mv", "chmod", "ln", "readlink", "realpath", "stat", "true", "false", "sandbox-exec", "ps", "xargs", "tee", "shasum",
	"sha256sum", "expr", "test", "pwd", "nice", "timeout", "getconf"}

type fixture struct {
	t      *testing.T
	tmp    string
	origin string
	main   string
	home   string
	stubs  string
	tools  string
	log    string
	ctl    string
	zn     string
	now    time.Time
}

func physical(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if tmp := os.Getenv("TMPDIR"); !strings.Contains(filepath.ToSlash(tmp), "/.cache/") {
		t.Fatalf("run these tests through check.sh: TMPDIR (%q) must lie inside the checkout's .cache", tmp)
	}
	y, m, d := time.Now().Date()
	f := &fixture{t: t, zn: buildZn(t), now: time.Date(y, m, d, 12, 0, 0, 0, time.Local)}
	f.tmp = physical(t, t.TempDir())
	f.origin = filepath.Join(f.tmp, "origin.git")
	f.main = filepath.Join(f.tmp, "main")
	f.home = filepath.Join(f.tmp, "home")
	f.stubs = filepath.Join(f.tmp, "stubs")
	f.tools = filepath.Join(f.tmp, "tools")
	f.log = filepath.Join(f.tmp, "log")
	f.ctl = filepath.Join(f.tmp, "ctl")
	for _, dir := range []string{f.home, f.stubs, f.tools, f.log, f.ctl} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var lookup []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir != "" && !strings.HasSuffix(filepath.ToSlash(filepath.Clean(dir)), "/z-nile/bin") {
			lookup = append(lookup, dir)
		}
	}
	for _, name := range systemTools {
		for _, dir := range lookup {
			p := filepath.Join(dir, name)
			st, err := os.Stat(p)
			if err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
				continue
			}
			if real, err := filepath.EvalSymlinks(p); err == nil && !strings.Contains(real, string(os.PathSeparator)+".cache"+string(os.PathSeparator)) {
				_ = os.Symlink(p, filepath.Join(f.tools, name))
			}
			break
		}
	}
	if _, err := os.Lstat(filepath.Join(f.tools, "git")); err != nil {
		t.Fatal("no git on PATH outside z-nile/bin")
	}
	f.must(f.tmp, "git", "init", "-q", "--bare", "-b", "main", f.origin)
	f.must(f.tmp, "git", "clone", "-q", f.origin, f.main)
	f.must(f.main, "git", "config", "user.name", "f0725-test")
	f.must(f.main, "git", "config", "user.email", "f0725-test@example.invalid")
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	f.write(f.main, ".trackers/next", "issue 900 quiet-copper-falcon\nraft 900 quiet-copper-falcon\n", 0o644)
	f.write(f.main, ".trackers/z-nile/rafts/.gitkeep", "", 0o644)
	f.write(f.main, ".trackers/z-nile/issues/.gitkeep", "", 0o644)
	f.write(f.main, "z-nile/lib/fence.sh", repoFile(t, "z-nile/lib/fence.sh"), 0o755)
	f.write(f.main, "z-nile/lib/ac.sh", acSh, 0o755)
	f.write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	f.write(f.main, "zn", "#!/usr/bin/env bash\nexec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	f.write(f.main, ".models.toml", fixtureModels, 0o644)
	f.write(f.main, "AGENTS.md", agentsDoc, 0o644)
	f.write(f.main, "z-nile/README.md", readmeDoc, 0o644)
	f.write(f.main, "z-nile/skills/zz-demo/SKILL.md", skillDoc, 0o644)
	f.write(f.main, ".gitignore", ".cache/\n", 0o644)
	f.commitPushAt("seed fixture", f.now.Add(-48*time.Hour))
	return f
}

func (f *fixture) cleanEnv(extra ...string) []string {
	strip := map[string]bool{
		"ZN_DREAM_NOW": true, "ZN_DREAM_PUSH": true, "ZN_F0725_STUB_ZN": true,
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true, "CURSOR_AGENT": true, "GROK_SESSION_ID": true,
		"KIMI_SESSION_ID": true, "KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_APPROVE_SESSION": true, "ZN_HEADLESS": true, "ZN_WORKER": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true, "ZN_AGENT_TOKEN_FILE": true,
		"GH_TOKEN": true, "GITHUB_TOKEN": true, "GH_CONFIG_DIR": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true,
		"ZN_LIVE_BIN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true, "ZN_TOP": true, "ZN_CWD": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "PICKMAN_PUBLISH": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_LAND_GATE": true, "PICKMAN_WATCH_NET": true, "AC_LIST": true, "ZN_CLI": true, "HOME": true,
		"XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true, "XDG_DATA_HOME": true,
	}
	out := make([]string, 0, 64)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || k == "PATH" || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") ||
			strings.HasPrefix(k, "PICKMAN_FENCE_") || strings.HasPrefix(k, "GIT_AUTHOR_") || strings.HasPrefix(k, "GIT_COMMITTER_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"PATH="+f.stubs+string(os.PathListSeparator)+f.tools,
		"ZN_DREAM_NOW="+f.now.Format(time.RFC3339),
		"HOME="+f.home,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+f.tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_GO_BIN="+f.zn,
		"ZN_PREBUILT_ZN="+f.zn,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_FENCE_SPECS=1",
	)
	return append(out, extra...)
}

func (f *fixture) write(base, rel, body string, mode os.FileMode) {
	f.t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) run(dir string, extra []string, name string, args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if name == "zn" {
		name = f.zn
	} else if !strings.Contains(name, "/") {
		found := ""
		for _, d := range []string{f.stubs, f.tools} {
			if st, err := os.Stat(filepath.Join(d, name)); err == nil && !st.IsDir() {
				found = filepath.Join(d, name)
				break
			}
		}
		if found == "" {
			f.t.Fatalf("%s is not on the fixture's PATH", name)
		}
		name = found
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(extra...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			f.t.Fatalf("%s %v: %v", name, args, err)
		}
		code = ee.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func (f *fixture) must(dir, name string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(dir, nil, name, args...)
	if code != 0 {
		f.t.Fatalf("%s %v exited %d:\n%s\n%s", name, args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func (f *fixture) mustEnv(dir string, extra []string, name string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(dir, extra, name, args...)
	if code != 0 {
		f.t.Fatalf("%s %v exited %d:\n%s\n%s", name, args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func gitDate(when time.Time) []string {
	d := when.Format(time.RFC3339)
	return []string{"GIT_AUTHOR_DATE=" + d, "GIT_COMMITTER_DATE=" + d}
}

func (f *fixture) commitPushAt(msg string, when time.Time) string {
	f.t.Helper()
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(when), "git", "commit", "-q", "--allow-empty", "-m", msg)
	f.must(f.main, "git", "push", "-q", "origin", "HEAD:main")
	return f.must(f.main, "git", "rev-parse", "HEAD")
}

func (f *fixture) commitPush(msg string) string {
	return f.commitPushAt(msg, f.now.Add(-time.Minute))
}

func (f *fixture) seedItem(id string, done bool, files map[string]string) {
	f.t.Helper()
	typ := "feature"
	switch id[0] {
	case 'd':
		typ = "defect"
	case 'c':
		typ = "chore"
	}
	dir := ".trackers/z-nile/issues/"
	if done {
		dir += "done/"
	}
	dir += id
	doc := "---\nid: " + id + "\ntype: " + typ + "\ntitle: Demo " + id + "\nslug: demo-" + strings.ToLower(id) +
		"\nraft: \ndepends_on: []\ntributary:\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-11-01\n" +
		"idea: challenged\nstatus: new-quiet-copper-falcon\n---\n\n# " + id + ": Demo " + id + "\n\n## Open to the human\nnone\n"
	f.write(f.main, dir+"/"+id+".md", doc, 0o644)
	f.write(f.main, dir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	for name, body := range files {
		f.write(f.main, dir+"/"+name, body, 0o644)
	}
}

func (f *fixture) refsExcludingDreamLog() string {
	f.t.Helper()
	filter := func(out string) string {
		var kept []string
		for _, line := range strings.Split(out, "\n") {
			if line == "" || strings.HasSuffix(line, "\t"+dreamLogRef) || strings.HasSuffix(line, "\trefs/remotes/origin/dream-log") {
				continue
			}
			kept = append(kept, line)
		}
		return strings.Join(kept, "\n")
	}
	return filter(f.must(f.main, "git", "for-each-ref")) + "\n---\n" +
		filter(f.must(f.main, "git", "--git-dir", f.origin, "for-each-ref")) + "\n---\n" +
		f.must(f.main, "git", "status", "--porcelain")
}

func (f *fixture) treeOutsideCache() string {
	f.t.Helper()
	var b strings.Builder
	err := filepath.Walk(f.main, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(f.main, p)
		if info.IsDir() && (rel == ".git" || rel == ".cache") {
			return filepath.SkipDir
		}
		if !info.IsDir() {
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			b.WriteString(rel + "\t" + info.Mode().String() + "\t" + string(raw) + "\n\x00")
		} else {
			b.WriteString(rel + "/\n\x00")
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return b.String()
}

func (f *fixture) today() string { return f.now.Format("2006-01-02") }

func (f *fixture) dreamAt(when time.Time, extra []string, args ...string) (localReport, out, errOut string, code int) {
	f.t.Helper()
	env := append([]string{"ZN_DREAM_NOW=" + when.Format(time.RFC3339)}, extra...)
	out, errOut, code = f.run(f.main, env, "zn", append([]string{"dream"}, args...)...)
	raw, err := os.ReadFile(filepath.Join(f.main, ".cache", "dream", when.Format("2006-01-02")+".md"))
	if err == nil {
		localReport = string(raw)
	}
	return localReport, out, errOut, code
}

func (f *fixture) mustDreamAt(when time.Time, extra []string, args ...string) (localReport, out, errOut string) {
	f.t.Helper()
	localReport, out, errOut, code := f.dreamAt(when, extra, args...)
	if code != 0 || localReport == "" {
		f.t.Fatalf("zn dream %v exited %d (report %d bytes):\n%s\n%s", args, code, len(localReport), out, errOut)
	}
	return localReport, out, errOut
}

func (f *fixture) gitShow(revPath string) string {
	f.t.Helper()
	out, errOut, code := f.run(f.main, nil, "git", "show", revPath)
	if code != 0 {
		f.t.Fatalf("git show %s exited %d:\n%s\n%s", revPath, code, out, errOut)
	}
	return out
}

func encoded(p string) string { return strings.NewReplacer("/", "-", ".", "-").Replace(p) }

func (f *fixture) session(dir, name string, lines ...string) string {
	f.t.Helper()
	p := filepath.Join(f.home, ".claude", "projects", encoded(dir), name+".jsonl")
	f.write(filepath.Dir(p), filepath.Base(p), strings.Join(lines, "\n")+"\n", 0o644)
	return p
}

func userTurn(when time.Time, content any) string {
	o := map[string]any{
		"type":        "user",
		"timestamp":   when.UTC().Format("2006-01-02T15:04:05.000Z"),
		"entrypoint":  "cli",
		"isSidechain": false,
		"message":     map[string]any{"role": "user", "content": content},
	}
	b, _ := json.Marshal(o)
	return string(b)
}

func reworkText(when time.Time, guess, owner string) string {
	return fmt.Sprintf("# rework\n\n## W1 (design, %s)\n- guess: %s\n- rejected: %s\n- owner: %s\n",
		when.UTC().Format("2006-01-02T15:04:05Z"), guess, strings.Repeat("ab", 32), owner)
}

func streamResult(text string, hasCost bool, cost float64) string {
	usage := map[string]any{"input_tokens": 100, "output_tokens": 25}
	turn, _ := json.Marshal(map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"id":      "m1",
			"usage":   usage,
			"content": []any{map[string]any{"type": "text", "text": text}},
		},
	})
	resObj := map[string]any{
		"type":     "result",
		"subtype":  "success",
		"is_error": false,
		"result":   text,
		"usage":    usage,
	}
	if hasCost {
		resObj["total_cost_usd"] = cost
	}
	res, _ := json.Marshal(resObj)
	return string(turn) + "\n" + string(res) + "\n"
}

func (f *fixture) fakeClaude(answer string) {
	f.t.Helper()
	f.write(f.ctl, "answer.jsonl", answer, 0o644)
	script := "#!/bin/sh\n" +
		"cat '" + f.ctl + "/answer.jsonl'\n"
	f.write(f.stubs, "claude", script, 0o755)
}

func parseTSV(t *testing.T, text string) (header string, rows []map[string]string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) == 0 || lines[0] == "" {
		t.Fatalf("empty spend.tsv")
	}
	header = lines[0]
	cols := strings.Split(header, "\t")
	for i, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		if len(fields) != len(cols) {
			t.Fatalf("spend.tsv row %d has %d columns, want %d: %q", i+1, len(fields), len(cols), line)
		}
		m := make(map[string]string, len(cols))
		for j, c := range cols {
			m[c] = fields[j]
		}
		rows = append(rows, m)
	}
	return header, rows
}

func hasFlag(csv, flag string) bool {
	if csv == "" {
		return false
	}
	for _, f := range strings.Split(csv, ",") {
		if strings.TrimSpace(f) == flag {
			return true
		}
	}
	return false
}

// lcsDiff computes exact added and removed line counts for small test reports.
func lcsDiff(prev, next string) (added, removed int) {
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		s = strings.TrimSuffix(s, "\n")
		return strings.Split(s, "\n")
	}
	a, b := split(prev), split(next)
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	lcs := dp[0][0]
	return m - lcs, n - lcs
}

func splitLinesCount(s string) int {
	if s == "" {
		return 0
	}
	return len(strings.Split(strings.TrimSuffix(s, "\n"), "\n"))
}

func sortCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
