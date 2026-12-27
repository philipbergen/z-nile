package backtest_test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type jsonReport struct {
	Ref             string            `json:"ref"`
	MainSHA         string            `json:"main_sha"`
	DefectsTotal    int               `json:"defects_total"`
	DefectsResolved int               `json:"defects_resolved"`
	DefectsSkipped  int               `json:"defects_skipped"`
	UniqueCommits   int               `json:"unique_commits"`
	Checks          []jsonCheckResult `json:"checks"`
	Skipped         []jsonSkipped     `json:"skipped"`
}

type jsonCheckResult struct {
	Command        string   `json:"command"`
	MainOK         bool     `json:"main_ok"`
	MainExitCode   int      `json:"main_exit_code"`
	MainTimedOut   bool     `json:"main_timed_out"`
	MainRuntimeMS  int64    `json:"main_runtime_ms"`
	Caught         int      `json:"caught"`
	Evaluated      int      `json:"evaluated"`
	CaughtFraction *float64 `json:"caught_fraction"`
	Timeouts       int      `json:"timeouts"`
	TotalRuntimeMS int64    `json:"total_runtime_ms"`
	AvgRuntimeMS   int64    `json:"avg_runtime_ms"`
	CaughtIDs      []string `json:"caught_ids"`
}

type jsonSkipped struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Reason  string `json:"reason"`
}

func envPaths(t *testing.T) (znBin, topDir string) {
	t.Helper()
	znBin = os.Getenv("F0818_ZN")
	topDir = os.Getenv("F0818_TOP")
	if znBin == "" || topDir == "" {
		t.Fatalf("F0818_ZN and F0818_TOP must be set (got zn=%q top=%q)", znBin, topDir)
	}
	return znBin, topDir
}

func realGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git not found: %v", err)
	}
	return g
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(t), args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(),
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
	)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, out.String(), errBuf.String())
	}
	return strings.TrimSpace(out.String())
}

func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "ZN_") {
			continue
		}
		if k == "PATH" {
			var parts []string
			for _, seg := range filepath.SplitList(v) {
				clean := filepath.ToSlash(filepath.Clean(seg))
				if seg != "" && clean != "z-nile/bin" && !strings.HasSuffix(clean, "/z-nile/bin") {
					parts = append(parts, seg)
				}
			}
			out = append(out, "PATH="+strings.Join(parts, string(os.PathListSeparator)))
			continue
		}
		out = append(out, kv)
	}
	return append(out, "ZN_LIVE=off")
}

func runZN(t *testing.T, dir, znBin string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(znBin, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v failed: %v", znBin, args, err)
		}
	}
	return outBuf.String(), errBuf.String(), exitCode
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func initFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit(t, dir, "init", "-b", "main")
	writeFile(t, filepath.Join(dir, "z-nile", "projects.toml"), strings.Join([]string{
		"[[project]]",
		`name = "z-nile"`,
		`root = ".trackers/z-nile"`,
		"",
		"[[project]]",
		`name = "demo"`,
		`root = ".trackers/demo"`,
		"",
	}, "\n"))
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "done", ".gitkeep"), "")
	writeFile(t, filepath.Join(dir, ".trackers", "demo", "issues", "done", ".gitkeep"), "")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "init fixture")
	return dir
}

func defectDoc(id string) string {
	return "---\nid: " + id + "\ntype: defect\ntitle: Defect " + id + "\nslug: defect-" + id + "\ndesign: ready\nstatus: done-a-b-c\n---\n\n# " + id + "\n"
}

func addDoneDefect(t *testing.T, repo, project, id string) {
	t.Helper()
	base := filepath.Join(repo, ".trackers", project, "issues", "done", id)
	writeFile(t, filepath.Join(base, id+".md"), defectDoc(id))
	// Non-issue markdown inside done/<id>/ must not be double-counted as a defect.
	writeFile(t, filepath.Join(base, "decisions.md"), "# decisions\n")
}

