// SEQUESTERED acceptance tests for d0749 (standard library only).
// Verifies black-box routing in z-nile/lib/fence.sh and KindSignal allowlist behavior in znlive pool-exec.
package d0749_test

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

func d0749RepoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("D0749_TOP")); top != "" {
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

func TestD0749AC1_FenceRoutesGoVetAndGoRunToPool(t *testing.T) {
	top := d0749RepoTop(t)
	fenceSrc := filepath.Join(top, "z-nile", "lib", "fence.sh")
	fenceBytes, err := os.ReadFile(fenceSrc)
	if err != nil {
		t.Fatalf("read %s: %v", fenceSrc, err)
	}

	base := t.TempDir()
	binDir := filepath.Join(base, "bin-darwin")
	repoDir := filepath.Join(base, "repo")
	znileDir := filepath.Join(repoDir, "z-nile")
	copiedFence := filepath.Join(znileDir, "lib", "fence.sh")
	poolLog := filepath.Join(base, "pool.log")
	directLog := filepath.Join(base, "direct.log")
	stateDir := filepath.Join(base, "state")

	if err := os.MkdirAll(filepath.Join(znileDir, "lib"), 0o755); err != nil {
		t.Fatalf("mkdir lib: %v", err)
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	if err := os.WriteFile(copiedFence, fenceBytes, 0o644); err != nil {
		t.Fatalf("copy fence.sh: %v", err)
	}
	if out, err := exec.Command("git", "init", "-q", "-b", "main", repoDir).CombinedOutput(); err != nil {
		t.Fatalf("git init %s: %v (%s)", repoDir, err, out)
	}

	// Simulated Darwin where nested /usr/bin/sandbox-exec returns EPERM (exit 71).
	writeExec(t, filepath.Join(binDir, "uname"), "#!/bin/sh\necho Darwin\n")
	writeExec(t, filepath.Join(binDir, "go"), "#!/bin/sh\necho DIRECT_GO_RAN:$*\nexit 0\n")
	writeExec(t, filepath.Join(binDir, "python3"), "#!/bin/sh\necho PYTHON_RAN:$*\nexit 0\n")
	fakeLive := filepath.Join(binDir, "znlive")
	writeExec(t, fakeLive, fmt.Sprintf(`#!/bin/sh
echo "POOL:$*" >> %q
if [ "$1" = "pool-status" ]; then
  echo '{"ok":true,"can_sandbox":true}'
  exit 0
fi
sf=""; prev=""
for a in "$@"; do
  if [ "$prev" = "--status-file" ]; then sf="$a"; fi
  prev="$a"
done
case "$FAKE_POOL_MODE" in
  ok)
    printf '{"ran":true,"exit_code":0,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n' > "$sf"
    echo "POOL_OK:$*"
    exit 0 ;;
  child-2)
    printf '{"ran":true,"exit_code":2,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n' > "$sf"
    exit 2 ;;
  unavail)
    exit 3 ;;
esac
exit 2
`, poolLog))

	runCase := func(name, mode, poolEnv, cmdStr string) (int, string, string, string, string) {
		t.Helper()
		_ = os.Remove(poolLog)
		_ = os.Remove(directLog)
		harness := fmt.Sprintf(`source "$1"
_pickman_signal_jail_outer_confined() { return 1; }
_pickman_signal_jail_sandbox_exec() { echo "DIRECT:$*" >> %q; echo "sandbox-exec: sandbox_apply: Operation not permitted" >&2; return 71; }
pickman_signal_jail --require -- %s
`, directLog, cmdStr)
		cmd := exec.Command("bash", "-c", harness, "_", copiedFence)
		cmd.Dir = znileDir
		pathVal := binDir + string(os.PathListSeparator) + os.Getenv("PATH")
		cmd.Env = []string{
			"PATH=" + pathVal,
			"HOME=" + base,
			"TMPDIR=" + base,
			"ZN_LIVE=",
			"ZN_LIVE_DIR=" + stateDir,
			"ZN_LIVE_BIN=" + fakeLive,
			"ZN_TEST_POOL=" + poolEnv,
			"FAKE_POOL_MODE=" + mode,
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

	pooled := []struct {
		name string
		cmd  string
		want string
	}{
		{"go vet", "go vet ./internal/testpool", "-- go vet ./internal/testpool"},
		{"go run", "go run ./cmd/sigguard .", "-- go run ./cmd/sigguard ."},
		{"full-path go vet", "/usr/local/go/bin/go vet ./...", "-- /usr/local/go/bin/go vet ./..."},
		{"full-path go run", "/usr/local/go/bin/go run ./cmd/gobudget", "-- /usr/local/go/bin/go run ./cmd/gobudget"},
		{"go test", "go test ./...", "-- go test ./..."},
		{"dot-test binary", "./pkg.test -test.v", "-- ./pkg.test -test.v"},
	}
	for _, tc := range pooled {
		rc, _, stderr, pLog, dLog := runCase(tc.name, "ok", "on", tc.cmd)
		if rc != 0 {
			t.Errorf("%s: want exit 0 via pool, got %d (stderr=%q pool=%q direct=%q)", tc.name, rc, stderr, pLog, dLog)
		}
		if !strings.Contains(pLog, "pool-exec --kind signal") || !strings.Contains(pLog, tc.want) {
			t.Errorf("%s: pool log missing signal pool-exec %q: %q", tc.name, tc.want, pLog)
		}
		if dLog != "" {
			t.Errorf("%s: unexpectedly invoked direct sandbox-exec: %q", tc.name, dLog)
		}
	}

	// Child non-zero exit with ran:true must NOT fall back to direct sandbox-exec.
	for _, tc := range []struct {
		name string
		cmd  string
	}{
		{"go vet child exit 2", "go vet ./pkg"},
		{"go run child exit 2", "go run ./cmd/sigguard ."},
	} {
		rc, _, stderr, pLog, dLog := runCase(tc.name, "child-2", "on", tc.cmd)
		if rc != 2 || !strings.Contains(pLog, "pool-exec") || dLog != "" {
			t.Errorf("%s: want exit 2 with pool-exec and no fallback, got rc=%d stderr=%q pool=%q direct=%q", tc.name, rc, stderr, pLog, dLog)
		}
	}

	// Unavailable pool (exit 3 without ran:true) must fall back to direct sandbox-exec (which fails closed with exit 1 on EPERM).
	for _, tc := range []struct {
		name string
		cmd  string
	}{
		{"go vet unavail fallback", "go vet ./pkg"},
		{"go run unavail fallback", "go run ./cmd/sigguard ."},
		{"ZN_TEST_POOL=off go vet", "go vet ./pkg"},
		{"ZN_TEST_POOL=off go run", "go run ./cmd/sigguard ."},
	} {
		mode, poolEnv := "unavail", "on"
		if strings.HasPrefix(tc.name, "ZN_TEST_POOL=off") {
			mode, poolEnv = "ok", "off"
		}
		rc, _, _, pLog, dLog := runCase(tc.name, mode, poolEnv, tc.cmd)
		if rc == 0 || !strings.Contains(dLog, "DIRECT:") {
			t.Errorf("%s: want fail-closed direct fallback, got rc=%d pool=%q direct=%q", tc.name, rc, pLog, dLog)
		}
		if poolEnv == "off" && pLog != "" {
			t.Errorf("%s: ZN_TEST_POOL=off unexpectedly invoked pool: %q", tc.name, pLog)
		}
		if poolEnv == "on" && !strings.Contains(pLog, "pool-exec") {
			t.Errorf("%s: unavail case did not attempt pool-exec first: %q", tc.name, pLog)
		}
	}

	// Disallowed commands must never invoke pool-exec and must fail closed when nested sandbox-exec fails.
	refused := []string{
		"go build ./...",
		"go install ./...",
		"go generate ./...",
		"go mod tidy",
		"go",
		"bash -c true",
		"/bin/sh -c true",
		"python3 -c 'print(1)'",
	}
	for _, cmdStr := range refused {
		rc, _, _, pLog, dLog := runCase("refused "+cmdStr, "ok", "on", cmdStr)
		if pLog != "" {
			t.Errorf("refused %q: unexpectedly invoked pool-exec: %q", cmdStr, pLog)
		}
		if rc == 0 || !strings.Contains(dLog, "DIRECT:") {
			t.Errorf("refused %q: want fail-closed direct path, got rc=%d direct=%q", cmdStr, rc, dLog)
		}
	}
}

func TestD0749AC2_PoolValidateCommandAllowlist(t *testing.T) {
	top := d0749RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	work := t.TempDir()
	znliveBin := filepath.Join(work, "znlive")
	stateDir := filepath.Join(work, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}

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

	// Wait until pool-status responds.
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

	poolExec := func(kind string, cmdArgs ...string) (int, string, string) {
		t.Helper()
		args := []string{
			"pool-exec", "--dir", stateDir,
			"--kind", kind,
			"--checkout", top,
			"--cwd", goDir,
			"--",
		}
		args = append(args, cmdArgs...)
		cmd := exec.Command(znliveBin, args...)
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		rc := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				rc = ee.ExitCode()
			} else {
				t.Fatalf("pool-exec %s %v: %v", kind, cmdArgs, err)
			}
		}
		return rc, stdout.String(), stderr.String()
	}

	if runtime.GOOS != "darwin" {
		rc, _, stderr := poolExec("signal", "go", "vet", "./internal/testpool")
		if rc != 3 {
			t.Fatalf("non-darwin pool-exec want exit 3, got %d (stderr=%q)", rc, stderr)
		}
		return
	}

	allowed := []struct {
		name string
		cmd  []string
		run  bool
	}{
		{"go vet", []string{"go", "vet", "./internal/testpool"}, true},
		{"go run", []string{"go", "run", "./cmd/sigguard", "."}, true},
		{"go test", []string{"go", "test", "-run", "^TestValidateCommand$", "./internal/testpool"}, true},
		{"dot-test binary", []string{"./pkg.test", "-test.v"}, false},
	}
	for _, tc := range allowed {
		rc, stdout, stderr := poolExec("signal", tc.cmd...)
		if strings.Contains(stderr, "disallowed") {
			t.Errorf("%s (%v): erroneously rejected as disallowed: rc=%d stderr=%q", tc.name, tc.cmd, rc, stderr)
			continue
		}
		if status.CanSandbox {
			if tc.run && rc != 0 {
				t.Errorf("%s (%v): want exit 0 through live signal pool, got %d (stdout=%q stderr=%q)", tc.name, tc.cmd, rc, stdout, stderr)
			}
		} else {
			if rc != 3 || !strings.Contains(stderr, "sandbox-exec unavailable") {
				t.Errorf("%s (%v): with can_sandbox=false want exit 3 (sandbox-exec unavailable), got rc=%d stderr=%q", tc.name, tc.cmd, rc, stderr)
			}
		}
	}

	disallowed := []struct {
		kind string
		cmd  []string
	}{
		{"signal", []string{"go", "build", "./..."}},
		{"signal", []string{"go", "install", "./..."}},
		{"signal", []string{"go", "generate", "./..."}},
		{"signal", []string{"go", "mod", "tidy"}},
		{"signal", []string{"go"}},
		{"signal", []string{"bash", "-c", "true"}},
		{"signal", []string{"/bin/sh", "-c", "true"}},
		{"signal", []string{"python3", "-c", "print(1)"}},
		{"signal", []string{"curl", "https://example.invalid"}},
		{"signal", []string{".test"}},
		{"spec", []string{"go", "vet", "./internal/testpool"}},
		{"spec", []string{"go", "run", "./cmd/sigguard", "."}},
	}
	for _, tc := range disallowed {
		rc, _, stderr := poolExec(tc.kind, tc.cmd...)
		if rc != 1 || !strings.Contains(stderr, "disallowed") {
			t.Errorf("disallowed %s %v: want exit 1 with disallowed refusal, got rc=%d stderr=%q", tc.kind, tc.cmd, rc, stderr)
		}
	}
}
