package d0753_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func d0753Bin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("D0753_ZNLIVE_BIN")
	if bin == "" {
		t.Fatal("D0753_ZNLIVE_BIN must point to a built znlive binary")
	}
	return bin
}

func d0753CleanEnv(sockDir string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(k, "ZN_LIVE"):
		case k == "ZN_BOUNDED_DEADLINE", k == "PICKMAN_FENCE_SPECS", k == "PICKMAN_TEST_FENCE":
		default:
			env = append(env, kv)
		}
	}
	env = append(env,
		"ZN_LIVE_SOCKDIR="+sockDir,
		"ZN_LIVE_CALL_BUDGET=5",
	)
	return append(env, extra...)
}

func d0753ShortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "d0753-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	realDir, err := filepath.EvalSymlinks(d)
	if err != nil {
		t.Fatal(err)
	}
	return realDir
}

func d0753FakeRepo(t *testing.T, base, name string) string {
	t.Helper()
	repo := filepath.Join(base, name)
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

func d0753Shutdown(bin, stateDir string, env []string) {
	cmd := exec.Command(bin, "shutdown", "--dir", stateDir)
	cmd.Env = env
	_ = cmd.Run()
}

func d0753CanApplySandbox() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
		return false
	}
	return exec.Command("/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)", "/usr/bin/true").Run() == nil
}

func d0753WaitForStatus(bin, stateDir string, env []string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		cmd := exec.Command(bin, "status", "--dir", stateDir)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		lastErr = errors.New(strings.TrimSpace(string(out)) + " (" + err.Error() + ")")
		time.Sleep(25 * time.Millisecond)
	}
	return lastErr
}

// TestD0753AC1_SandboxedClientRefusesDefaultAutostart proves that a sandboxed client invoking a write op
// against a cold default state directory refuses to autostart the shared daemon (exit 3, "outer sandbox prevents"),
// both when <main>/.cache/live does not exist yet and when it already exists with no daemon listening.
func TestD0753AC1_SandboxedClientRefusesDefaultAutostart(t *testing.T) {
	bin := d0753Bin(t)
	base := d0753ShortDir(t)
	sockDir := filepath.Join(base, "sock")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := d0753CleanEnv(sockDir, "ZN_LIVE_ALLOW_DEFAULT=1")
	canNest := d0753CanApplySandbox()

	runClient := func(cwd string, args ...string) (int, string) {
		t.Helper()
		var cmd *exec.Cmd
		if canNest {
			profile := "(version 1)(allow default)(deny signal (target others))"
			argv := append([]string{"-p", profile, "--", bin}, args...)
			cmd = exec.Command("/usr/bin/sandbox-exec", argv...)
		} else {
			cmd = exec.Command(bin, args...)
		}
		cmd.Dir = cwd
		cmd.Env = env
		var errb bytes.Buffer
		cmd.Stderr = &errb
		cmd.Stdout = &bytes.Buffer{}
		err := cmd.Run()
		if err == nil {
			return 0, errb.String()
		}
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("unexpected exec error: %v", err)
		}
		return ee.ExitCode(), errb.String()
	}

	// Case A: <main>/.cache/live does not exist yet.
	repoA := d0753FakeRepo(t, base, "repo-missing")
	stateA := filepath.Join(repoA, ".cache", "live")
	t.Cleanup(func() { d0753Shutdown(bin, stateA, env) })
	code, stderr := runClient(repoA, "emit", "landed")
	if code != 3 {
		t.Fatalf("cold missing default dir: exit %d, want 3 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stderr, "outer sandbox prevents") {
		t.Fatalf("cold missing default dir: stderr=%q, want substring %q", stderr, "outer sandbox prevents")
	}
	if _, err := os.Lstat(stateA); !os.IsNotExist(err) {
		t.Fatalf("refused autostart must not create %s (lstat=%v)", stateA, err)
	}

	// Case B: <main>/.cache/live already exists with no daemon listening.
	repoB := d0753FakeRepo(t, base, "repo-existing")
	stateB := filepath.Join(repoB, ".cache", "live")
	if err := os.MkdirAll(stateB, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d0753Shutdown(bin, stateB, env) })
	code, stderr = runClient(repoB, "beat", "--cli", "test", "--pid", "1234")
	if code != 3 {
		t.Fatalf("cold existing default dir: exit %d, want 3 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stderr, "outer sandbox prevents") {
		t.Fatalf("cold existing default dir: stderr=%q, want substring %q", stderr, "outer sandbox prevents")
	}
	for _, artifact := range []string{"socket", "daemon.log"} {
		if _, err := os.Lstat(filepath.Join(stateB, artifact)); !os.IsNotExist(err) {
			t.Fatalf("refused autostart must not create %s (lstat=%v)", filepath.Join(stateB, artifact), err)
		}
	}
}

