package f0876_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func znBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0876_ZN"); p != "" {
		return p
	}
	t.Fatal("F0876_ZN is not set (run via check.sh or pass F0876_ZN=<path-to-zn>)")
	return ""
}

func repoTop(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0876_TOP"); p != "" {
		return p
	}
	t.Fatal("F0876_TOP is not set (run via check.sh or pass F0876_TOP=<repo-root>)")
	return ""
}

func findRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		if st, err := os.Stat(rg); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return rg
		}
	}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		cand := filepath.Join(p, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("could not find real git binary on PATH")
	return ""
}

func cleanEnv(t *testing.T, extraBin string, extra ...string) []string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts)+2)
	if extraBin != "" {
		kept = append(kept, extraBin)
	}
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		kept = append(kept, filepath.Dir(rg))
	}
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		kept = append(kept, "/usr/bin", "/bin")
	}
	env := []string{
		"PATH=" + strings.Join(kept, string(os.PathListSeparator)),
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Fixture User",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture User",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"ZN_LIVE=off",
		"ZN_CLI=claude",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_SPEC_CACHE=off",
		"PICKMAN_WATCH_NET=off",
	}
	return append(env, extra...)
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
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
	return outBuf.String(), errBuf.String(), code
}

func makeFakeClaude(t *testing.T, logPath, responseJSON, sleepSec, exitCode string) string {
	t.Helper()
	binDir := filepath.Join(t.TempDir(), "fakebin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if exitCode == "" {
		exitCode = "0"
	}
	if sleepSec == "" {
		sleepSec = "0"
	}
	payload, err := json.Marshal(map[string]any{
		"type":   "result",
		"result": responseJSON,
	})
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/usr/bin/env bash\n" +
		"echo \"call\" >> \"" + logPath + "\"\n" +
		"if [[ \"" + sleepSec + "\" != \"0\" ]]; then sleep " + sleepSec + "; fi\n" +
		"if [[ \"" + exitCode + "\" != \"0\" ]]; then echo 'simulated llm failure' >&2; exit " + exitCode + "; fi\n" +
		"printf '%s\\n' '" + strings.ReplaceAll(string(payload), "'", "'\\''") + "'\n"
	if err := os.WriteFile(filepath.Join(binDir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir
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

func initFixtureRepo(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	git := findRealGit(t)
	env := cleanEnv(t, "")
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Fixture User"},
		{"config", "user.email", "fixture@example.invalid"},
	} {
		if _, stderr, code := runCmd(t, dir, env, git, args...); code != 0 {
			t.Fatalf("git %v failed (%d): %s", args, code, stderr)
		}
	}
	writeFile(t, filepath.Join(dir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(dir, ".models.toml"),
		"[clis.claude]\noffers = [\"claude-\"]\nxlight = { model = \"claude-haiku-5-5\", effort = \"low\" }\nlight = { model = \"claude-sonnet-5-6\", effort = \"medium\" }\nheavy = { model = \"claude-opus-5-5\", effort = \"high\" }\nultra = { model = \"claude-fable-5-2\", effort = \"high\" }\n"+
			"[activities.idea]\nmax_tokens = 500000\nall = \"xlight\"\n"+
			"[activities.idea-challenge]\nmax_tokens = 500000\nall = \"light\"\n"+
			"[activities.design]\nmax_tokens = 3000000\nall = \"heavy\"\n"+
			"[activities.design-review]\nmax_tokens = 3000000\nall = \"heavy\"\n"+
			"[activities.raft]\nmax_tokens = 3000000\nall = \"light\"\n"+
			"[activities.raft-review]\nmax_tokens = 3000000\nall = \"heavy\"\n"+
			"[activities.code]\nmax_tokens = 12000000\nall = \"light\"\n"+
			"[activities.final-review]\nmax_tokens = 3000000\nall = \"heavy\"\n"+
			"[activities.approve]\nmax_tokens = 3000000\nall = \"heavy\"\n"+
			"[activities.progress-report]\nmax_tokens = 1500000\nall = \"heavy\"\n")
	// Seed one landed feature (f0101), one landed defect (d0102), and one frontier blocker (f0201) unblocking 2 downstream items (f0202, f0203).
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "f0101", "f0101.md"),
		"---\nid: f0101\ntype: feature\ntitle: Landed feature one\nslug: landed-feature-one\nraft: R0010\ndepends_on: []\ntributary: ui\ndesign: ready\nrisk: normal\ncreated: 2026-12-20\nstatus: done\n---\n# f0101: Landed feature one\n")
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "d0102", "d0102.md"),
		"---\nid: d0102\ntype: defect\ntitle: Landed defect fix\nslug: landed-defect-fix\nraft: R0010\ndepends_on: []\nreworks: f0101\ntributary: ui\ndesign: ready\nrisk: normal\ncreated: 2026-12-22\nstatus: done\n---\n# d0102: Landed defect fix\n")
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "f0201", "f0201.md"),
		"---\nid: f0201\ntype: feature\ntitle: Upstream blocker\nslug: upstream-blocker\ndepends_on: []\ntributary: ui\ndesign: ready\nrisk: normal\ncreated: 2026-12-24\nstatus: prepared-amber-fox-calm\n---\n# f0201: Upstream blocker\n")
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "f0202", "f0202.md"),
		"---\nid: f0202\ntype: feature\ntitle: Downstream one\nslug: downstream-one\ndepends_on: [f0201]\ntributary: ui\ndesign: draft\nrisk: normal\ncreated: 2026-12-25\nstatus: new-amber-owl-calm\n---\n# f0202: Downstream one\n")
	writeFile(t, filepath.Join(dir, ".trackers", "z-nile", "issues", "f0203", "f0203.md"),
		"---\nid: f0203\ntype: feature\ntitle: Downstream two\nslug: downstream-two\ndepends_on: [f0201]\ntributary: ui\ndesign: draft\nrisk: normal\ncreated: 2026-12-26\nstatus: new-amber-elk-calm\n---\n# f0203: Downstream two\n")

	commitEnv := append(env, "GIT_AUTHOR_DATE=2026-12-28T12:00:00Z", "GIT_COMMITTER_DATE=2026-12-28T12:00:00Z")
	if _, stderr, code := runCmd(t, dir, commitEnv, git, "add", "."); code != 0 {
		t.Fatalf("git add: %s", stderr)
	}
	if _, stderr, code := runCmd(t, dir, commitEnv, git, "commit", "-m", "fixture seed"); code != 0 {
		t.Fatalf("git commit: %s", stderr)
	}
	return dir, env
}

