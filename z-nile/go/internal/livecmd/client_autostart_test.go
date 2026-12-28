package livecmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func withTempRepo(t *testing.T) (repo, state string) {
	t.Helper()
	repo = t.TempDir()
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// affected: local (saves cwd before chdir to temp repo)
	prev, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
	return repo, filepath.Join(repo, ".cache", "live")
}

func swapAutostartGuard(t *testing.T, fn func() error) *atomic.Int64 {
	t.Helper()
	var calls atomic.Int64
	orig := autostartGuard
	autostartGuard = func() error {
		calls.Add(1)
		return fn()
	}
	t.Cleanup(func() { autostartGuard = orig })
	return &calls
}

func allowDefaultEnv(extra ...string) []string {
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
	env = append(env, "ZN_LIVE_ALLOW_DEFAULT=1")
	return append(env, extra...)
}

// TestClientColdDefaultRefusesWithoutPrepare verifies that a cold default-dir write op
// calls autostartGuard before where.Prepare and refuses cleanly without creating the state dir.
// serial: swaps package-level autostartGuard and changes working directory
func TestClientColdDefaultRefusesWithoutPrepare(t *testing.T) {
	// serial: swaps package-level autostartGuard and changes working directory
	t.Run("missing default dir", func(t *testing.T) {
		_, state := withTempRepo(t)
		t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
		t.Setenv("ZN_LIVE_NO_START", "")
		t.Setenv("ZN_LIVE_DIR", "")
		refErr := errors.New("outer sandbox prevents autostarting the default daemon")
		calls := swapAutostartGuard(t, func() error { return refErr })

		var out, errb bytes.Buffer
		code := RunLive([]string{"emit", "landed"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
		if code != ExitUnavailable {
			t.Fatalf("code = %d, want %d (stderr=%q)", code, ExitUnavailable, errb.String())
		}
		if calls.Load() != 1 {
			t.Fatalf("guard calls = %d, want 1", calls.Load())
		}
		if !strings.Contains(errb.String(), refErr.Error()) {
			t.Fatalf("stderr %q does not contain %q", errb.String(), refErr.Error())
		}
		if _, err := os.Lstat(state); !os.IsNotExist(err) {
			t.Fatalf("refused cold start created %s: %v", state, err)
		}
	})

	// serial: swaps package-level autostartGuard and changes working directory
	t.Run("existing empty default dir", func(t *testing.T) {
		_, state := withTempRepo(t)
		if err := os.MkdirAll(state, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
		t.Setenv("ZN_LIVE_NO_START", "")
		t.Setenv("ZN_LIVE_DIR", "")
		refErr := errors.New("outer sandbox prevents autostarting the default daemon")
		calls := swapAutostartGuard(t, func() error { return refErr })

		var out, errb bytes.Buffer
		code := RunLive([]string{"emit", "landed"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
		if code != ExitUnavailable {
			t.Fatalf("code = %d, want %d (stderr=%q)", code, ExitUnavailable, errb.String())
		}
		if calls.Load() != 1 {
			t.Fatalf("guard calls = %d, want 1", calls.Load())
		}
		if !strings.Contains(errb.String(), refErr.Error()) {
			t.Fatalf("stderr %q does not contain %q", errb.String(), refErr.Error())
		}
		if _, err := os.Lstat(filepath.Join(state, "lock")); !os.IsNotExist(err) {
			t.Fatalf("refused cold start created lock file: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(state, "socket")); !os.IsNotExist(err) {
			t.Fatalf("refused cold start created socket file: %v", err)
		}
	})
}

// TestClientWarmDefaultSkipsGuard verifies that a warm dial to an already-running default daemon
// never calls autostartGuard and completes with exit 0.
// serial: swaps package-level autostartGuard and changes working directory
func TestClientWarmDefaultSkipsGuard(t *testing.T) {
	_, state := withTempRepo(t)
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	sockDir, err := os.MkdirTemp("", "d0753-w-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s.sock")
	fakePoolDaemon(t, sock, `{"ok":true}`)
	if err := os.WriteFile(filepath.Join(state, "socket"), []byte(sock), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
	t.Setenv("ZN_LIVE_NO_START", "")
	t.Setenv("ZN_LIVE_DIR", "")
	calls := swapAutostartGuard(t, func() error {
		return errors.New("guard must not be called on warm dial")
	})

	var out, errb bytes.Buffer
	code := RunLive([]string{"emit", "landed"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
	if code != ExitOK {
		t.Fatalf("code = %d, want %d (stderr=%q)", code, ExitOK, errb.String())
	}
	if calls.Load() != 0 {
		t.Fatalf("guard calls = %d, want 0", calls.Load())
	}
}

// TestClientNamedDirSkipsGuard verifies that a named fixture directory (--dir) skips autostartGuard
// and proceeds to where.Prepare + autostart.
// serial: swaps package-level autostartGuard and changes working directory
func TestClientNamedDirSkipsGuard(t *testing.T) {
	withTempRepo(t)
	namedDir := filepath.Join(t.TempDir(), "named-live")
	t.Setenv("ZN_LIVE_NO_START", "")
	t.Setenv("ZN_LIVE_DIR", "")
	calls := swapAutostartGuard(t, func() error {
		return errors.New("guard must not be called for named dir")
	})

	var out, errb bytes.Buffer
	code := RunLive([]string{"emit", "landed", "--dir", namedDir}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
	if calls.Load() != 0 {
		t.Fatalf("guard calls = %d, want 0", calls.Load())
	}
	if _, err := os.Stat(namedDir); err != nil {
		t.Fatalf("named dir should have been prepared: %v", err)
	}
	if code != ExitUnavailable || !strings.Contains(errb.String(), "refusing live daemon autostart from test binary") {
		t.Fatalf("expected named dir to reach autostart; got code=%d stderr=%q", code, errb.String())
	}
}

// TestClientColdDefaultAllowsWhenGuardNil verifies that when autostartGuard returns nil,
// a cold default-dir write op calls where.Prepare and reaches autostart.
// serial: swaps package-level autostartGuard and changes working directory
func TestClientColdDefaultAllowsWhenGuardNil(t *testing.T) {
	_, state := withTempRepo(t)
	t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
	t.Setenv("ZN_LIVE_NO_START", "")
	t.Setenv("ZN_LIVE_DIR", "")
	calls := swapAutostartGuard(t, func() error { return nil })

	var out, errb bytes.Buffer
	code := RunLive([]string{"emit", "landed"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
	if calls.Load() != 1 {
		t.Fatalf("guard calls = %d, want 1", calls.Load())
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatalf("allowed cold start should have prepared %s: %v", state, err)
	}
	if code != ExitUnavailable || !strings.Contains(errb.String(), "refusing live daemon autostart from test binary") {
		t.Fatalf("expected allowed cold start to reach autostart; got code=%d stderr=%q", code, errb.String())
	}
}

// TestClientNoStartEnvAndUsageSkipGuard verifies that ZN_LIVE_NO_START=1 in Options.Env,
// invalid usage, and read ops (index-list) all skip autostartGuard and do not create the state dir.
// serial: swaps package-level autostartGuard and changes working directory
func TestClientNoStartEnvAndUsageSkipGuard(t *testing.T) {
	// serial: swaps package-level autostartGuard and changes working directory
	t.Run("ZN_LIVE_NO_START in Options.Env", func(t *testing.T) {
		_, state := withTempRepo(t)
		t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
		t.Setenv("ZN_LIVE_NO_START", "")
		t.Setenv("ZN_LIVE_DIR", "")
		calls := swapAutostartGuard(t, func() error { return errors.New("should not run") })

		var out, errb bytes.Buffer
		code := RunLive([]string{"emit", "landed"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv("ZN_LIVE_NO_START=1")})
		if code != ExitUnavailable {
			t.Fatalf("code = %d, want %d (stderr=%q)", code, ExitUnavailable, errb.String())
		}
		if calls.Load() != 0 {
			t.Fatalf("guard calls = %d, want 0", calls.Load())
		}
		if _, err := os.Lstat(state); !os.IsNotExist(err) {
			t.Fatalf("ZN_LIVE_NO_START=1 created %s: %v", state, err)
		}
	})

	// serial: swaps package-level autostartGuard and changes working directory
	t.Run("invalid usage", func(t *testing.T) {
		_, state := withTempRepo(t)
		t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
		t.Setenv("ZN_LIVE_NO_START", "")
		t.Setenv("ZN_LIVE_DIR", "")
		calls := swapAutostartGuard(t, func() error { return errors.New("should not run") })

		var out, errb bytes.Buffer
		code := RunLive([]string{"register"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
		if code != ExitUsage {
			t.Fatalf("code = %d, want %d (stderr=%q)", code, ExitUsage, errb.String())
		}
		if calls.Load() != 0 {
			t.Fatalf("guard calls = %d, want 0", calls.Load())
		}
		if _, err := os.Lstat(state); !os.IsNotExist(err) {
			t.Fatalf("invalid usage created %s: %v", state, err)
		}
	})

	// serial: swaps package-level autostartGuard and changes working directory
	t.Run("read op index-list", func(t *testing.T) {
		_, state := withTempRepo(t)
		t.Setenv("ZN_LIVE_ALLOW_DEFAULT", "1")
		t.Setenv("ZN_LIVE_NO_START", "")
		t.Setenv("ZN_LIVE_DIR", "")
		calls := swapAutostartGuard(t, func() error { return errors.New("should not run") })

		var out, errb bytes.Buffer
		code := RunLive([]string{"index-list"}, Options{Stdout: &out, Stderr: &errb, Env: allowDefaultEnv()})
		if code != ExitUnavailable {
			t.Fatalf("code = %d, want %d (stderr=%q)", code, ExitUnavailable, errb.String())
		}
		if calls.Load() != 0 {
			t.Fatalf("guard calls = %d, want 0", calls.Load())
		}
		if _, err := os.Lstat(state); !os.IsNotExist(err) {
			t.Fatalf("read op created %s: %v", state, err)
		}
	})
}

// serial: changes the process's environment (t.Setenv)
func TestAutostartBudget(t *testing.T) {
	t.Setenv("ZN_LIVE_CALL_BUDGET", "")
	if got := autostartBudget(nil); got != 2*time.Second {
		t.Fatalf("nil env with unset ZN_LIVE_CALL_BUDGET = %v, want 2s", got)
	}
	t.Setenv("ZN_LIVE_CALL_BUDGET", "20")
	if got := autostartBudget(nil); got != 20*time.Second {
		t.Fatalf("nil env with ZN_LIVE_CALL_BUDGET=20 = %v, want 20s", got)
	}

	cases := []struct {
		name string
		env  []string
		want time.Duration
	}{
		{"empty slice ignores process env", []string{}, 2 * time.Second},
		{"empty value", []string{"ZN_LIVE_CALL_BUDGET="}, 2 * time.Second},
		{"invalid", []string{"ZN_LIVE_CALL_BUDGET=abc"}, 2 * time.Second},
		{"zero", []string{"ZN_LIVE_CALL_BUDGET=0"}, 2 * time.Second},
		{"negative", []string{"ZN_LIVE_CALL_BUDGET=-5"}, 2 * time.Second},
		{"below floor", []string{"ZN_LIVE_CALL_BUDGET=1"}, 2 * time.Second},
		{"equal to floor", []string{"ZN_LIVE_CALL_BUDGET=2"}, 2 * time.Second},
		{"fractional above floor", []string{"ZN_LIVE_CALL_BUDGET=2.5"}, 2500 * time.Millisecond},
		{"twenty seconds", []string{"ZN_LIVE_CALL_BUDGET=20"}, 20 * time.Second},
		{"duplicate last empty wins", []string{"ZN_LIVE_CALL_BUDGET=20", "ZN_LIVE_CALL_BUDGET="}, 2 * time.Second},
		{"duplicate last short wins", []string{"ZN_LIVE_CALL_BUDGET=20", "ZN_LIVE_CALL_BUDGET=1"}, 2 * time.Second},
		{"duplicate last wide wins", []string{"ZN_LIVE_CALL_BUDGET=", "ZN_LIVE_CALL_BUDGET=15"}, 15 * time.Second},
	}
	for _, tc := range cases {
		if got := autostartBudget(tc.env); got != tc.want {
			t.Errorf("%s (%v): got %v, want %v", tc.name, tc.env, got, tc.want)
		}
	}
}