// TestD0753AC2_NamedFixtureDirAutostarts proves that a write op targeting a named fixture state directory
// (--dir <tmp>) still autostarts a daemon and succeeds even when the client runs inside an outer sandbox.
func TestD0753AC2_NamedFixtureDirAutostarts(t *testing.T) {
	bin := d0753Bin(t)
	base := d0753ShortDir(t)
	sockDir := filepath.Join(base, "sock")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(base, "named-live")
	env := d0753CleanEnv(sockDir)
	t.Cleanup(func() { d0753Shutdown(bin, stateDir, env) })

	cmd := exec.Command(bin, "emit", "landed", "--dir", stateDir, "--idle-exit", "15s")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("named fixture dir autostart failed: %v\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(stateDir, "socket")); err != nil {
		t.Fatalf("expected socket pointer in named fixture dir %s: %v", stateDir, err)
	}
}

// TestD0753AC3_WarmDefaultAndUnsandboxedAutostart proves that a sandboxed client still reaches an
// already-running default-dir daemon without refusing, and (when running outside an outer sandbox)
// an unsandboxed host still autostarts a cold default-dir daemon.
func TestD0753AC3_WarmDefaultAndUnsandboxedAutostart(t *testing.T) {
	bin := d0753Bin(t)
	base := d0753ShortDir(t)
	sockDir := filepath.Join(base, "sock")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := d0753CleanEnv(sockDir, "ZN_LIVE_ALLOW_DEFAULT=1")

	// Subcheck 1: warm default-dir write succeeds even inside an outer sandbox.
	warmRepo := d0753FakeRepo(t, base, "repo-warm")
	warmState := filepath.Join(warmRepo, ".cache", "live")
	if err := os.MkdirAll(warmState, 0o700); err != nil {
		t.Fatal(err)
	}
	serve := exec.Command(bin, "serve", "--dir", warmState, "--sock-dir", sockDir, "--idle-exit", "20s")
	serve.Env = env
	if err := serve.Start(); err != nil {
		t.Fatalf("start warm serve: %v", err)
	}
	t.Cleanup(func() {
		d0753Shutdown(bin, warmState, env)
		_ = serve.Wait()
	})
	if err := d0753WaitForStatus(bin, warmState, env, 5*time.Second); err != nil {
		t.Fatalf("warm daemon never became ready: %v", err)
	}
	canNest := d0753CanApplySandbox()
	var warmCmd *exec.Cmd
	if canNest {
		warmCmd = exec.Command("/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)(deny signal (target others))", "--", bin, "emit", "landed")
	} else {
		warmCmd = exec.Command(bin, "emit", "landed")
	}
	warmCmd.Dir = warmRepo
	warmCmd.Env = env
	if out, err := warmCmd.CombinedOutput(); err != nil {
		t.Fatalf("warm default-dir write failed: %v\n%s", err, string(out))
	}

	// Subcheck 2: unsandboxed cold default-dir autostart succeeds when not already inside an outer sandbox.
	if !canNest {
		t.Log("NOTE: outer sandbox active or non-macOS; unsandboxed cold default-dir subcheck covered by AC4 unit test and unjailed runs")
		return
	}
	coldRepo := d0753FakeRepo(t, base, "repo-cold")
	coldState := filepath.Join(coldRepo, ".cache", "live")
	t.Cleanup(func() { d0753Shutdown(bin, coldState, env) })
	coldCmd := exec.Command(bin, "emit", "landed")
	coldCmd.Dir = coldRepo
	coldCmd.Env = env
	if out, err := coldCmd.CombinedOutput(); err != nil {
		t.Fatalf("unsandboxed cold default-dir autostart failed: %v\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(coldState, "socket")); err != nil {
		t.Fatalf("expected socket pointer in %s after unsandboxed autostart: %v", coldState, err)
	}
}
