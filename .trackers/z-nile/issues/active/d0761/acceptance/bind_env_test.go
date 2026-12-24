// SEQUESTERED acceptance tests for d0761 (standard library only).
// Verifies black-box scrubbing of ambient ZN_BIND_MEMBERS and ZN_BIND_EARLY across
// pickman_signal_jail, znlive pool-exec (KindSignal), z-nile/check.sh go_test_guarded,
// and internal/cmd/query's TestBasicQueryCommands.
package d0761_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func d0761RepoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("D0761_TOP")); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo top: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func writeExec(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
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

func TestD0761AC1_SignalJailScrubsAmbientBindEnv(t *testing.T) {
	top := d0761RepoTop(t)
	fenceSrc := filepath.Join(top, "z-nile", "lib", "fence.sh")
	fenceBytes, err := os.ReadFile(fenceSrc)
	if err != nil {
		t.Fatalf("read %s: %v", fenceSrc, err)
	}

	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	znileDir := filepath.Join(repoDir, "z-nile")
	copiedFence := filepath.Join(znileDir, "lib", "fence.sh")
	writeFile(t, copiedFence, string(fenceBytes))
	writeFile(t, filepath.Join(znileDir, "tests", "lib", "fence.luau"),
		"--!strict\nlocal _a = \"(deny signal (with no-log))\"\nlocal _b = \"(allow signal (target same-sandbox))\"\nreturn {}\n")
	writeFile(t, filepath.Join(znileDir, "tests", "run.luau"),
		"--!strict\n"+"req"+"uire(\"./lib/fence\").enter()\n")
	if out, err := exec.Command("git", "init", "-q", "-b", "main", repoDir).CombinedOutput(); err != nil {
		t.Fatalf("git init %s: %v (%s)", repoDir, err, out)
	}

	binLinux := filepath.Join(base, "bin-linux")
	binDarwin := filepath.Join(base, "bin-darwin")
	poolLog := filepath.Join(base, "pool.log")
	directLog := filepath.Join(base, "direct.log")
	stateDir := filepath.Join(base, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}

	writeExec(t, filepath.Join(binLinux, "uname"), "#!/bin/sh\necho Linux\n")
	writeExec(t, filepath.Join(binDarwin, "uname"), "#!/bin/sh\necho Darwin\n")
	writeExec(t, filepath.Join(binDarwin, "lune"),
		"#!/bin/sh\nprintf 'LUNE:BM=%s;BE=%s;K=%s\\n' \"$ZN_BIND_MEMBERS\" \"$ZN_BIND_EARLY\" \"$KEEP_D0761\"\nexit 0\n")
	fakeLive := filepath.Join(binDarwin, "znlive")
	writeExec(t, fakeLive, fmt.Sprintf(`#!/bin/sh
echo "ARGS:$*" >> %q
echo "ENV:BM=$ZN_BIND_MEMBERS;BE=$ZN_BIND_EARLY;K=$KEEP_D0761" >> %q
if [ "$1" = "pool-status" ]; then
  echo '{"ok":true,"can_sandbox":true}'
  exit 0
fi
sf=""; prev=""
for a in "$@"; do
  if [ "$prev" = "--status-file" ]; then sf="$a"; fi
  prev="$a"
done
printf '{"ran":true,"exit_code":0,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n' > "$sf"
exit 0
`, poolLog, poolLog))

	runHarness := func(name, binDir, harness, poolEnv string) (int, string, string, string, string) {
		t.Helper()
		_ = os.Remove(poolLog)
		_ = os.Remove(directLog)
		cmd := exec.Command("bash", "-c", harness, "_", copiedFence)
		cmd.Dir = znileDir
		cmd.Env = []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"HOME=" + base,
			"TMPDIR=" + base,
			"ZN_LIVE=",
			"ZN_LIVE_DIR=" + stateDir,
			"ZN_LIVE_BIN=" + fakeLive,
			"ZN_TEST_POOL=" + poolEnv,
			"ZN_BIND_MEMBERS=c0999",
			"ZN_BIND_EARLY=1",
			"KEEP_D0761=ok",
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		rc := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				rc = ee.ExitCode()
			} else {
				t.Fatalf("%s: exec bash: %v", name, err)
			}
		}
		pBytes, _ := os.ReadFile(poolLog)
		dBytes, _ := os.ReadFile(directLog)
		return rc, stdout.String(), stderr.String(), string(pBytes), string(dBytes)
	}

	probeCmd := `/bin/sh -c 'printf "OUT:BM=%s;BE=%s;K=%s" "$ZN_BIND_MEMBERS" "$ZN_BIND_EARLY" "$KEEP_D0761"'`
	overrideCmd := `env ZN_BIND_MEMBERS=c0010 /bin/sh -c 'printf "OUT:BM=%s;BE=%s;K=%s" "$ZN_BIND_MEMBERS" "$ZN_BIND_EARLY" "$KEEP_D0761"'`

	// 1. Non-macOS fallback path.
	rc, out, stderr, _, _ := runHarness("linux ambient", binLinux,
		"source \"$1\"\npickman_signal_jail -- "+probeCmd+"\n", "off")
	if rc != 0 || out != "OUT:BM=;BE=;K=ok" {
		t.Errorf("non-macOS ambient: rc=%d out=%q stderr=%q want OUT:BM=;BE=;K=ok", rc, out, stderr)
	}
	rc, out, stderr, _, _ = runHarness("linux override", binLinux,
		"source \"$1\"\npickman_signal_jail -- "+overrideCmd+"\n", "off")
	if rc != 0 || out != "OUT:BM=c0010;BE=;K=ok" {
		t.Errorf("non-macOS override: rc=%d out=%q stderr=%q want OUT:BM=c0010;BE=;K=ok", rc, out, stderr)
	}

	// 2. Simulated macOS outer-sandbox path.
	outerPrefix := "source \"$1\"\n_pickman_signal_jail_outer_confined() { return 0; }\n"
	rc, out, stderr, _, _ = runHarness("outer ambient", binDarwin,
		outerPrefix+"pickman_signal_jail --require -- "+probeCmd+"\n", "off")
	if rc != 0 || out != "OUT:BM=;BE=;K=ok" {
		t.Errorf("outer-sandbox ambient: rc=%d out=%q stderr=%q want OUT:BM=;BE=;K=ok", rc, out, stderr)
	}
	rc, out, stderr, _, _ = runHarness("outer override", binDarwin,
		outerPrefix+"pickman_signal_jail --require -- "+overrideCmd+"\n", "off")
	if rc != 0 || out != "OUT:BM=c0010;BE=;K=ok" {
		t.Errorf("outer-sandbox override: rc=%d out=%q stderr=%q want OUT:BM=c0010;BE=;K=ok", rc, out, stderr)
	}

	// 3. Simulated macOS direct sandbox-exec path.
	directPrefix := fmt.Sprintf(`source "$1"
_pickman_signal_jail_outer_confined() { return 1; }
_pickman_signal_jail_sandbox_exec() { echo "DIRECT:$*" >> %q; while [ $# -gt 0 ]; do case "$1" in -p) shift 2 ;; --) shift; break ;; *) break ;; esac; done; "$@"; }
`, directLog)
	var dLog string
	rc, out, stderr, _, dLog = runHarness("direct ambient", binDarwin,
		directPrefix+"pickman_signal_jail --require -- "+probeCmd+"\n", "off")
	if rc != 0 || out != "OUT:BM=;BE=;K=ok" {
		t.Errorf("direct sandbox-exec ambient: rc=%d out=%q stderr=%q want OUT:BM=;BE=;K=ok", rc, out, stderr)
	}
	if !strings.Contains(dLog, "DIRECT:-p ") || !strings.Contains(dLog, " -- ") {
		t.Errorf("direct sandbox-exec argv changed unexpectedly: %q", dLog)
	}
	rc, out, stderr, _, _ = runHarness("direct override", binDarwin,
		directPrefix+"pickman_signal_jail --require -- "+overrideCmd+"\n", "off")
	if rc != 0 || out != "OUT:BM=c0010;BE=;K=ok" {
		t.Errorf("direct sandbox-exec override: rc=%d out=%q stderr=%q want OUT:BM=c0010;BE=;K=ok", rc, out, stderr)
	}

	// 4. Simulated macOS pool-exec path.
	var pLog string
	rc, _, stderr, pLog, _ = runHarness("pool ambient", binDarwin,
		"source \"$1\"\n_pickman_signal_jail_outer_confined() { return 1; }\npickman_signal_jail --require -- go test ./...\n", "on")
	if rc != 0 {
		t.Errorf("pool-exec ambient: rc=%d stderr=%q pool=%q", rc, stderr, pLog)
	}
	if !strings.Contains(pLog, "ARGS:pool-exec --kind signal") || !strings.Contains(pLog, " -- go test ./...") {
		t.Errorf("pool-exec argv changed unexpectedly: %q", pLog)
	}
	if !strings.Contains(pLog, "ENV:BM=;BE=;K=ok") {
		t.Errorf("pool-exec inherited ambient bind env: %q", pLog)
	}

	// 5. Simulated macOS lune run tests/run delegation (pool-eligible and direct fallback).
	for _, mode := range []string{"on", "off"} {
		rc, out, stderr, _, _ := runHarness("tests/run "+mode, binDarwin,
			directPrefix+"pickman_signal_jail --require -- lune run tests/run -- tests/x.spec.luau\n", mode)
		if rc != 0 || !strings.Contains(out, "LUNE:BM=;BE=;K=ok") {
			t.Errorf("lune run tests/run (pool=%s): rc=%d out=%q stderr=%q want LUNE:BM=;BE=;K=ok", mode, rc, out, stderr)
		}
	}
}

