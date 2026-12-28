package f0819_test

// Black-box acceptance tests for f0819 (one test per checked AC1..AC3):
// runs a built `zn` binary inside a throwaway git fixture under TMPDIR
// (pointing into z-nile/.cache when run through check.sh), never touching the real repository.
// During prep stub-fixture sanity checks, ZN_F0819_BIN and ZN_F0819_DOCS_DIR may point to
// synthetic stubs in a temporary directory.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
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

var systemTools = []string{
	"git", "bash", "sh", "env", "id", "cat", "mkdir", "find", "sort", "sed",
	"touch", "rm", "tr", "ls", "dirname", "basename", "head", "tail", "grep",
	"awk", "uname", "mktemp", "date", "wc", "sleep", "cut", "printf", "cp",
	"mv", "chmod", "ln", "readlink", "realpath", "stat", "true", "false",
	"sandbox-exec", "ps", "xargs", "tee", "shasum", "sha256sum", "expr",
	"test", "pwd", "nice", "timeout", "getconf",
}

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
	if ov := os.Getenv("ZN_F0819_DOCS_DIR"); ov != "" {
		raw, err := os.ReadFile(filepath.Join(ov, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read override %s: %v", rel, err)
		}
		return string(raw)
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func buildZn(t *testing.T) string {
	t.Helper()
	if ov := os.Getenv("ZN_F0819_BIN"); ov != "" {
		return ov
	}
	buildOnce.Do(func() {
		// Use os.MkdirTemp rather than t.TempDir so the cached binary outlives the first test.
		dir, err := os.MkdirTemp("", "f0819-zn-")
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

type dreamFixture struct {
	t     *testing.T
	tmp   string
	main  string
	home  string
	stubs string
	tools string
	zn    string
	now   time.Time
}

func physical(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func newDreamFixture(t *testing.T) *dreamFixture {
	t.Helper()
	if tmp := os.Getenv("TMPDIR"); !strings.Contains(filepath.ToSlash(tmp), "/.cache/") {
		t.Fatalf("run these tests through check.sh: TMPDIR (%q) must lie inside .cache/", tmp)
	}
	y, m, d := time.Now().Date()
	f := &dreamFixture{
		t:   t,
		zn:  buildZn(t),
		now: time.Date(y, m, d, 12, 0, 0, 0, time.Local),
	}
	f.tmp = physical(t, t.TempDir())
	f.main = filepath.Join(f.tmp, "main")
	f.home = filepath.Join(f.tmp, "home")
	f.stubs = filepath.Join(f.tmp, "stubs")
	f.tools = filepath.Join(f.tmp, "tools")
	for _, dir := range []string{f.home, f.stubs, f.tools} {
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
		t.Fatal("no git on PATH outside z-nile/bin to link into fixture tools")
	}
	for _, name := range []string{"open", "xdg-open"} {
		f.write(f.stubs, name, "#!/bin/sh\nexit 0\n", 0o755)
	}
	origin := filepath.Join(f.tmp, "origin.git")
	f.must(f.tmp, "git", "init", "-q", "--bare", "-b", "main", origin)
	f.must(f.tmp, "git", "clone", "-q", origin, f.main)
	f.must(f.main, "git", "config", "user.name", "f0819-test")
	f.must(f.main, "git", "config", "user.email", "f0819-test@example.invalid")
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	fencePath := filepath.Join(repoRoot(t), "z-nile", "lib", "fence.sh")
	fenceRaw, err := os.ReadFile(fencePath)
	if err != nil {
		t.Fatalf("read z-nile/lib/fence.sh: %v", err)
	}
	f.write(f.main, "z-nile/lib/fence.sh", string(fenceRaw), 0o755)
	f.write(f.main, ".trackers/z-nile/issues/.gitkeep", "", 0o644)
	f.write(f.main, ".gitignore", ".cache/\n", 0o644)
	f.must(f.main, "git", "add", "-A")
	stamp := f.now.Add(-24 * time.Hour).Format(time.RFC3339)
	f.mustEnv(f.main, []string{"GIT_AUTHOR_DATE=" + stamp, "GIT_COMMITTER_DATE=" + stamp}, "git", "commit", "-q", "-m", "seed f0819 fixture")
	f.must(f.main, "git", "push", "-q", "origin", "HEAD:main")
	return f
}

func (f *dreamFixture) write(dir, rel, content string, mode os.FileMode) {
	f.t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *dreamFixture) cleanEnv(extra ...string) []string {
	strip := map[string]bool{
		"ZN_DREAM_NOW": true, "ZN_DREAM_PUSH": true,
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_APPROVE_SESSION": true,
		"ZN_HEADLESS": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"ZN_AGENT_TOKEN_FILE": true, "GH_TOKEN": true, "GITHUB_TOKEN": true,
		"GH_CONFIG_DIR": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_GO_BIN": true,
		"ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true, "ZN_TOP": true, "ZN_CWD": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"PICKMAN_PUBLISH": true, "PICKMAN_TEST_FENCE": true, "PICKMAN_LAND_GATE": true,
		"PICKMAN_WATCH_NET": true, "AC_LIST": true, "ZN_CLI": true,
		"HOME": true, "XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true, "XDG_DATA_HOME": true,
		"ZN_F0819_BIN": true, "ZN_F0819_DOCS_DIR": true,
	}
	out := make([]string, 0, 64)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || k == "PATH" || strings.HasPrefix(k, "ZN_DISPATCH") ||
			strings.HasPrefix(k, "GIT_CONFIG_") || strings.HasPrefix(k, "PICKMAN_FENCE_") ||
			strings.HasPrefix(k, "GIT_AUTHOR_") || strings.HasPrefix(k, "GIT_COMMITTER_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"PATH="+f.stubs+string(os.PathListSeparator)+f.tools,
		"HOME="+f.home,
		"ZN_DREAM_NOW="+f.now.Format(time.RFC3339),
		"ZN_DREAM_PUSH=0",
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

func (f *dreamFixture) run(dir string, extra []string, name string, args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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
			f.t.Fatalf("%s is not on fixture PATH (%s, %s)", name, f.stubs, f.tools)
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

func (f *dreamFixture) must(dir, name string, args ...string) {
	f.t.Helper()
	f.mustEnv(dir, nil, name, args...)
}

func (f *dreamFixture) mustEnv(dir string, extra []string, name string, args ...string) {
	f.t.Helper()
	out, errOut, code := f.run(dir, extra, name, args...)
	if code != 0 {
		f.t.Fatalf("%s %v exited %d:\n%s\n%s", name, args, code, out, errOut)
	}
}

func (f *dreamFixture) reportPath() string {
	return filepath.Join(f.main, ".cache", "dream", f.now.Format("2006-01-02")+".md")
}

func (f *dreamFixture) dream(args ...string) (report, stdout, stderr string, code int) {
	f.t.Helper()
	_ = os.Remove(f.reportPath())
	stdout, stderr, code = f.run(f.main, nil, "zn", append([]string{"dream"}, args...)...)
	if raw, err := os.ReadFile(f.reportPath()); err == nil {
		report = string(raw)
	}
	return report, stdout, stderr, code
}

// AC1: zn dream --since accepts positive integers with d, w, m, q, y up to the time.Duration
// ceiling (106751d) and writes .cache/dream/<YYYY-MM-DD>.md with (<days>d) on the Window: line.
func TestF0819AC1ValidRanges(t *testing.T) {
	f := newDreamFixture(t)
	cases := []struct {
		since    string
		wantDays string
	}{
		{"1d", "(1d)"},
		{"01d", "(1d)"},
		{"3d", "(3d)"},
		{"2w", "(14d)"},
		{"1m", "(30d)"},
		{"1q", "(90d)"},
		{"1y", "(365d)"},
		{"106751d", "(106751d)"},
		{"15250w", "(106750d)"},
		{"3558m", "(106740d)"},
		{"1186q", "(106740d)"},
		{"292y", "(106580d)"},
	}
	for _, tc := range cases {
		report, out, errOut, code := f.dream("--since", tc.since)
		if code != 0 {
			t.Errorf("--since %q exited %d, want 0:\nstdout: %s\nstderr: %s", tc.since, code, out, errOut)
			continue
		}
		if report == "" {
			t.Errorf("--since %q did not write %s", tc.since, f.reportPath())
			continue
		}
		windowLine := ""
		for _, line := range strings.Split(report, "\n") {
			if strings.HasPrefix(line, "Window: ") {
				windowLine = line
				break
			}
		}
		if !strings.Contains(windowLine, tc.wantDays) {
			t.Errorf("--since %q Window line %q does not contain %q", tc.since, windowLine, tc.wantDays)
		}
	}
}

// AC2: zn dream --since rejects empty, zero, signed, whitespace, malformed, unknown/uppercase-unit,
// compound, fractional, and overflowing (> 106751d or > int64) values with exit 2, stderr mentioning
// --since, and no report written.
func TestF0819AC2RejectsInvalidAndOverflow(t *testing.T) {
	f := newDreamFixture(t)
	bad := []string{
		"", "0d", "00d", "-1d", "+1d", " 1d", "1d ", "d", "7",
		"1x", "1D", "1w2d", "1.5d",
		"106752d", "15251w", "3559m", "1187q", "293y",
		"99999999999999999999d",
	}
	for _, s := range bad {
		report, out, errOut, code := f.dream("--since", s)
		if code != 2 {
			t.Errorf("--since %q exited %d, want 2:\nstdout: %s\nstderr: %s", s, code, out, errOut)
		}
		if !strings.Contains(errOut, "--since") {
			t.Errorf("--since %q stderr does not mention --since: %q", s, errOut)
		}
		if report != "" {
			t.Errorf("--since %q unexpectedly wrote a report", s)
		}
	}
}

// AC3: zn dream usage output documents [--since <N><d|w|m|q|y>] (not 1d|7d), and
// z-nile/skills/zz-rules/SKILL.md's | dream | row documents the updated range syntax.
func TestF0819AC3UsageAndDocs(t *testing.T) {
	f := newDreamFixture(t)
	_, _, errOut, code := f.dream("--bogus-flag")
	if code != 2 {
		t.Errorf("--bogus-flag exited %d, want 2 (stderr: %s)", code, errOut)
	}
	if !strings.Contains(errOut, "[--since <N><d|w|m|q|y>]") {
		t.Errorf("usage output missing [--since <N><d|w|m|q|y>]: %q", errOut)
	}
	if strings.Contains(errOut, "1d|7d") {
		t.Errorf("usage output still contains 1d|7d: %q", errOut)
	}

	rules := repoFile(t, "z-nile/skills/zz-rules/SKILL.md")
	row := ""
	for _, line := range strings.Split(rules, "\n") {
		if strings.HasPrefix(line, "| dream | ") {
			row = line
			break
		}
	}
	if row == "" {
		t.Fatal("z-nile/skills/zz-rules/SKILL.md has no | dream | table row")
	}
	const wantRow = "`zn dream [--since <N><d\\|w\\|m\\|q\\|y>] [--cli <name>]`"
	if !strings.Contains(row, wantRow) {
		t.Errorf("zz-rules | dream | row lacks %s:\n%s", wantRow, row)
	}
	if strings.Contains(row, "1d\\|7d") {
		t.Errorf("zz-rules | dream | row still contains 1d\\|7d:\n%s", row)
	}
}