// AC1: .models.toml configures [activities.progress-report] (all = "heavy", max_tokens > 0) and zn report is registered sorted in nativeGoCommands with --help.
func TestF0876AC1_ModelsActivityAndCommandRegistration(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	modelsBytes, err := os.ReadFile(filepath.Join(top, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	modelsSrc := string(modelsBytes)
	secRe := regexp.MustCompile(`(?ms)^\[activities\.progress-report\]\s*\n(.*?)(?:\n\[|\z)`)
	sm := secRe.FindStringSubmatch(modelsSrc)
	if sm == nil {
		t.Fatal(".models.toml missing [activities.progress-report]")
	}
	if !strings.Contains(sm[1], `all = "heavy"`) {
		t.Fatalf("[activities.progress-report] must set all = \"heavy\", got:\n%s", sm[1])
	}
	if !regexp.MustCompile(`max_tokens\s*=\s*[1-9]\d*`).MatchString(sm[1]) {
		t.Fatalf("[activities.progress-report] must set positive max_tokens, got:\n%s", sm[1])
	}

	cmdsBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "cmd", "zn", "commands.go"))
	if err != nil {
		t.Fatalf("read commands.go: %v", err)
	}
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(string(cmdsBytes))
	if m == nil {
		t.Fatal("nativeGoCommands block not found")
	}
	var names []string
	for _, nm := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, nm[1])
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("nativeGoCommands not sorted: %v", names)
	}
	found := false
	for _, n := range names {
		if n == "report" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("nativeGoCommands lacks \"report\"")
	}

	stdout, stderr, code := runCmd(t, top, cleanEnv(t, ""), znBin(t), "report", "--help")
	if code != 0 {
		t.Fatalf("zn report --help exited %d: stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "report update") {
		t.Fatalf("zn report --help must document 'report update', got:\n%s", stdout)
	}
}