func bindFix(t *testing.T, repo, raft, bindIDs string, setupFn func()) {
	t.Helper()
	runGit(t, repo, "checkout", "-q", "-b", "fix-"+raft)
	setupFn()
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", raft+": fix layer")
	runGit(t, repo, "checkout", "-q", "main")
	runGit(t, repo, "merge", "-q", "--no-ff", "-m", raft+": bind "+bindIDs, "fix-"+raft)
	runGit(t, repo, "branch", "-q", "-D", "fix-"+raft)
}

func parseReport(t *testing.T, stdout string) jsonReport {
	t.Helper()
	var rep jsonReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("invalid json report: %v\nraw:\n%s", err, stdout)
	}
	return rep
}

func TestF0818AC1_BacktestBindAndDirectCommit(t *testing.T) {
	t.Parallel()
	znBin, _ := envPaths(t)
	repo := initFixtureRepo(t)

	// Introduce bugs on main before fixes.
	writeFile(t, filepath.Join(repo, "bug1.txt"), "BAD_PATTERN here\n")
	writeFile(t, filepath.Join(repo, "bug2.txt"), "BAD_PATTERN here\n")
	writeFile(t, filepath.Join(repo, "other.txt"), "plain\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "introduce bugs")

	// d0001: fixed by --no-ff bind commit (pre-fix has BAD_PATTERN).
	bindFix(t, repo, "R0001", "d0001", func() {
		writeFile(t, filepath.Join(repo, "bug1.txt"), "clean\n")
		addDoneDefect(t, repo, "z-nile", "d0001")
	})
	// d0002: fixed by direct first-parent commit (pre-fix has BAD_PATTERN).
	writeFile(t, filepath.Join(repo, "bug2.txt"), "clean\n")
	addDoneDefect(t, repo, "z-nile", "d0002")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "d0002: fix bug2")

	// d0003: fixed by bind commit, but BAD_PATTERN is already gone on pre-fix.
	bindFix(t, repo, "R0002", "d0003", func() {
		writeFile(t, filepath.Join(repo, "other.txt"), "updated\n")
		addDoneDefect(t, repo, "z-nile", "d0003")
	})

	// JSON mode: 2/3 caught, passes on main.
	stdout, stderr, code := runZN(t, repo, znBin, "backtest", "--check", "! grep -rn BAD_PATTERN bug1.txt bug2.txt", "--json")
	if code != 0 {
		t.Fatalf("backtest exit %d, stderr=%s", code, stderr)
	}
	rep := parseReport(t, stdout)
	if rep.DefectsTotal != 3 || rep.DefectsResolved != 3 || rep.DefectsSkipped != 0 {
		t.Fatalf("counts = total:%d resolved:%d skipped:%d, want 3/3/0", rep.DefectsTotal, rep.DefectsResolved, rep.DefectsSkipped)
	}
	if len(rep.Checks) != 1 {
		t.Fatalf("checks len = %d, want 1", len(rep.Checks))
	}
	c := rep.Checks[0]
	if !c.MainOK || c.MainExitCode != 0 || c.MainTimedOut {
		t.Fatalf("main result = ok:%v exit:%d timeout:%v, want ok:true exit:0 timeout:false", c.MainOK, c.MainExitCode, c.MainTimedOut)
	}
	if c.Caught != 2 || c.Evaluated != 3 || c.Timeouts != 0 {
		t.Fatalf("check result = caught:%d eval:%d timeouts:%d, want 2/3/0", c.Caught, c.Evaluated, c.Timeouts)
	}
	if c.CaughtFraction == nil || math.Abs(*c.CaughtFraction-(2.0/3.0)) > 0.01 {
		t.Fatalf("caught_fraction = %v, want ~0.6667", c.CaughtFraction)
	}
	if !slices.Contains(c.CaughtIDs, "d0001") || !slices.Contains(c.CaughtIDs, "d0002") || slices.Contains(c.CaughtIDs, "d0003") {
		t.Fatalf("caught_ids = %v, want d0001 and d0002 only", c.CaughtIDs)
	}

	// Text mode with failing check on main: still exits 0 and reports fail + 3/3.
	txtOut, txtErr, txtCode := runZN(t, repo, znBin, "backtest", "--check", "false")
	if txtCode != 0 {
		t.Fatalf("failing-check backtest exit %d, stderr=%s", txtCode, txtErr)
	}
	if !strings.Contains(txtOut, "fail") || !strings.Contains(txtOut, "3/3") || !strings.Contains(txtOut, "100.0%") {
		t.Fatalf("unexpected text output:\n%s", txtOut)
	}

	// Always-pass check: exits 0 with caught 0 and fraction 0.
	passOut, passErr, passCode := runZN(t, repo, znBin, "backtest", "--check", "true", "--json")
	if passCode != 0 {
		t.Fatalf("always-pass backtest exit %d, stderr=%s", passCode, passErr)
	}
	passRep := parseReport(t, passOut)
	if passRep.Checks[0].Caught != 0 || passRep.Checks[0].CaughtFraction == nil || *passRep.Checks[0].CaughtFraction != 0 {
		t.Fatalf("always-pass check = %+v, want caught=0 fraction=0", passRep.Checks[0])
	}
}

