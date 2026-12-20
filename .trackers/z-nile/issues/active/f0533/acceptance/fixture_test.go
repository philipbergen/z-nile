package f0533_acceptance_test

// Shared fixture for f0533's acceptance tests: a built zn and a throwaway tracker repository with its own bare origin, a home
// folder of its own (HOME) and fake CLIs, all under the test's temporary folder, which check.sh points into z-nile/.cache.
// Every zn run is marked as inside a check run (PICKMAN_FENCE_SPECS=1), where dream may start only a program under the
// checkout's .cache. Nothing here reads or writes the real repository except the read-only file reads of repoFile.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// goModuleRoot finds z-nile/go from ZN_ROOT or from the working directory (check.sh runs the tests from z-nile/go).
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

// repoRoot is the checkout's top (z-nile/go's grandparent).
func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(filepath.Dir(goModuleRoot(t)))
}

// repoFile reads a file of the checkout, read only.
func repoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

// buildZn builds ./cmd/zn once per test binary into a temporary folder.
func buildZn(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0533-zn-")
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

type fixture struct {
	t     *testing.T
	tmp   string // physical
	main  string // the fixture's main checkout (physical)
	home  string // HOME of every run
	zn    string
	stubs string // first on PATH: the fake CLIs
	tools string // second and last on PATH: links to the system tools zn and the fakes need, and nothing else
	log   string // what the fakes record
	ctl   string // what the fakes are told
	now   time.Time
}

// systemTools are the programs zn, git and the fake scripts run; no scheduler and no model CLI is among them.
var systemTools = []string{"git", "bash", "sh", "env", "id", "cat", "mkdir", "find", "sort", "sed", "touch", "rm", "tr", "ls",
	"dirname", "basename", "head", "tail", "grep", "awk", "uname", "mktemp", "date", "wc", "perl", "sleep", "cut", "printf",
	"cp", "mv", "chmod", "ln", "readlink", "realpath", "stat", "true", "false", "sandbox-exec", "ps", "xargs", "tee", "shasum",
	"sha256sum", "expr", "test", "pwd", "nice", "timeout", "getconf"}

// forbiddenTools must never resolve through the fixture's PATH except to a fake in the stubs folder.
var forbiddenTools = []string{"launchctl", "crontab", "claude", "agy", "grok", "cursor-agent", "agent", "kimi", "gemini", "codex"}

// physical resolves every link of p.
func physical(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// cleanEnv is the environment every command of the fixture runs in: no agent, dispatch, live, fence, CLI or git override of the
// caller, git fenced at the fixture's folder, no network transport, the fixture's zn, its HOME, and the check-run mark.
func (f *fixture) cleanEnv(extra ...string) []string {
	strip := map[string]bool{
		"ZN_DREAM_NOW": true,
		"CLAUDECODE":   true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true, "CURSOR_AGENT": true, "GROK_SESSION_ID": true,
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

// run runs name in dir with the fixture's environment and returns stdout, stderr and the exit code.
func (f *fixture) run(dir string, extra []string, name string, args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if name == "zn" {
		name = f.zn
	} else if !strings.Contains(name, "/") {
		// exec.Command looks a bare name up on the test's own PATH, where a dispatched step puts z-nile/bin's git wrapper
		// first; the fixture's commands are found on the fixture's PATH only (review 002 F4)
		found := ""
		for _, d := range []string{f.stubs, f.tools} {
			if st, err := os.Stat(filepath.Join(d, name)); err == nil && !st.IsDir() {
				found = filepath.Join(d, name)
				break
			}
		}
		if found == "" {
			f.t.Fatalf("%s is not on the fixture's PATH (%s, %s)", name, f.stubs, f.tools)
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

// must runs a command that has to succeed and returns its trimmed stdout.
func (f *fixture) must(dir, name string, args ...string) string {
	f.t.Helper()
	return f.mustEnv(dir, nil, name, args...)
}

func (f *fixture) mustEnv(dir string, extra []string, name string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(dir, extra, name, args...)
	if code != 0 {
		f.t.Fatalf("%s %v exited %d:\n%s\n%s", name, args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func (f *fixture) write(dir, rel, content string, mode os.FileMode) {
	f.t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		f.t.Fatal(err)
	}
}

const (
	acSh = "#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_f=0\n" +
		"check() { local l=\"$1\"; shift; if \"$@\"; then echo \"PASS  $l\"; else echo \"FAIL  $l\"; _f=1; fi; }\nfinish() { exit $_f; }\n"
	issueCheck = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: demo holds\" true\nfinish\n"

	// fixtureModels is f0529's fixture text, which every .models.toml reader accepts (all activity tables); the audit reads
	// design-review's max_tokens and claude's light alias from it.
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

	// The instruction docs. AGENTS.md:2 names an unknown subcommand, :3 a dead path; :5 is fenced, :7 planned, :8 holds a
	// placeholder, a .cache path and an ignored path; :9 and zz-demo's SKILL.md:2 contradict each other. README.md:3 is the
	// line the seed replaces.
	agentsDoc = "# demo\n" +
		"Run `./zn sync` first, then `./zn nosuchcmd` and read `z-nile/skills/zz-demo/SKILL.md`.\n" +
		"The gate is `z-nile/check.sh` and the old one was `z-nile/gone.sh`.\n" +
		"```\n" +
		"`z-nile/fenced-gone.sh`\n" +
		"```\n" +
		"Planned: `z-nile/planned-gone.sh` *captured*\n" +
		"Examples `z-nile/engine/x.luau`, `z-nile/.cache/run.log` and `z-nile/ignored-out/log.txt`.\n" +
		"Every reviewer runs once per raft.\n"
	readmeDoc = "# z-nile\nThere is no per-layer code review.\n5. **z-work**: one final review of the stack.\nReviews: see `z-nile/skills/zz-demo/SKILL.md`.\n"
	skillDoc  = "# zz-demo\nEvery reviewer runs once per layer.\n"
)

// newFixture seeds a tracker repository (projects.toml, the counter, the docs, a lesson, the stubs the engine reads) and pushes
// it to its own bare origin.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	if tmp := os.Getenv("TMPDIR"); !strings.Contains(filepath.ToSlash(tmp), "/.cache/") {
		t.Fatalf("run these tests through check.sh: TMPDIR (%q) must lie inside the checkout's .cache, where only fakes may start", tmp)
	}
	y, m, d := time.Now().Date()
	// the run's clock, handed to zn as ZN_DREAM_NOW: noon today, so no run crosses midnight
	f := &fixture{t: t, zn: buildZn(t), now: time.Date(y, m, d, 12, 0, 0, 0, time.Local)}
	f.tmp = physical(t, t.TempDir())
	f.home = filepath.Join(f.tmp, "home")
	f.stubs = filepath.Join(f.tmp, "stubs")
	f.tools = filepath.Join(f.tmp, "tools")
	f.log = filepath.Join(f.tmp, "log")
	f.ctl = filepath.Join(f.tmp, "ctl")
	for _, d := range []string{f.home, f.stubs, f.tools, f.log, f.ctl} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// the plain tools come from the caller's PATH without z-nile/bin, whose git wrapper needs the dispatcher's ZN_REAL_GIT
	var lookup []string
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if d != "" && !strings.HasSuffix(filepath.ToSlash(filepath.Clean(d)), "/z-nile/bin") {
			lookup = append(lookup, d)
		}
	}
	for _, name := range systemTools {
		for _, d := range lookup {
			p := filepath.Join(d, name)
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
		t.Fatal("no git on PATH outside z-nile/bin to link into the fixture's tools")
	}
	f.noRealTools()
	for _, name := range []string{"open", "xdg-open"} {
		f.write(f.stubs, name, "#!/bin/sh\nexit 0\n", 0o755)
	}
	origin := filepath.Join(f.tmp, "origin.git")
	f.main = filepath.Join(f.tmp, "main")
	f.must(f.tmp, "git", "init", "-q", "--bare", "-b", "main", origin)
	f.must(f.tmp, "git", "clone", "-q", origin, f.main)
	f.must(f.main, "git", "config", "user.name", "f0533-test")
	f.must(f.main, "git", "config", "user.email", "f0533-test@example.invalid")
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	f.write(f.main, ".trackers/next", "issue 900 quiet-copper-falcon\nraft 900 quiet-copper-falcon\n", 0o644)
	f.write(f.main, ".trackers/z-nile/rafts/.gitkeep", "", 0o644)
	f.write(f.main, ".trackers/z-nile/issues/.gitkeep", "", 0o644)
	// doctor.Checking sources z-nile/lib/fence.sh in the root it checks: the fixture carries the real one
	f.write(f.main, "z-nile/lib/fence.sh", repoFile(t, "z-nile/lib/fence.sh"), 0o755)
	f.write(f.main, "z-nile/lib/ac.sh", acSh, 0o755)
	f.write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	f.write(f.main, "zn", "#!/usr/bin/env bash\nexec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	f.write(f.main, "z-nile/templates/issue/doc.md", "---\nid: {{ID}}\n---\n", 0o644)
	f.write(f.main, "z-nile/templates/issue/check.sh", "#!/usr/bin/env bash\n", 0o755)
	f.write(f.main, "z-nile/templates/raft/doc.md", "---\nid: {{ID}}\n---\n", 0o644)
	f.write(f.main, "z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\n", 0o755)
	f.write(f.main, "z-nile/templates/prompt.md", "# Prompt {{RAFT_ID}}\n", 0o644)
	f.write(f.main, "z-nile/engine/.gitkeep", "", 0o644)
	f.write(f.main, ".models.toml", fixtureModels, 0o644)
	f.write(f.main, "AGENTS.md", agentsDoc, 0o644)
	f.write(f.main, "z-nile/README.md", readmeDoc, 0o644)
	f.write(f.main, "z-nile/skills/zz-demo/SKILL.md", skillDoc, 0o644)
	f.write(f.main, "z-nile/skills/zz-demo/lessons/demo-lesson.md", "# demo lesson\n", 0o644)
	f.write(f.main, "z-nile/a.go", "package a\n", 0o644)
	f.write(f.main, "z-nile/b.go", "package b\n", 0o644)
	f.write(f.main, ".gitignore", ".cache/\nignored-out/\n", 0o644)
	f.commitPushAt("seed fixture", f.now.Add(-60*24*time.Hour))
	return f
}

// noRealTools keeps systemTools honest: it fails the test when a scheduler or a model CLI is linked into the tools folder,
// the only place on the fixture's PATH besides the fakes.
func (f *fixture) noRealTools() {
	f.t.Helper()
	for _, name := range forbiddenTools {
		if _, err := os.Lstat(filepath.Join(f.tools, name)); err == nil {
			f.t.Fatalf("%s is linked into the fixture's tools: only a fake in the stubs folder may answer to it", name)
		}
	}
}

// itemDoc renders a minimal document of item id; front adds frontmatter lines (such as "fixes: [c0101]").
func itemDoc(id, front string) string {
	typ := "feature"
	switch id[0] {
	case 'd':
		typ = "defect"
	case 'c':
		typ = "chore"
	}
	if front != "" && !strings.HasSuffix(front, "\n") {
		front += "\n"
	}
	return "---\nid: " + id + "\ntype: " + typ + "\ntitle: Demo " + id + "\nslug: demo-" + strings.ToLower(id) +
		"\nraft: \ndepends_on: []\n" + front + "tributary:\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-11-01\n" +
		"idea: challenged\nstatus: new-quiet-copper-falcon\n---\n\n# " + id + ": Demo " + id + "\n\n## Open to the human\nnone\n"
}

// itemDir is the folder of an item: done says whether it is in done/.
func itemDir(id string, done bool) string {
	kind := "issues"
	if id[0] == 'R' {
		kind = "rafts"
	}
	d := ".trackers/z-nile/" + kind + "/"
	if done {
		d += "done/"
	}
	return d + id
}

// seedItem writes item id's document (and an issue's check.sh) in its folder; files are more files of that folder.
func (f *fixture) seedItem(id string, done bool, front string, files map[string]string) {
	f.t.Helper()
	dir := itemDir(id, done)
	f.write(f.main, dir+"/"+id+".md", itemDoc(id, front), 0o644)
	if id[0] != 'R' {
		f.write(f.main, dir+"/check.sh", issueCheck, 0o755)
	}
	for name, body := range files {
		f.write(f.main, dir+"/"+name, body, 0o644)
	}
}

// gitDate is the environment that dates a commit at when.
func gitDate(when time.Time) []string {
	d := when.Format(time.RFC3339)
	return []string{"GIT_AUTHOR_DATE=" + d, "GIT_COMMITTER_DATE=" + d}
}

// commitPushAt commits everything in the fixture's main, dated when, and pushes it to origin/main; it returns the commit.
func (f *fixture) commitPushAt(msg string, when time.Time) string {
	f.t.Helper()
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(when), "git", "commit", "-q", "--allow-empty", "-m", msg)
	f.must(f.main, "git", "push", "-q", "origin", "HEAD:main")
	return f.must(f.main, "git", "rev-parse", "HEAD")
}

// commitPush commits and pushes now.
func (f *fixture) commitPush(msg string) string { return f.commitPushAt(msg, f.now.Add(-time.Minute)) }

// moveToDone moves an item's folder from the backlog to done/ (staged, not committed).
func (f *fixture) moveToDone(id string) {
	f.t.Helper()
	f.moveTree(itemDir(id, false), itemDir(id, true))
}

// moveTree moves a tracked folder (staged, not committed), making the target's parent first.
func (f *fixture) moveTree(from, to string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(f.main, filepath.FromSlash(to))), 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.must(f.main, "git", "mv", from, to)
}

// originMain is the commit origin's main names.
func (f *fixture) originMain() string {
	f.t.Helper()
	return f.must(f.main, "git", "--git-dir", filepath.Join(f.tmp, "origin.git"), "rev-parse", "main")
}

// treeOutsideCache lists every file under the fixture's main outside .git and .cache, with its mode and content.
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

// refs is every ref of the fixture's main and of its origin, and the index's status.
func (f *fixture) refs() string {
	f.t.Helper()
	return f.must(f.main, "git", "for-each-ref") + "\n" +
		f.must(f.main, "git", "--git-dir", filepath.Join(f.tmp, "origin.git"), "for-each-ref") + "\n" +
		f.must(f.main, "git", "status", "--porcelain")
}

// today is the local date of the run's clock, the report's name.
func (f *fixture) today() string { return f.now.Format("2006-01-02") }

// dream runs `zn dream args...` in the fixture's main and returns the report it wrote, its stdout, stderr and exit code.
func (f *fixture) dream(extra []string, args ...string) (report, out, errOut string, code int) {
	f.t.Helper()
	out, errOut, code = f.run(f.main, extra, "zn", append([]string{"dream"}, args...)...)
	raw, err := os.ReadFile(filepath.Join(f.main, ".cache", "dream", f.today()+".md"))
	if err == nil {
		report = string(raw)
	}
	return report, out, errOut, code
}

// mustDream is dream that must exit 0 and write the report.
func (f *fixture) mustDream(extra []string, args ...string) string {
	f.t.Helper()
	report, out, errOut, code := f.dream(extra, args...)
	if code != 0 || report == "" {
		f.t.Fatalf("zn dream %v exited %d (report %d bytes):\n%s\n%s", args, code, len(report), out, errOut)
	}
	return report
}

// section is the text of the report's "## <name>" section, up to the next "## " heading.
func section(report, name string) string {
	head := "\n## " + name + "\n"
	i := strings.Index(report, head)
	if i < 0 {
		return ""
	}
	rest := report[i+len(head):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j+1]
	}
	return rest
}

// encoded is a folder path as Claude Code names its projects folder: every "/" and "." made "-".
func encoded(p string) string { return strings.NewReplacer("/", "-", ".", "-").Replace(p) }

// session writes a Claude Code session file named name.jsonl in the projects folder of dir (the main checkout or a worktree
// folder under it) and returns its path.
func (f *fixture) session(dir, name string, lines ...string) string {
	f.t.Helper()
	p := filepath.Join(f.home, ".claude", "projects", encoded(dir), name+".jsonl")
	f.write(filepath.Dir(p), filepath.Base(p), strings.Join(lines, "\n")+"\n", 0o644)
	return p
}

// userTurn is one Claude Code JSON line of type user at when; content is a string or a list of blocks.
func userTurn(when time.Time, content any, more map[string]any) string {
	o := map[string]any{"type": "user", "timestamp": when.UTC().Format("2006-01-02T15:04:05.000Z"), "entrypoint": "cli",
		"isSidechain": false, "message": map[string]any{"role": "user", "content": content}}
	for k, v := range more {
		o[k] = v
	}
	b, _ := json.Marshal(o)
	return string(b)
}

// reworkText is a rework.md with one entry per (when, guess, owner).
func reworkText(entries ...[3]string) string {
	var b strings.Builder
	b.WriteString("# rework\n")
	for i, e := range entries {
		fmt.Fprintf(&b, "\n## W%d (design, %s)\n- guess: %s\n- rejected: %s\n- owner: %s\n", i+1, e[0], e[1],
			strings.Repeat("ab", 32), e[2])
	}
	return b.String()
}

// isoUTC is t as rework.md writes a time.
func isoUTC(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// jobHash is the first 12 hex of sha256 of the main checkout's physical path.
func (f *fixture) jobHash() string {
	sum := sha256.Sum256([]byte(f.main))
	return hex.EncodeToString(sum[:])[:12]
}

// stream is a claude stream-json answer holding text in an assistant turn and the result, with usage; each input adds a tool
// call before it (the tool's name under the key "@tool", the rest the input as given; the fake replaces @PWD@ in it with its own folder's physical path and
// @LPWD@ with its logical one, under $HOME as dream made it).
func stream(text string, inputs ...map[string]any) string {
	usage := map[string]any{"input_tokens": 10, "output_tokens": 5}
	var lines []string
	for i, in := range inputs {
		name, _ := in["@tool"].(string)
		input := map[string]any{}
		for k, v := range in {
			if k != "@tool" {
				input[k] = v
			}
		}
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"id": fmt.Sprintf("m0%d", i), "usage": usage,
			"content": []any{map[string]any{"type": "tool_use", "id": fmt.Sprintf("u%d", i), "name": name, "input": input}}}})
		lines = append(lines, string(b))
	}
	turn, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"id": "m1", "usage": usage,
		"content": []any{map[string]any{"type": "text", "text": text}}}})
	res, _ := json.Marshal(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": text, "usage": usage})
	return strings.Join(append(lines, string(turn), string(res)), "\n") + "\n"
}

// fakeClaude writes the fake claude: it records its folder, model, prompt and the files of its folder under log/<n>/, and
// prints ctl/answer.jsonl.
func (f *fixture) fakeClaude(answer string) {
	f.t.Helper()
	f.write(f.ctl, "answer.jsonl", answer, 0o644)
	script := `#!/bin/sh
L='` + f.log + `'; C='` + f.ctl + `'
prompt=""; model=""
while [ $# -gt 0 ]; do
  case "$1" in
    -p) prompt="$2"; shift 2 ;;
    --model) model="$2"; shift 2 ;;
    *) shift ;;
  esac
done
n=1
while ! mkdir "$L/claude-$n" 2>/dev/null; do n=$((n + 1)); done
d="$L/claude-$n"
pwd -P > "$d/pwd"; echo "$model" > "$d/model"; printf '%s' "$prompt" > "$d/prompt"
find . -type f | LC_ALL=C sort > "$d/files"
sed -n 3p docs/z-nile/README.md > "$d/readme3" 2>/dev/null
sed -e "s|@PWD@|$(pwd -P)|g" -e "s|@LPWD@|$HOME/.cache/zn/dream-work/$(basename "$(pwd -P)")|g" "$C/answer.jsonl"
`
	f.write(f.stubs, "claude", script, 0o755)
}

// claudeCalls is the folders the fake claude recorded, in call order.
func (f *fixture) claudeCalls() []string {
	m, _ := filepath.Glob(filepath.Join(f.log, "claude-*"))
	sort.Strings(m)
	return m
}

// logged reads a file the fakes wrote.
func logged(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}