// AC2: zn report update produces deterministic rolling-14d and active quarter telemetry, ranked blockers, and stores under refs/zn/reports/* and .cache/live/reports/ without committing to main.
func TestF0876AC2_TelemetryGenerationAndNonMainStorage(t *testing.T) {
	t.Parallel()
	dir, _ := initFixtureRepo(t)
	git := findRealGit(t)
	headBefore, _, _ := runCmd(t, dir, cleanEnv(t, ""), git, "rev-parse", "HEAD")

	logPath := filepath.Join(t.TempDir(), "claude.log")
	respJSON := `{"narrative":"Celebrated f0101 and d0102 over the window.","blocker_actions":{"f0201":"zn approve f0201"}}`
	fakeBin := makeFakeClaude(t, logPath, respJSON, "0", "0")
	env := cleanEnv(t, fakeBin)

	_, stderr, code := runCmd(t, dir, env, znBin(t), "report", "update", "--now", "2026-12-31T12:00:00Z")
	if code != 0 {
		t.Fatalf("zn report update failed (%d): %s", code, stderr)
	}
	headAfter, _, _ := runCmd(t, dir, env, git, "rev-parse", "HEAD")
	if strings.TrimSpace(headBefore) != strings.TrimSpace(headAfter) {
		t.Fatalf("main HEAD moved from %s to %s; reports must not commit to main", headBefore, headAfter)
	}

	for _, key := range []string{"rolling-14d", "2026-Q4"} {
		if _, rerr, rcode := runCmd(t, dir, env, git, "rev-parse", "--verify", "refs/zn/reports/"+key); rcode != 0 {
			t.Fatalf("missing ref refs/zn/reports/%s: %s", key, rerr)
		}
		raw, err := os.ReadFile(filepath.Join(dir, ".cache", "live", "reports", key+".json"))
		if err != nil {
			t.Fatalf("missing cache file for %s: %v", key, err)
		}
		var rep struct {
			Key         string `json:"key"`
			Closed      bool   `json:"closed"`
			ProseStatus string `json:"prose_status"`
			Metrics     struct {
				Landings int `json:"landings"`
			} `json:"metrics"`
			Blockers []struct {
				ID                string `json:"id"`
				UnblockImpact     int    `json:"unblock_impact"`
				RecommendedAction string `json:"recommended_action"`
			} `json:"blockers"`
		}
		if err := json.Unmarshal(raw, &rep); err != nil {
			t.Fatalf("decode %s: %v", key, err)
		}
		if rep.Key != key || rep.Closed {
			t.Fatalf("%s: unexpected key/closed: %+v", key, rep)
		}
		if rep.ProseStatus != "ok" {
			t.Fatalf("%s: expected prose_status=ok, got %q", key, rep.ProseStatus)
		}
		if rep.Metrics.Landings < 2 {
			t.Fatalf("%s: expected >=2 landings from deterministic telemetry, got %d", key, rep.Metrics.Landings)
		}
		if key == "rolling-14d" {
			if len(rep.Blockers) != 1 || rep.Blockers[0].ID != "f0201" || rep.Blockers[0].UnblockImpact < 2 {
				t.Fatalf("rolling-14d blockers must contain frontier blocker f0201 ranked first by UnblockImpact, got %+v", rep.Blockers)
			}
			if strings.TrimSpace(rep.Blockers[0].RecommendedAction) == "" {
				t.Fatalf("rolling-14d blocker f0201 missing recommended_action")
			}
		}
	}
}