func TestD0761AC2_PoolExecScrubsAmbientBindEnv(t *testing.T) {
	top := d0761RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	work := t.TempDir()
	physWork, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatalf("EvalSymlinks %s: %v", work, err)
	}
	callerTmp := filepath.Join(physWork, "caller-tmp")
	callerGoTmp := filepath.Join(physWork, "caller-gotmp")
	for _, d := range []string{callerTmp, callerGoTmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	// 1. Always verify sanitizeSignalEnv via go test -overlay (works even inside d0739's macOS write jail and on Linux).
	probeFile := filepath.Join(physWork, "d0761_ac2_probe_test.go")
	probeSrc := fmt.Sprintf(`package testpool_test

import (
	"slices"
	"testing"

	"znile/internal/testpool"
)

func TestD0761AC2Probe(t *testing.T) {
	t.Parallel()
	got := testpool.SanitizeSignalEnvForTest([]string{
		"TMPDIR=%s",
		"GOTMPDIR=%s",
		"ZN_BIND_MEMBERS=c0999",
		"ZN_BIND_EARLY=1",
		"KEEP_D0761=ok",
	}, "w-1")
	if slices.Contains(got, "ZN_BIND_MEMBERS=c0999") {
		t.Errorf("sanitizeSignalEnv leaked ZN_BIND_MEMBERS: %%v", got)
	}
	if slices.Contains(got, "ZN_BIND_EARLY=1") {
		t.Errorf("sanitizeSignalEnv leaked ZN_BIND_EARLY: %%v", got)
	}
	for _, want := range []string{"TMPDIR=%s", "GOTMPDIR=%s", "KEEP_D0761=ok"} {
		if !slices.Contains(got, want) {
			t.Errorf("sanitizeSignalEnv dropped %%q: %%v", want, got)
		}
	}
}
`, callerTmp, callerGoTmp, callerTmp, callerGoTmp)
	writeFile(t, probeFile, probeSrc)
	overlayPath := filepath.Join(physWork, "overlay.json")
	overlayBytes, err := json.Marshal(map[string]map[string]string{
		"Replace": {
			filepath.Join(goDir, "internal", "testpool", "d0761_ac2_probe_test.go"): probeFile,
		},
	})
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	writeFile(t, overlayPath, string(overlayBytes))
	overlayCmd := exec.Command("go", "test", "-count=1", "-overlay", overlayPath, "-v", "-run", "^TestD0761AC2Probe$", "./internal/testpool")
	overlayCmd.Dir = goDir
	overlayCmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	overlayOut, overlayErr := overlayCmd.CombinedOutput()
	if overlayErr != nil || !strings.Contains(string(overlayOut), "--- PASS: TestD0761AC2Probe") {
		t.Fatalf("sanitizeSignalEnv overlay probe failed: %v\n%s", overlayErr, overlayOut)
	}

	// 2. When the host allows spawning a sandboxed znlive worker (macOS outside another sandbox), also verify pool-exec end-to-end.
	znliveBin := filepath.Join(physWork, "znlive")
	stateDir := filepath.Join(physWork, "state")
	probeDir := filepath.Join(physWork, "probe")
	for _, d := range []string{stateDir, probeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	writeFile(t, filepath.Join(probeDir, "go.mod"), "module d0761probe\n\ngo 1.24.0\n")
	writeFile(t, filepath.Join(probeDir, "probe_test.go"), `package d0761probe

import (
	"os"
	"testing"
)

func TestSeenEnv(t *testing.T) {
	bm := os.Getenv("ZN_BIND_MEMBERS")
	be := os.Getenv("ZN_BIND_EARLY")
	keep := os.Getenv("KEEP_D0761")
	tmp := os.Getenv("TMPDIR")
	gotmp := os.Getenv("GOTMPDIR")
	t.Logf("PROBE:BM=%s;BE=%s;K=%s;TMP=%s;GOTMP=%s", bm, be, keep, tmp, gotmp)
	if bm != "" || be != "" {
		t.Fatalf("leaked bind env: ZN_BIND_MEMBERS=%q ZN_BIND_EARLY=%q", bm, be)
	}
	if keep != "ok" {
		t.Fatalf("lost KEEP_D0761: %q", keep)
	}
}
`)

	build := exec.Command("go", "build", "-o", znliveBin, "./cmd/znlive")
	build.Dir = goDir
	build.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build znlive: %v\n%s", err, out)
	}

	serve := exec.Command(znliveBin, "serve", "--dir", stateDir, "--idle-exit", "30s")
	var serveLog bytes.Buffer
	serve.Stdout = &serveLog
	serve.Stderr = &serveLog
	if err := serve.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		_ = serve.Process.Signal(syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			_ = serve.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = serve.Process.Kill()
			<-done
		}
	})

	var status struct {
		GOOS       string `json:"goos"`
		CanSandbox bool   `json:"can_sandbox"`
	}
	ready := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		out, err := exec.Command(znliveBin, "pool-status", "--dir", stateDir).Output()
		if err == nil && json.Unmarshal(out, &status) == nil && status.GOOS != "" {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("znlive pool-status never became ready; serve log:\n%s", serveLog.String())
	}

	if runtime.GOOS != "darwin" || !status.CanSandbox {
		return
	}

	cmd := exec.Command(znliveBin,
		"pool-exec", "--dir", stateDir,
		"--kind", "signal",
		"--checkout", probeDir,
		"--cwd", probeDir,
		"--",
		"go", "test", "-v", ".",
	)
	cmd.Env = append(os.Environ(),
		"GOTELEMETRY=off",
		"ZN_BIND_MEMBERS=c0999",
		"ZN_BIND_EARLY=1",
		"KEEP_D0761=ok",
		"TMPDIR="+callerTmp,
		"GOTMPDIR="+callerGoTmp,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	rc := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		} else {
			t.Fatalf("pool-exec: %v", err)
		}
	}
	wantLine := fmt.Sprintf("PROBE:BM=;BE=;K=ok;TMP=%s;GOTMP=%s", callerTmp, callerGoTmp)
	if rc != 0 || !strings.Contains(stdout.String(), wantLine) {
		t.Fatalf("pool-exec KindSignal did not scrub bind env or lost caller vars: rc=%d want=%q\nstdout:\n%s\nstderr:\n%s",
			rc, wantLine, stdout.String(), stderr.String())
	}
}

