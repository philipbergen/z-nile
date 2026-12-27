package f0750_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

func znBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0750_ZN"); p != "" {
		return p
	}
	t.Fatal("F0750_ZN is not set (run via check.sh or pass F0750_ZN=<path-to-zn>)")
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

func makeFakeClaude(t *testing.T, logPath, response string, sleepSec string, exitCode string) string {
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
	msg := response
	if msg == "" {
		msg = "## What this tributary is building\nDidactic narrative for fixture tributary.\n"
	}
	payload, err := json.Marshal(map[string]any{
		"type":   "result",
		"result": msg,
	})
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/usr/bin/env bash\n" +
		"echo \"call\" >> \"" + logPath + "\"\n" +
		"if [[ \"" + sleepSec + "\" != \"0\" ]]; then sleep " + sleepSec + "; fi\n" +
		"if [[ \"" + exitCode + "\" != \"0\" ]]; then echo 'simulated llm failure' >&2; exit " + exitCode + "; fi\n" +
		"printf '%s\\n' '" + strings.ReplaceAll(string(payload), "'", "'\\''") + "'\n"
	p := filepath.Join(binDir, "claude")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir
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

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeExec(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return outBuf.String(), errBuf.String(), ee.ExitCode()
		}
		t.Fatalf("%s %v failed: %v", name, args, err)
	}
	return outBuf.String(), errBuf.String(), 0
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, stderr, code := runCmd(t, dir, env, findRealGit(t), args...)
	if code != 0 {
		t.Fatalf("git %v exit %d: %s", args, code, stderr)
	}
	return strings.TrimSpace(out)
}

func callCount(logPath string) int {
	b, err := os.ReadFile(logPath)
	if err != nil {
		return 0
	}
	trimmed := strings.TrimSpace(string(b))
	if trimmed == "" {
		return 0
	}
	return len(strings.Split(trimmed, "\n"))
}

const fixtureModelsTOML = `[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[activities.idea]
max_tokens = 500000
all = "xlight"
`