// AC3: Prose grounding rejects hallucinated ticket IDs and falls back to prior valid prose or telemetry-only while keeping deterministic telemetry intact.
func TestF0876AC3_ProseGroundingValidationAndFallback(t *testing.T) {
	t.Parallel()
	dir, _ := initFixtureRepo(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")

	goodBin := makeFakeClaude(t, logPath, `{"narrative":"Valid summary for f0101.","blocker_actions":{"f0201":"zn approve f0201"}}`, "0", "0")
	if _, stderr, code := runCmd(t, dir, cleanEnv(t, goodBin), znBin(t), "report", "update", "--now", "2026-12-31T12:00:00Z"); code != 0 {
		t.Fatalf("initial update failed (%d): %s", code, stderr)
	}

	badBin := makeFakeClaude(t, logPath, `{"narrative":"Hallucinated f9999 landed 999 times.","blocker_actions":{"f0201":"zn approve f0201"}}`, "0", "0")
	if _, stderr, code := runCmd(t, dir, cleanEnv(t, badBin), znBin(t), "report", "update", "--force", "--now", "2026-12-31T12:05:00Z"); code != 0 {
		t.Fatalf("fallback update should succeed gracefully (%d): %s", code, stderr)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".cache", "live", "reports", "rolling-14d.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Prose       string `json:"prose"`
		ProseStatus string `json:"prose_status"`
		Metrics     struct {
			Landings int `json:"landings"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.ProseStatus != "prior-fallback" {
		t.Fatalf("expected prose_status=prior-fallback, got %q", rep.ProseStatus)
	}
	if strings.Contains(rep.Prose, "f9999") || !strings.Contains(rep.Prose, "f0101") {
		t.Fatalf("expected prior valid prose preserved without f9999, got %q", rep.Prose)
	}
	if rep.Metrics.Landings < 2 {
		t.Fatalf("deterministic metrics must stay intact on fallback, got landings=%d", rep.Metrics.Landings)
	}
}

// AC4: Crossing UTC quarter boundary closes the finished quarter (closed: true) and opens the new quarter; overwriting a closed quarter is refused even with --force.
func TestF0876AC4_QuarterRolloverAndWriteOnceImmutability(t *testing.T) {
	t.Parallel()
	dir, _ := initFixtureRepo(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	goodBin := makeFakeClaude(t, logPath, `{"narrative":"Summary for f0101.","blocker_actions":{"f0201":"zn approve f0201"}}`, "0", "0")
	env := cleanEnv(t, goodBin)

	if _, stderr, code := runCmd(t, dir, env, znBin(t), "report", "update", "--now", "2026-12-31T23:50:00Z"); code != 0 {
		t.Fatalf("Q4 update failed (%d): %s", code, stderr)
	}
	if _, stderr, code := runCmd(t, dir, env, znBin(t), "report", "update", "--now", "2027-01-01T00:05:00Z"); code != 0 {
		t.Fatalf("Q1 rollover update failed (%d): %s", code, stderr)
	}
	q4Raw, err := os.ReadFile(filepath.Join(dir, ".cache", "live", "reports", "2026-Q4.json"))
	if err != nil {
		t.Fatalf("read 2026-Q4.json: %v", err)
	}
	var q4 struct {
		Closed   bool   `json:"closed"`
		ClosedAt string `json:"closed_at"`
	}
	if err := json.Unmarshal(q4Raw, &q4); err != nil {
		t.Fatal(err)
	}
	if !q4.Closed || q4.ClosedAt == "" {
		t.Fatalf("expected 2026-Q4 to be closed after UTC rollover, got %+v", q4)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cache", "live", "reports", "2027-Q1.json")); err != nil {
		t.Fatalf("expected 2027-Q1.json to be created on rollover: %v", err)
	}

	_, stderr, code := runCmd(t, dir, env, znBin(t), "report", "update", "--force", "--now", "2026-12-31T23:55:00Z")
	if code == 0 {
		t.Fatal("expected refusal when attempting to overwrite closed 2026-Q4")
	}
	if !strings.Contains(strings.ToLower(stderr), "closed") {
		t.Fatalf("refusal must mention closed quarter, got: %s", stderr)
	}
}

// AC5: Concurrent zn report update --async calls coalesce safely via single-flight lockfile + dirty flag, and done.go afterLanding calls report.TriggerAsync.
func TestF0876AC5_SingleFlightCoalescingAndAsyncLandingHook(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	donePath := filepath.Join(top, "z-nile", "go", "internal", "cmd", "done", "done.go")
	fset := token.NewFileSet()
	fileAST, err := parser.ParseFile(fset, donePath, nil, 0)
	if err != nil {
		t.Fatalf("parse done.go: %v", err)
	}
	foundCall := false
	for _, decl := range fileAST.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "afterLanding" || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "report" && sel.Sel.Name == "TriggerAsync" {
				foundCall = true
				return false
			}
			return true
		})
	}
	if !foundCall {
		t.Fatal("done.go afterLanding must call report.TriggerAsync(...)")
	}

	dir, _ := initFixtureRepo(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	slowBin := makeFakeClaude(t, logPath, `{"narrative":"Summary for f0101.","blocker_actions":{"f0201":"zn approve f0201"}}`, "1", "0")
	env := cleanEnv(t, slowBin)

	var wg sync.WaitGroup
	errs := make(chan string, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, stderr, code := runCmd(t, dir, env, znBin(t), "report", "update", "--async", "--now", "2026-12-31T12:00:00Z")
			if code != 0 {
				errs <- stderr
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent --async call failed: %s", e)
	}

	reportsDir := filepath.Join(dir, ".cache", "live", "reports")
	cacheFile := filepath.Join(reportsDir, "rolling-14d.json")
	lockFile := filepath.Join(reportsDir, ".update.lock")
	dirtyFile := filepath.Join(reportsDir, ".dirty")
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(cacheFile)
		_, lockErr := os.Stat(lockFile)
		_, dirtyErr := os.Stat(dirtyFile)
		if err == nil && json.Valid(raw) && os.IsNotExist(lockErr) && os.IsNotExist(dirtyErr) {
			var rep struct {
				Metrics struct {
					Landings int `json:"landings"`
				} `json:"metrics"`
			}
			if err := json.Unmarshal(raw, &rep); err != nil {
				t.Fatalf("decode rolling-14d.json: %v", err)
			}
			if rep.Metrics.Landings < 2 {
				t.Fatalf("expected landings >= 2 after --async, got %d", rep.Metrics.Landings)
			}
			logBytes, _ := os.ReadFile(logPath)
			calls := 0
			for _, line := range strings.Split(strings.TrimSpace(string(logBytes)), "\n") {
				if strings.TrimSpace(line) != "" {
					calls++
				}
			}
			if calls < 1 || calls > 4 {
				t.Fatalf("expected coalesced LLM calls in [1..4], got %d", calls)
			}
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for valid %s and drained lock/dirty markers after --async", cacheFile)
}

// AC6: Read-only HTTP GET /api/reports and GET /api/reports/<key> support gzip + ETag 304 and reject non-GET (405), bad keys (400), missing keys (404), and foreign host (403).
func TestF0876AC6_ReadOnlyReportsHTTPAPI(t *testing.T) {
	t.Parallel()
	znlive := os.Getenv("F0876_ZNLIVE")
	if znlive == "" {
		t.Fatal("F0876_ZNLIVE is not set")
	}
	dir, _ := initFixtureRepo(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	goodBin := makeFakeClaude(t, logPath, `{"narrative":"Summary for f0101.","blocker_actions":{"f0201":"zn approve f0201"}}`, "0", "0")
	env := cleanEnv(t, goodBin)
	if _, stderr, code := runCmd(t, dir, env, znBin(t), "report", "update", "--now", "2026-12-31T12:00:00Z"); code != 0 {
		t.Fatalf("seed report failed (%d): %s", code, stderr)
	}

	stateDir := filepath.Join(t.TempDir(), "live-state")
	sockBase := os.TempDir()
	if len(filepath.Join(sockBase, "f876-0123456789", "zl-99999-0123456789ab.sock")) > 100 {
		sockBase = "/tmp"
	}
	sockDir, err := os.MkdirTemp(sockBase, "f876-")
	if err != nil {
		t.Fatalf("mktemp sockDir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	liveEnv := append(cleanEnv(t, ""), "ZN_LIVE_DIR="+stateDir)
	srvCmd := exec.Command(znlive, "serve", "--dir", stateDir, "--sock-dir", sockDir, "--repo-root", dir, "--http", "--port", "0", "--idle-exit", "30s")
	srvCmd.Dir = dir
	srvCmd.Env = liveEnv
	var srvOut bytes.Buffer
	srvCmd.Stdout = &srvOut
	srvCmd.Stderr = &srvOut
	if err := srvCmd.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	defer func() {
		_ = srvCmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() {
			_, _ = srvCmd.Process.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = srvCmd.Process.Kill()
			<-done
		}
	}()

	var baseURL string
	urlRe := regexp.MustCompile(`http://127\.0\.0\.1:\d+`)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if m := urlRe.FindString(srvOut.String()); m != "" {
			baseURL = m
			break
		}
		if b, err := os.ReadFile(filepath.Join(stateDir, "http")); err == nil {
			if m := urlRe.FindString(string(b)); m != "" {
				baseURL = m
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if baseURL == "" {
		t.Fatalf("znlive serve did not publish loopback app URL; output:\n%s", srvOut.String())
	}

	client := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/reports", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/reports: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/reports status=%d want 200", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("GET /api/reports missing ETag")
	}
	var body []byte
	if resp.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("gzip reader: %v", err)
		}
		body, _ = io.ReadAll(gz)
		_ = gz.Close()
	} else {
		body, _ = io.ReadAll(resp.Body)
	}
	if !strings.Contains(string(body), "rolling-14d") {
		t.Fatalf("GET /api/reports body missing rolling-14d: %s", string(body))
	}

	req304, _ := http.NewRequest(http.MethodGet, baseURL+"/api/reports", nil)
	req304.Header.Set("If-None-Match", etag)
	resp304, err := client.Do(req304)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", resp304.StatusCode)
	}

	postReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/reports", strings.NewReader("{}"))
	postResp, err := client.Do(postReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/reports status=%d want 405", postResp.StatusCode)
	}

	badResp, err := client.Get(baseURL + "/api/reports/..%2Fsecret")
	if err != nil {
		t.Fatal(err)
	}
	_ = badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET bad key status=%d want 400", badResp.StatusCode)
	}

	missResp, err := client.Get(baseURL + "/api/reports/2020-Q1")
	if err != nil {
		t.Fatal(err)
	}
	_ = missResp.Body.Close()
	if missResp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET unknown key status=%d want 404", missResp.StatusCode)
	}

	evilReq, _ := http.NewRequest(http.MethodGet, baseURL+"/api/reports", nil)
	evilReq.Host = "evil.example:80"
	evilResp, err := client.Do(evilReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("GET foreign host status=%d want 403", evilResp.StatusCode)
	}
}