func TestD0761AC3_CheckShScrubsBindEnvBeforeGoTest(t *testing.T) {
	top := d0761RepoTop(t)
	checkPath := filepath.Join(top, "z-nile", "check.sh")
	raw, err := os.ReadFile(checkPath)
	if err != nil {
		t.Fatalf("read %s: %v", checkPath, err)
	}
	text := string(raw)
	if !strings.Contains(text, "pickman_signal_jail -- go test") {
		t.Fatalf("z-nile/check.sh lost required 'pickman_signal_jail -- go test' invocation")
	}

	// Extract go_test_guarded() { ... } from z-nile/check.sh.
	lines := strings.Split(text, "\n")
	var fnLines []string
	inFn := false
	for _, line := range lines {
		if strings.HasPrefix(line, "go_test_guarded() {") {
			inFn = true
		}
		if inFn {
			fnLines = append(fnLines, line)
			if line == "}" {
				break
			}
		}
	}
	if len(fnLines) < 2 {
		t.Fatalf("could not extract go_test_guarded() from z-nile/check.sh")
	}

	probeDir := t.TempDir()
	outFile := filepath.Join(probeDir, "seen.txt")
	writeFile(t, filepath.Join(probeDir, "go.mod"), "module d0761gateprobe\n\ngo 1.24.0\n")
	writeFile(t, filepath.Join(probeDir, "probe_test.go"), fmt.Sprintf(`package d0761gateprobe

import (
	"os"
	"testing"
)

func TestGateEnv(t *testing.T) {
	got := "BM=" + os.Getenv("ZN_BIND_MEMBERS") + ";BE=" + os.Getenv("ZN_BIND_EARLY") + ";K=" + os.Getenv("KEEP_D0761")
	if err := os.WriteFile(%q, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ZN_BIND_MEMBERS") != "" || os.Getenv("ZN_BIND_EARLY") != "" {
		t.Fatalf("go_test_guarded leaked bind env: %%s", got)
	}
}
`, outFile))

	harness := strings.Join(fnLines, "\n") + `
go_test_pkgs=(.)
go_test_flags() { printf '%s\n' -count=1 .; }
pickman_signal_jail() { [ "$1" = -- ] && shift; "$@"; }
go_in() {
  if [ "$1" = go ] && [ "$2" = run ] && [ "$3" = ./cmd/sigguard ]; then
    return 0
  fi
  (cd "$PROBE_DIR" && "$@")
}
go_test_guarded
`
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", harness)
	cmd.Env = append(os.Environ(),
		"PROBE_DIR="+probeDir,
		"GOTELEMETRY=off",
		"ZN_BIND_MEMBERS=c0999",
		"ZN_BIND_EARLY=1",
		"KEEP_D0761=ok",
	)
	out, err := cmd.CombinedOutput()
	gotBytes, _ := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("go_test_guarded failed under ambient bind env: %v\nseen=%q\n%s", err, string(gotBytes), out)
	}
	if string(gotBytes) != "BM=;BE=;K=ok" {
		t.Fatalf("go_test_guarded child saw %q, want %q", string(gotBytes), "BM=;BE=;K=ok")
	}
}

func TestD0761AC4_QueryTestPassesUnderAmbientBindEnv(t *testing.T) {
	top := d0761RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestBasicQueryCommands$", "./internal/cmd/query")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(),
		"GOTELEMETRY=off",
		"ZN_BIND_MEMBERS=c0999",
		"ZN_BIND_EARLY=1",
	)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil || !strings.Contains(text, "--- PASS: TestBasicQueryCommands") ||
		strings.Contains(text, "--- FAIL:") || strings.Contains(text, "--- SKIP:") {
		t.Fatalf("TestBasicQueryCommands failed under ambient ZN_BIND_MEMBERS/ZN_BIND_EARLY: %v\n%s", err, text)
	}
}