func TestF0818AC2_SkipUnresolvableSharedCommitAndProjectScope(t *testing.T) {
	t.Parallel()
	znBin, _ := envPaths(t)

	// Build a custom repo whose root commit matches d0001 (no parent).
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runGit(t, repo, "init", "-b", "main")
	writeFile(t, filepath.Join(repo, "z-nile", "projects.toml"), strings.Join([]string{
		"[[project]]",
		`name = "z-nile"`,
		`root = ".trackers/z-nile"`,
		"",
		"[[project]]",
		`name = "demo"`,
		`root = ".trackers/demo"`,
		"",
	}, "\n"))
	writeFile(t, filepath.Join(repo, ".trackers", "demo", "issues", "done", ".gitkeep"), "")
	writeFile(t, filepath.Join(repo, "shared.txt"), "SHARED_BUG\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "d0001: root commit with no parent")

	// d0003: ambiguous (two matching direct commits).
	writeFile(t, filepath.Join(repo, "a.txt"), "1\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "d0003: first match")
	writeFile(t, filepath.Join(repo, "a.txt"), "2\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "d0003: second match")

	// d0004 & d0005 share one bind commit.
	bindFix(t, repo, "R0001", "d0004, d0005", func() {
		writeFile(t, filepath.Join(repo, "shared.txt"), "fixed\n")
		addDoneDefect(t, repo, "z-nile", "d0001") // root commit
		addDoneDefect(t, repo, "z-nile", "d0002") // no matching commit
		addDoneDefect(t, repo, "z-nile", "d0003") // ambiguous
		addDoneDefect(t, repo, "z-nile", "d0004")
		addDoneDefect(t, repo, "z-nile", "d0005")
	})

	countFile := filepath.Join(t.TempDir(), "invocations.log")
	checkCmd := "echo x >> " + strconv.Quote(countFile) + " && ! grep -q SHARED_BUG shared.txt"
	stdout, stderr, code := runZN(t, repo, znBin, "backtest", "--check", checkCmd, "--json")
	if code != 0 {
		t.Fatalf("backtest exit %d, stderr=%s", code, stderr)
	}
	rep := parseReport(t, stdout)
	if rep.DefectsTotal != 5 || rep.DefectsResolved != 2 || rep.DefectsSkipped != 3 || rep.UniqueCommits != 1 {
		t.Fatalf("counts = total:%d resolved:%d skipped:%d unique:%d, want 5/2/3/1",
			rep.DefectsTotal, rep.DefectsResolved, rep.DefectsSkipped, rep.UniqueCommits)
	}
	c := rep.Checks[0]
	if c.Caught != 2 || c.Evaluated != 2 {
		t.Fatalf("shared commit check = caught:%d eval:%d, want 2/2", c.Caught, c.Evaluated)
	}
	skippedByID := map[string]jsonSkipped{}
	for _, s := range rep.Skipped {
		skippedByID[s.ID] = s
	}
	for _, id := range []string{"d0001", "d0002", "d0003"} {
		s, ok := skippedByID[id]
		if !ok || s.Reason == "" || s.Project != "z-nile" {
			t.Fatalf("missing or incomplete skipped entry for %s: %+v", id, rep.Skipped)
		}
	}
	lines := strings.Fields(readFile(t, countFile))
	if len(lines) != 2 {
		t.Fatalf("check executed %d times (main + 1 unique pre-fix = 2 expected), got %v", len(lines), lines)
	}

	// Project scope with zero defects returns caught_fraction null without failing.
	demoOut, demoErr, demoCode := runZN(t, repo, znBin, "backtest", "--project", "demo", "--check", "true", "--json")
	if demoCode != 0 {
		t.Fatalf("demo backtest exit %d, stderr=%s", demoCode, demoErr)
	}
	demoRep := parseReport(t, demoOut)
	if demoRep.DefectsTotal != 0 || demoRep.DefectsResolved != 0 || demoRep.DefectsSkipped != 0 {
		t.Fatalf("demo counts = %+v, want all 0", demoRep)
	}
	if demoRep.Checks[0].CaughtFraction != nil || !demoRep.Checks[0].MainOK {
		t.Fatalf("demo check = %+v, want main_ok:true caught_fraction:null", demoRep.Checks[0])
	}
}

func TestF0818AC3_MultipleChecksLimitAndTimeout(t *testing.T) {
	t.Parallel()
	znBin, _ := envPaths(t)
	repo := initFixtureRepo(t)

	writeFile(t, filepath.Join(repo, "app.txt"), "BUG_OLD\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "old bug")
	bindFix(t, repo, "R0001", "d0001", func() {
		writeFile(t, filepath.Join(repo, "app.txt"), "BUG_MID\n")
		addDoneDefect(t, repo, "z-nile", "d0001")
	})
	bindFix(t, repo, "R0002", "d0002", func() {
		writeFile(t, filepath.Join(repo, "app.txt"), "BUG_NEW\n")
		addDoneDefect(t, repo, "z-nile", "d0002")
	})
	bindFix(t, repo, "R0003", "d0003", func() {
		writeFile(t, filepath.Join(repo, "app.txt"), "CLEAN\n")
		addDoneDefect(t, repo, "z-nile", "d0003")
	})

	cmdNew := "! grep -q BUG_NEW app.txt"
	cmdOld := "! grep -q BUG_OLD app.txt"
	stdout, stderr, code := runZN(t, repo, znBin, "backtest", "--check", cmdNew, "--check", cmdOld, "--limit", "2", "--json")
	if code != 0 {
		t.Fatalf("backtest exit %d, stderr=%s", code, stderr)
	}
	rep := parseReport(t, stdout)
	if rep.DefectsResolved != 2 || len(rep.Checks) != 2 {
		t.Fatalf("resolved=%d checks=%d, want 2 and 2", rep.DefectsResolved, len(rep.Checks))
	}
	if rep.Checks[0].Command != cmdNew || rep.Checks[0].Caught != 1 || rep.Checks[0].Evaluated != 2 {
		t.Fatalf("check[0] = %+v, want cmdNew caught 1/2 (newest 2 defects)", rep.Checks[0])
	}
	if rep.Checks[1].Command != cmdOld || rep.Checks[1].Caught != 0 || rep.Checks[1].Evaluated != 2 {
		t.Fatalf("check[1] = %+v, want cmdOld caught 0/2 (oldest defect excluded by --limit)", rep.Checks[1])
	}

	// Timeout check: terminated, recorded as timeout, not counted as caught.
	tOut, tErr, tCode := runZN(t, repo, znBin, "backtest", "--check", "sleep 5", "--timeout", "1", "--limit", "2", "--json")
	if tCode != 0 {
		t.Fatalf("timeout backtest exit %d, stderr=%s", tCode, tErr)
	}
	tRep := parseReport(t, tOut)
	tc := tRep.Checks[0]
	if tc.MainOK || !tc.MainTimedOut {
		t.Fatalf("timeout main = ok:%v timed_out:%v, want ok:false timed_out:true", tc.MainOK, tc.MainTimedOut)
	}
	if tc.Caught != 0 || tc.Timeouts != 2 || tc.Evaluated != 2 {
		t.Fatalf("timeout check = caught:%d timeouts:%d eval:%d, want 0/2/2", tc.Caught, tc.Timeouts, tc.Evaluated)
	}
}

func TestF0818AC4_ScratchCloneIsolationAndCleanup(t *testing.T) {
	t.Parallel()
	znBin, _ := envPaths(t)
	repo := initFixtureRepo(t)

	writeFile(t, filepath.Join(repo, "bug.txt"), "BUG\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "add bug")
	bindFix(t, repo, "R0001", "d0001", func() {
		writeFile(t, filepath.Join(repo, "bug.txt"), "FIXED\n")
		addDoneDefect(t, repo, "z-nile", "d0001")
	})

	beforeHead := runGit(t, repo, "rev-parse", "HEAD")
	beforeRefs := runGit(t, repo, "for-each-ref")
	beforeStatus := runGit(t, repo, "status", "--porcelain")

	probeLog := filepath.Join(t.TempDir(), "probe.log")
	checkCmd := "echo dirty > injected.txt; printf 'cwd=%s\\nhooks=%s\\nremotes=%s\\nprompt=%s\\n' \"$PWD\" \"$(git config core.hooksPath)\" \"$(git remote)\" \"$GIT_TERMINAL_PROMPT\" > " + strconv.Quote(probeLog) + "; ! grep -q BUG bug.txt"
	_, stderr, code := runZN(t, repo, znBin, "backtest", "--check", checkCmd)
	if code != 0 {
		t.Fatalf("backtest exit %d, stderr=%s", code, stderr)
	}

	probe := readFile(t, probeLog)
	if !strings.Contains(probe, ".cache/.tmp/") {
		t.Fatalf("expected scratch clone cwd under .cache/.tmp/, got:\n%s", probe)
	}
	if !strings.Contains(probe, "hooks=/dev/null") {
		t.Fatalf("expected core.hooksPath=/dev/null in scratch clone, got:\n%s", probe)
	}
	if !strings.Contains(probe, "remotes=\n") {
		t.Fatalf("expected origin remote removed in scratch clone, got:\n%s", probe)
	}
	if !strings.Contains(probe, "prompt=0") {
		t.Fatalf("expected GIT_TERMINAL_PROMPT=0 in check env, got:\n%s", probe)
	}

	if afterHead := runGit(t, repo, "rev-parse", "HEAD"); afterHead != beforeHead {
		t.Fatalf("source HEAD changed: %s -> %s", beforeHead, afterHead)
	}
	if afterRefs := runGit(t, repo, "for-each-ref"); afterRefs != beforeRefs {
		t.Fatalf("source refs changed:\nbefore:\n%s\nafter:\n%s", beforeRefs, afterRefs)
	}
	if afterStatus := runGit(t, repo, "status", "--porcelain"); afterStatus != beforeStatus {
		t.Fatalf("source status changed: %q -> %q", beforeStatus, afterStatus)
	}
	if _, err := os.Stat(filepath.Join(repo, "injected.txt")); !os.IsNotExist(err) {
		t.Fatalf("injected.txt leaked into source repo")
	}
	ents, _ := os.ReadDir(filepath.Join(repo, ".cache", ".tmp"))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "backtest.") {
			t.Fatalf("leftover scratch directory in .cache/.tmp/: %s", e.Name())
		}
	}
}

func TestF0818AC5_UsageAndValidationRefusals(t *testing.T) {
	t.Parallel()
	znBin, _ := envPaths(t)
	repo := initFixtureRepo(t)

	helpOut, helpErr, helpCode := runZN(t, repo, znBin, "backtest", "--help")
	if helpCode != 0 || !strings.Contains(helpOut, "zn backtest") {
		t.Fatalf("--help exit=%d out=%q err=%q", helpCode, helpOut, helpErr)
	}

	badCases := []struct {
		args []string
		want string
	}{
		{[]string{"backtest"}, "--check"},
		{[]string{"backtest", "--check", ""}, "--check"},
		{[]string{"backtest", "--check", "   "}, "--check"},
		{[]string{"backtest", "--check", "true", "--check", "true"}, "duplicate"},
		{[]string{"backtest", "--check", "true", "--timeout", "0"}, "--timeout"},
		{[]string{"backtest", "--check", "true", "--timeout", "-1"}, "--timeout"},
		{[]string{"backtest", "--check", "true", "--timeout", "abc"}, "--timeout"},
		{[]string{"backtest", "--check", "true", "--limit", "-1"}, "--limit"},
		{[]string{"backtest", "--check", "true", "--limit", "abc"}, "--limit"},
		{[]string{"backtest", "--check", "true", "--project", "nope"}, "nope"},
		{[]string{"backtest", "--bogus"}, "--bogus"},
		{[]string{"backtest", "--check", "true", "extra"}, "extra"},
	}
	for _, tc := range badCases {
		_, errOut, code := runZN(t, repo, znBin, tc.args...)
		if code != 2 || !strings.Contains(strings.ToLower(errOut), strings.ToLower(tc.want)) {
			t.Errorf("%v: exit=%d stderr=%q, want exit 2 containing %q", tc.args, code, errOut, tc.want)
		}
	}
}

func TestF0818AC6_CommandWiringAndDocs(t *testing.T) {
	t.Parallel()
	_, top := envPaths(t)

	cmdsSrc := readFile(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "commands.go"))
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(cmdsSrc)
	if m == nil {
		t.Fatal("nativeGoCommands not found in commands.go")
	}
	quoted := regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1)
	names := make([]string, 0, len(quoted))
	for _, q := range quoted {
		names = append(names, q[1])
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("nativeGoCommands not strictly sorted/unique at %d: %q >= %q", i, names[i-1], names[i])
		}
	}
	if !slices.Contains(names, "backtest") {
		t.Fatalf("nativeGoCommands lacks backtest")
	}

	wave := readFile(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "wave_d1.go"))
	if !regexp.MustCompile(`"backtest"\s*:\s*\{[^}]*readOnly\s*:\s*true`).MatchString(wave) {
		t.Fatalf("wave_d1.go must register backtest with readOnly: true")
	}

	front := readFile(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "front.go"))
	wants := regexp.MustCompile(`(?s)func wantsFrontDoor\(.*?\n\}`).FindString(front)
	if !strings.Contains(wants, `"backtest"`) {
		t.Fatalf("front.go wantsFrontDoor must include backtest")
	}

	mainSrc := readFile(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "main.go"))
	if !strings.Contains(mainSrc, "backtest --check") {
		t.Fatalf("main.go usage must document backtest")
	}

	renderSrc := readFile(t, filepath.Join(top, "z-nile", "go", "internal", "cmd", "stateutil", "render.go"))
	if !strings.Contains(renderSrc, "backtest --check") {
		t.Fatalf("stateutil/render.go UsageText must document backtest")
	}
}