// AC7: #/reports mounts in data-view-slot="reports" and renders KPIs, SVG graphs, escaped prose, and #/inbox + #/plan blocker links in the DOM harness, and the clickable HTML mockup exists.
func TestF0876AC7_ReportsViewUIAndMockup(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	harnessPath := filepath.Join(top, "z-nile", "tests", "tooling", "app-page-harness.js")
	appDir := filepath.Join(top, "z-nile", "app")

	script := `
const assert = require("node:assert/strict");
const H = require(process.argv[1]);
const appDir = process.argv[2];
const indexPayload = {
  schema_version: 1,
  generated_at: "2026-12-31T12:00:00Z",
  reports: [
    { key: "rolling-14d", kind: "rolling-14d", window_start: "2026-12-17T12:00:00Z", window_end: "2026-12-31T12:00:00Z", generated_at: "2026-12-31T12:00:00Z", closed: false, prose_status: "ok", landings: 7, blocker_count: 2 },
    { key: "2026-Q3", kind: "quarter", window_start: "2026-07-01T00:00:00Z", window_end: "2026-10-01T00:00:00Z", generated_at: "2026-10-01T00:01:00Z", closed: true, closed_at: "2026-10-01T00:01:00Z", prose_status: "ok", landings: 40, blocker_count: 0 }
  ]
};
const rollingPayload = {
  schema_version: 1,
  key: "rolling-14d",
  kind: "rolling-14d",
  window_start: "2026-12-17T12:00:00Z",
  window_end: "2026-12-31T12:00:00Z",
  baseline_start: "2026-12-03T12:00:00Z",
  baseline_end: "2026-12-17T12:00:00Z",
  generated_at: "2026-12-31T12:00:00Z",
  closed: false,
  model: "claude-opus-5-5",
  metrics: { landings: 7, type_split: { feature: 4, defect: 1, chore: 2 }, lines_added: 900, lines_removed: 300, lines_changed: 1200, rework_rate_pct: 14.3, rework_target_pct: 20, median_lead_hours: 6.4, ai_spend_tokens: 1500000, ai_spend_minutes: 95 },
  baseline: { landings: 5, type_split: { feature: 3, defect: 1, chore: 1 }, lines_added: 700, lines_removed: 200, lines_changed: 900, rework_rate_pct: 18.0, rework_target_pct: 20, median_lead_hours: 8.0, ai_spend_tokens: 1700000, ai_spend_minutes: 110 },
  deltas: { landings: 2, lines_changed: 300, rework_rate_pct: -3.7, median_lead_hours: -1.6, ai_spend_tokens: -200000, ai_spend_minutes: -15 },
  series: [
    { bucket_label: "12-24", start: "2026-12-24T00:00:00Z", end: "2026-12-25T00:00:00Z", landings: 3, rework_rate_pct: 15.0, median_lead_hours: 6.8 },
    { bucket_label: "12-30", start: "2026-12-30T00:00:00Z", end: "2026-12-31T00:00:00Z", landings: 4, rework_rate_pct: 14.3, median_lead_hours: 6.4 }
  ],
  deliveries: [
    { id: "f0101", kind: "feature", title: "Landed feature one", project: "z-nile", tributary: "ui", raft: "R0010", landed_at: "2026-12-30T10:00:00Z", lines_changed: 420 }
  ],
  blockers: [
    { id: "f0201", kind: "feature", title: "Upstream blocker", project: "z-nile", tributary: "ui", reason: "Awaiting approval", unblock_impact: 4, bottleneck_bucket: "human_wait", recommended_action: "zn approve f0201", target_route: "#/inbox" },
    { id: "f0202", kind: "feature", title: "Stalled raft", project: "z-nile", tributary: "ui", reason: "Quota wait", unblock_impact: 2, bottleneck_bucket: "quota_wait", recommended_action: "zn work next f0202", target_route: "#/plan" }
  ],
  bottleneck: { bucket: "human_wait", share_pct: 48.0, available: true, buckets: { human_wait: 48.0, measured_active: 32.0 } },
  prose: "Celebrated f0101. <script>alert(1)</script><img src=x onerror=alert(2)>",
  prose_status: "ok"
};
const facts = {
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
  "/api/reports": indexPayload,
  "/api/reports/rolling-14d": rollingPayload
};
(async () => {
  const p = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/reports", live: true, facts });
  await p.flush();
  assert.deepEqual(p.registry.errors, [], "unexpected page errors: " + JSON.stringify(p.registry.errors));
  const body = p.doc.querySelector("#pg-body");
  assert.ok(body, "#pg-body missing");
  const html = body.innerHTML;
  assert.ok(html.includes('data-view-slot="reports"') || p.doc.querySelector('[data-view-slot="reports"]'), "missing data-view-slot=\"reports\"");
  assert.ok(html.includes("<svg"), "missing inline SVG graphs");
  assert.ok(html.includes("14.3"), "missing deterministic rework rate KPI");
  assert.ok(html.includes("#/inbox") && html.includes("#/plan"), "missing #/inbox and #/plan blocker links");
  assert.ok(html.includes("zn approve f0201"), "missing recommended action");
  assert.ok(!html.includes("<script>alert(1)</script>") && !html.includes("<img src=x onerror=alert(2)>"), "prose HTML must be escaped");
  console.log("ok");
})().catch(err => { console.error(err); process.exit(1); });
`
	stdout, stderr, code := runCmd(t, top, cleanEnv(t, ""), "node", "-e", script, harnessPath, appDir)
	if code != 0 || !strings.Contains(stdout, "ok") {
		t.Fatalf("DOM render verification failed (code=%d):\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}

	candidates := []string{
		filepath.Join(top, ".trackers", "z-nile", "issues", "f0876", "mockup", "index.html"),
		filepath.Join(top, ".trackers", "z-nile", "issues", "active", "f0876", "mockup", "index.html"),
		filepath.Join(top, ".trackers", "z-nile", "issues", "done", "f0876", "mockup", "index.html"),
	}
	foundMockup := false
	for _, c := range candidates {
		if raw, err := os.ReadFile(c); err == nil && strings.Contains(string(raw), "Progress Reports") {
			foundMockup = true
			break
		}
	}
	if !foundMockup {
		t.Fatalf("missing clickable HTML mockup for f0876 in %v", candidates)
	}
}