func initRepo(t *testing.T, extraBin string, extraEnv ...string) (repo, origin string, env []string) {
	t.Helper()
	base := t.TempDir()
	origin = filepath.Join(base, "origin.git")
	repo = filepath.Join(base, "repo")
	env = cleanEnv(t, extraBin, extraEnv...)

	runGit(t, base, env, "init", "--bare", "-b", "main", origin)
	runGit(t, base, env, "init", "-b", "main", repo)
	runGit(t, repo, env, "remote", "add", "origin", origin)

	writeFile(t, repo, "z-nile/projects.toml",
		"[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n"+
			"[[project]]\nname = \"other\"\nroot = \".trackers/other\"\n")
	writeFile(t, repo, ".trackers/next", "issue 10 seed\nraft 10 seed\n")
	writeFile(t, repo, "z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	writeFile(t, repo, ".gitignore", ".cache/\n")
	writeFile(t, repo, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Routing, queue, and dispatch workers.\"\n\n"+
			"[[tributary]]\nname = \"beta\"\npurpose = \"Board views, charts, and visual layouts.\"\n")
	writeFile(t, repo, ".trackers/other/tributaries.toml",
		"[[tributary]]\nname = \"gamma\"\npurpose = \"Other project work.\"\n")
	writeFile(t, repo, ".models.toml", fixtureModelsTOML)
	writeExec(t, repo, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	return repo, origin, env
}

func commitAndPush(t *testing.T, repo string, env []string, msg string) {
	t.Helper()
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-m", msg)
	runGit(t, repo, env, "push", "-u", "origin", "main")
}

func issueDoc(id, title, status, trib, problem, solution string) string {
	return "---\nid: " + id + "\ntype: feature\ntitle: " + title + "\nslug: slug-" + id + "\n" +
		"design: draft\ncreated: 2026-12-22\nstatus: " + status + "\ntributary: " + trib + "\n" +
		"---\n\n# " + id + ": " + title + "\n\n## Problem\n" + problem + "\n\n## Solution\n" + solution + "\n"
}

func TestF0750AC1_GenerateCacheHitInvalidateAndForce(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	fakeBin := makeFakeClaude(t, logPath, "## What this tributary is building\nAlpha narrative.\n", "0", "0")
	repo, _, env := initRepo(t, fakeBin)

	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Queue item", "new-a-b-c", "alpha", "Queue work.", "Build queue."))
	commitAndPush(t, repo, env, "seed")

	stdout1, stderr1, code1 := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo")
	if code1 != 0 {
		t.Fatalf("first run exit %d: stderr=%s stdout=%s", code1, stderr1, stdout1)
	}
	if !strings.Contains(stdout1, "Alpha narrative.") {
		t.Errorf("expected generated narrative in stdout:\n%s", stdout1)
	}
	if got := callCount(logPath); got != 2 {
		t.Errorf("expected 2 LLM calls (alpha + beta), got %d", got)
	}
	alphaCache := filepath.Join(repo, ".cache", "tributary-descriptions", "demo", "alpha.json")
	if _, err := os.Stat(alphaCache); err != nil {
		t.Fatalf("expected cache file %s: %v", alphaCache, err)
	}
	if st := runGit(t, repo, env, "status", "--porcelain"); st != "" {
		t.Errorf("cache files must not be tracked/dirty in git:\n%s", st)
	}

	// Second run with unchanged state serves from cache with zero additional LLM calls.
	stdout2, stderr2, code2 := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo")
	if code2 != 0 {
		t.Fatalf("second run exit %d: stderr=%s stdout=%s", code2, stderr2, stdout2)
	}
	if !strings.Contains(stdout2, "Alpha narrative.") {
		t.Errorf("expected cached narrative in stdout:\n%s", stdout2)
	}
	if got := callCount(logPath); got != 2 {
		t.Errorf("cache hit should trigger 0 extra LLM calls, total calls=%d want 2", got)
	}

	// Adding a ticket to alpha invalidates only alpha (1 extra call).
	writeFile(t, repo, ".trackers/demo/issues/f0002/f0002.md",
		issueDoc("f0002", "Second queue item", "new-d-e-f", "alpha", "More queue.", "Expand queue."))
	_, stderr3, code3 := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo")
	if code3 != 0 {
		t.Fatalf("third run exit %d: stderr=%s", code3, stderr3)
	}
	if got := callCount(logPath); got != 3 {
		t.Errorf("expected 1 regeneration for alpha only (total=3), got %d", got)
	}

	// --force regenerates alpha even when unchanged.
	_, stderr4, code4 := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha", "--force")
	if code4 != 0 {
		t.Fatalf("force run exit %d: stderr=%s", code4, stderr4)
	}
	if got := callCount(logPath); got != 4 {
		t.Errorf("expected --force to regenerate alpha (total=4), got %d", got)
	}
}

func TestF0750AC2_ScopingJSONHelpAndFailClosedConfig(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	fakeBin := makeFakeClaude(t, logPath, "## What this tributary is building\nScoped narrative.\n", "0", "0")
	repo, _, env := initRepo(t, fakeBin)

	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Alpha item", "new-a-b-c", "alpha", "Alpha work.", "Alpha sol."))
	writeFile(t, repo, ".trackers/other/issues/f0002/f0002.md",
		issueDoc("f0002", "Gamma item", "new-a-b-c", "gamma", "Gamma work.", "Gamma sol."))
	commitAndPush(t, repo, env, "seed")

	stdout, stderr, code := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha", "--json")
	if code != 0 {
		t.Fatalf("scoped --json exit %d: stderr=%s stdout=%s", code, stderr, stdout)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(stdout), &entries); err != nil {
		t.Fatalf("invalid JSON output %q: %v", stdout, err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 scoped entry, got %d: %v", len(entries), entries)
	}
	for _, key := range []string{"project", "tributary", "purpose", "input_hash", "generated_at", "model", "cached", "counts", "description"} {
		if _, ok := entries[0][key]; !ok {
			t.Errorf("JSON entry missing key %q: %v", key, entries[0])
		}
	}
	if entries[0]["project"] != "demo" || entries[0]["tributary"] != "alpha" {
		t.Errorf("unexpected scoped entry: %v", entries[0])
	}
	if got := callCount(logPath); got != 1 {
		t.Errorf("expected exactly 1 LLM call for scoped run, got %d", got)
	}

	helpOut, _, helpCode := runCmd(t, repo, env, zn, "tributary-describe", "--help")
	if helpCode != 0 || !strings.Contains(helpOut, "usage: ./zn tributary-describe") {
		t.Errorf("--help: exit=%d stdout=%q", helpCode, helpOut)
	}

	for _, args := range [][]string{
		{"tributary-describe", "--project"},
		{"tributary-describe", "--project", "nope"},
		{"tributary-describe", "--project", "demo", "--tributary", "missing"},
		{"tributary-describe", "--unknown"},
		{"tributary-describe", "extra-arg"},
	} {
		_, errOut, badCode := runCmd(t, repo, env, zn, args...)
		if badCode == 0 || strings.TrimSpace(errOut) == "" {
			t.Errorf("%v: expected non-zero exit with error message, got exit=%d stderr=%q", args, badCode, errOut)
		}
	}

	// Malformed tributaries.toml fails closed naming the file.
	writeFile(t, repo, ".trackers/demo/tributaries.toml", "not valid toml = [\n")
	if _, errBad, codeBad := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo"); codeBad == 0 || !strings.Contains(errBad, "tributaries.toml") {
		t.Errorf("malformed tributaries.toml: exit=%d stderr=%q", codeBad, errBad)
	}

	// Missing tributaries.toml when explicitly scoped fails closed.
	if err := os.Remove(filepath.Join(repo, ".trackers", "demo", "tributaries.toml")); err != nil {
		t.Fatal(err)
	}
	if _, errMiss, codeMiss := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo"); codeMiss == 0 || !strings.Contains(errMiss, "tributaries.toml") {
		t.Errorf("missing tributaries.toml: exit=%d stderr=%q", codeMiss, errMiss)
	}
}

func TestF0750AC3_HashStabilityCorruptSymlinkAndFailurePreservesCache(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	okBin := makeFakeClaude(t, logPath, "## What this tributary is building\nOriginal good cache.\n", "0", "0")
	repo, _, env := initRepo(t, okBin)

	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Queue item", "new-brisk-sunny-badger", "alpha", "Queue.", "Sol."))
	commitAndPush(t, repo, env, "seed")

	if _, errOut, code := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha"); code != 0 {
		t.Fatalf("seed run exit %d: %s", code, errOut)
	}
	if got := callCount(logPath); got != 1 {
		t.Fatalf("expected 1 seed call, got %d", got)
	}

	// Volatile claim-stamp phrase churn does not invalidate the cache.
	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Queue item", "new-quiet-amber-otter", "alpha", "Queue.", "Sol."))
	if _, errOut, code := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha"); code != 0 {
		t.Fatalf("phrase-churn run exit %d: %s", code, errOut)
	}
	if got := callCount(logPath); got != 1 {
		t.Errorf("volatile claim phrase churn must keep cache hit (want 1 call, got %d)", got)
	}

	// LLM failure with --force preserves existing valid cache entry.
	failBin := makeFakeClaude(t, logPath, "", "0", "1")
	failEnv := cleanEnv(t, failBin)
	alphaCache := filepath.Join(repo, ".cache", "tributary-descriptions", "demo", "alpha.json")
	before := readFile(t, repo, ".cache/tributary-descriptions/demo/alpha.json")
	if _, _, code := runCmd(t, repo, failEnv, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha", "--force"); code == 0 {
		t.Errorf("expected non-zero exit on foreground LLM failure")
	}
	if after := readFile(t, repo, ".cache/tributary-descriptions/demo/alpha.json"); after != before {
		t.Errorf("LLM failure corrupted/overwrote existing cache:\n%s", after)
	}

	// Corrupt cache file regenerates cleanly when LLM succeeds.
	if err := os.WriteFile(alphaCache, []byte("{corrupt json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, errOut, code := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha"); code != 0 || !strings.Contains(out, "Original good cache.") {
		t.Errorf("corrupt cache recovery failed: exit=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Symlinked cache file is refused without overwriting the link target.
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(alphaCache); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, alphaCache); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCmd(t, repo, env, zn, "tributary-describe", "--project", "demo", "--tributary", "alpha"); code == 0 {
		t.Errorf("expected symlinked cache file to fail closed")
	}
	if b, _ := os.ReadFile(outside); string(b) != "keep" {
		t.Errorf("symlink target was modified: %q", string(b))
	}
}

func waitForCalls(logPath string, want int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if callCount(logPath) >= want {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return callCount(logPath) >= want
}

func waitForDetachQuiet(repo string, timeout time.Duration) {
	cacheDir := filepath.Join(repo, ".cache", "tributary-descriptions")
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		locks, _ := filepath.Glob(filepath.Join(cacheDir, "*", "*.lock"))
		works, _ := filepath.Glob(filepath.Join(cacheDir, "work", "run-*"))
		if len(locks) == 0 && len(works) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestF0750AC4_LandAndRebalanceTriggerNonBlockingRefresh(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	logPath := filepath.Join(t.TempDir(), "claude.log")
	fakeBin := makeFakeClaude(t, logPath, "## What this tributary is building\nAuto-refreshed.\n", "0", "0")
	repo, _, env := initRepo(t, fakeBin, "ZN_TRIB_DESC_REFRESH=on", "PICKMAN_LAND_GATE=true")
	// Seed backlog issues so capture worktrees modify them (zn land's CaptureScope permits M on backlog issue docs).
	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Seed alpha", "new-a-b-c", "alpha", "Queue.", "Sol.")+"\n## Steelman\nPremise: none found\n")
	writeFile(t, repo, ".trackers/demo/issues/f0002/f0002.md",
		issueDoc("f0002", "Seed alpha fail", "new-a-b-c", "alpha", "Queue.", "Sol.")+"\n## Steelman\nPremise: none found\n")
	writeFile(t, repo, ".trackers/demo/issues/f0003/f0003.md",
		issueDoc("f0003", "Seed unsorted", "new-a-b-c", "", "Unsorted.", "Sol.")+"\n## Steelman\nPremise: none found\n")
	commitAndPush(t, repo, env, "seed")

	// Capture worktree modifying a ticket in tributary alpha triggers async refresh without polluting stdout/stderr.
	wtLand := filepath.Join(t.TempDir(), "wt-land")
	runGit(t, repo, env, "worktree", "add", "-b", "capture-alpha", wtLand, "main")
	writeFile(t, wtLand, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Alpha ticket updated", "new-a-b-c", "alpha", "Queue.", "Sol.")+"\n## Steelman\nPremise: none found\n")
	runGit(t, wtLand, env, "add", "-A")
	runGit(t, wtLand, env, "commit", "-m", "tracker: retitle f0001 alpha-ticket")

	_, landErr, landCode := runCmd(t, wtLand, env, zn, "land")
	if landCode != 0 || strings.TrimSpace(landErr) != "" {
		t.Fatalf("zn land exit=%d stderr=%q", landCode, landErr)
	}
	if !waitForCalls(logPath, 1, 15*time.Second) {
		t.Fatalf("expected async refresh after zn land to invoke fake claude")
	}

	// Failing CLI during zn land still exits 0 with clean stderr.
	failLog := filepath.Join(t.TempDir(), "fail.log")
	failBin := makeFakeClaude(t, failLog, "", "0", "1")
	failEnv := cleanEnv(t, failBin, "ZN_TRIB_DESC_REFRESH=on", "PICKMAN_LAND_GATE=true")
	wtFail := filepath.Join(t.TempDir(), "wt-fail")
	runGit(t, repo, failEnv, "fetch", "origin", "main")
	runGit(t, repo, failEnv, "worktree", "add", "-b", "capture-fail", wtFail, "origin/main")
	writeFile(t, wtFail, ".trackers/demo/issues/f0002/f0002.md",
		issueDoc("f0002", "Alpha fail test updated", "new-a-b-c", "alpha", "Queue.", "Sol.")+"\n## Steelman\nPremise: none found\n")
	runGit(t, wtFail, failEnv, "add", "-A")
	runGit(t, wtFail, failEnv, "commit", "-m", "tracker: retitle f0002 alpha-fail-test")
	if _, errOut, code := runCmd(t, wtFail, failEnv, zn, "land"); code != 0 || strings.TrimSpace(errOut) != "" {
		t.Fatalf("zn land must stay green and quiet on LLM failure: exit=%d stderr=%q", code, errOut)
	}

	// Implicit/unsorted ticket does not trigger refresh.
	unsortedLog := filepath.Join(t.TempDir(), "unsorted.log")
	unsortedBin := makeFakeClaude(t, unsortedLog, "## What this tributary is building\nNope.\n", "0", "0")
	unsortedEnv := cleanEnv(t, unsortedBin, "ZN_TRIB_DESC_REFRESH=on", "PICKMAN_LAND_GATE=true")
	wtUnsorted := filepath.Join(t.TempDir(), "wt-unsorted")
	runGit(t, repo, unsortedEnv, "fetch", "origin", "main")
	runGit(t, repo, unsortedEnv, "worktree", "add", "-b", "capture-unsorted", wtUnsorted, "origin/main")
	writeFile(t, wtUnsorted, ".trackers/demo/issues/f0003/f0003.md",
		issueDoc("f0003", "Unsorted item updated", "new-a-b-c", "", "Unsorted.", "Sol.")+"\n## Steelman\nPremise: none found\n")
	runGit(t, wtUnsorted, unsortedEnv, "add", "-A")
	runGit(t, wtUnsorted, unsortedEnv, "commit", "-m", "tracker: retitle f0003 unsorted-item")
	if _, errOut, code := runCmd(t, wtUnsorted, unsortedEnv, zn, "land"); code != 0 || strings.TrimSpace(errOut) != "" {
		t.Fatalf("zn land unsorted exit=%d stderr=%q", code, errOut)
	}
	time.Sleep(500 * time.Millisecond)
	if got := callCount(unsortedLog); got != 0 {
		t.Errorf("unsorted landing must not trigger refresh, got %d calls", got)
	}

	// Rebalance preview must not trigger refresh; --apply triggers refresh cleanly.
	rebLog := filepath.Join(t.TempDir(), "reb.log")
	rebBin := makeFakeClaude(t, rebLog, "## What this tributary is building\nRebalanced.\n", "0", "0")
	rebEnv := cleanEnv(t, rebBin, "ZN_TRIB_DESC_REFRESH=on")
	wtReb := filepath.Join(t.TempDir(), "wt-reb")
	runGit(t, repo, rebEnv, "fetch", "origin", "main")
	runGit(t, repo, rebEnv, "worktree", "add", "-b", "rebal-test", wtReb, "origin/main")
	if _, errOut, code := runCmd(t, wtReb, rebEnv, zn, "rebalance-tributaries", "--project", "demo"); code != 0 {
		t.Fatalf("rebalance preview exit=%d stderr=%q", code, errOut)
	}
	time.Sleep(500 * time.Millisecond)
	if got := callCount(rebLog); got != 0 {
		t.Errorf("rebalance preview must not trigger refresh, got %d calls", got)
	}
	if _, errOut, code := runCmd(t, wtReb, rebEnv, zn, "rebalance-tributaries", "--project", "demo", "--apply"); code != 0 || strings.TrimSpace(errOut) != "" {
		t.Fatalf("rebalance --apply exit=%d stderr=%q", code, errOut)
	}
	if !waitForCalls(rebLog, 1, 15*time.Second) {
		t.Fatalf("expected async refresh after rebalance-tributaries --apply")
	}
	// Let detached refresh processes finish removing transient lock/work dirs before t.TempDir() cleanup.
	waitForDetachQuiet(repo, 15*time.Second)
}

func TestF0750AC5_DoneTriggersNonBlockingRefresh(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	logPath := filepath.Join(t.TempDir(), "done-claude.log")
	fakeBin := makeFakeClaude(t, logPath, "## What this tributary is building\nAfter done.\n", "0", "0")
	repo, _, env := initRepo(t, fakeBin, "ZN_TRIB_DESC_REFRESH=on", "ZN_ACTOR=agent:test effort high", "PICKMAN_FENCE_SPECS=1")

	claim := "active-plucky-amber-fox"
	raftDir := ".trackers/demo/rafts/active/R0001"
	issueDir := ".trackers/demo/issues/active/c0001"
	writeFile(t, repo, raftDir+"/R0001.md",
		"---\nid: R0001\nslug: sample-raft\ntitle: sample raft\ntype: chore\ntributary: alpha\nstatus: "+claim+"\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n")
	writeExec(t, repo, raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	writeFile(t, repo, issueDir+"/c0001.md",
		"---\nid: c0001\nslug: sample\ntype: chore\nrisk: easy\napproval: auto\ndesign: ready\ntributary: alpha\nstatus: "+claim+"\nraft: R0001\ntitle: sample layer\n---\n"+
			"# c0001\n\n## Problem\n- Fix the sample.\n\n## Solution\n- Update the sample.\n\n## Acceptance criteria\n\n### Checked\n- AC1: c0001 ok\n")
	writeExec(t, repo, issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-m", "tracker: ready R0001 sample raft")
	runGit(t, repo, env, "push", "-u", "origin", "main")
	runGit(t, repo, env, "remote", "set-head", "origin", "main")

	runGit(t, repo, env, "switch", "-q", "-c", "R0001/1/c0001")
	runGit(t, repo, env, "commit", "-q", "--allow-empty", "-m", "tracker: start R0001 sample raft")
	writeFile(t, repo, "work.txt", "hello\n")
	runGit(t, repo, env, "add", "work.txt")
	runGit(t, repo, env, "commit", "-q", "-m", "wip")

	if out, errOut, code := runCmd(t, repo, env, zn, "finish", "c0001"); code != 0 {
		t.Fatalf("zn finish exit=%d stdout=%s stderr=%s", code, out, errOut)
	}
	sha := runGit(t, repo, env, "rev-parse", "HEAD")
	doc := issueDir + "/c0001.md"
	chk := issueDir + "/check.sh"
	writeFile(t, repo, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	writeFile(t, repo, raftDir+"/trace.md", "# Trace: R0001\n\nCommit: "+sha+"\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n"+
		"| c0001:P1 | "+doc+":16 | "+chk+":2 | work.txt:1 |\n"+
		"| c0001:S1 | "+doc+":19 | "+chk+":2 | work.txt:1 |\n"+
		"| c0001:AC1 | "+doc+":24 | "+chk+":2 | work.txt:1 |\n"+
		"\n## Source files\n\n| file | claims |\n|---|---|\n| work.txt | c0001:P1, c0001:S1, c0001:AC1 |\n")
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-q", "-m", "R0001: final review and trace")
	runGit(t, repo, env, "push", "-q", "origin", "R0001/1/c0001")

	doneOut, doneErr, doneCode := runCmd(t, repo, env, zn, "done", "R0001")
	if doneCode != 0 || !strings.Contains(doneOut, "landed R0001") {
		t.Fatalf("zn done exit=%d stdout=%s stderr=%s", doneCode, doneOut, doneErr)
	}
	if !waitForCalls(logPath, 1, 15*time.Second) {
		t.Fatalf("expected async refresh after zn done to invoke fake claude (stderr=%q)", doneErr)
	}
	waitForDetachQuiet(repo, 15*time.Second)
}

func TestF0750AC6_RegistrationAndWiring(t *testing.T) {
	t.Parallel()
	top := os.Getenv("F0750_TOP")
	if top == "" {
		t.Fatal("F0750_TOP is not set")
	}
	cmdsSrc := readFile(t, top, "z-nile/go/cmd/zn/commands.go")
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(cmdsSrc)
	if m == nil {
		t.Fatal("nativeGoCommands block not found in commands.go")
	}
	names := make([]string, 0)
	seen := make(map[string]bool)
	for _, nm := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		if seen[nm[1]] {
			t.Fatalf("duplicate command %q in nativeGoCommands", nm[1])
		}
		seen[nm[1]] = true
		names = append(names, nm[1])
	}
	if !seen["tributary-describe"] {
		t.Fatalf("nativeGoCommands lacks tributary-describe")
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for i := range names {
		if names[i] != sorted[i] {
			t.Fatalf("nativeGoCommands is not sorted at index %d: got %q want %q", i, names[i], sorted[i])
		}
	}
	if wave := readFile(t, top, "z-nile/go/cmd/zn/wave_d1.go"); !strings.Contains(wave, `"tributary-describe"`) {
		t.Errorf("wave_d1.go does not wire tributary-describe")
	}
	if mainSrc := readFile(t, top, "z-nile/go/cmd/zn/main.go"); !strings.Contains(mainSrc, "tributary-describe") {
		t.Errorf("main.go usage does not document tributary-describe")
	}
	if renderSrc := readFile(t, top, "z-nile/go/internal/cmd/stateutil/render.go"); !strings.Contains(renderSrc, "tributary-describe") {
		t.Errorf("stateutil/render.go UsageText does not document tributary-describe")
	}
}
