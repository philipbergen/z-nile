package testpool_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
	"znile/internal/testpool"
)

// serial: a subprocess helper that other tests start
func TestPoolWorkerHelperProcess(t *testing.T) {
	if os.Getenv("ZN_TP_TEST_HELPER") != "1" {
		return
	}
	sweepFn := func(_, _ int) (int, error) { return 0, nil }
	if os.Getenv("ZN_TP_FAIL_SWEEP") == "1" {
		sweepFn = func(_, _ int) (int, error) { return 0, errors.New("forced sweep failure") }
	}
	var execBin string
	var execPrefix []string
	if os.Getenv("ZN_TP_WITH_EXEC") == "1" {
		execBin, execPrefix = os.Args[0], []string{"-test.run=^TestPoolExecHelperProcess$", "--"}
	}
	os.Exit(testpool.RunWorkerWith(testpool.WorkerConfig{
		Kind:        os.Getenv("ZN_TP_KIND"),
		ScratchRoot: os.Getenv("ZN_TP_SCRATCH"),
		ParentPID:   os.Getppid(),
		ExecBin:     execBin,
		ExecPrefix:  execPrefix,
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Sweep:       sweepFn,
	}))
}

type testHandle struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *testHandle) PID() int              { return h.cmd.Process.Pid }
func (h *testHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *testHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *testHandle) Wait() error           { return h.cmd.Wait() }
func (h *testHandle) Kill() error           { return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond) }

func newHelperSpawner(failSweep *bool) testpool.Spawner {
	return func(_ context.Context, spec testpool.SpawnSpec) (testpool.WorkerHandle, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPoolWorkerHelperProcess$")
		env := append(os.Environ(),
			"ZN_TP_TEST_HELPER=1",
			"ZN_TP_KIND="+spec.Key.Kind,
			"ZN_TP_SCRATCH="+spec.ScratchRoot,
		)
		if failSweep != nil && *failSweep {
			env = append(env, "ZN_TP_FAIL_SWEEP=1")
			*failSweep = false
		}
		cmd.Env = env
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return &testHandle{cmd: cmd, stdin: in, stdout: out}, nil
	}
}

func TestValidateCommand(t *testing.T) {
	t.Parallel()
	good := []struct {
		kind string
		cmd  []string
	}{
		{testpool.KindSpec, []string{"lune", "run", "tests/run", "--", "a.spec.luau"}},
		{testpool.KindSpec, []string{"/opt/bin/lune", "run", "tests/run.luau"}},
		{testpool.KindSpec, []string{"lune", "run", "z-nile/tests/run"}},
		{testpool.KindSignal, []string{"go", "test", "./..."}},
		{testpool.KindSignal, []string{"/usr/local/go/bin/go", "test", "-count=1", "./pkg"}},
		{testpool.KindSignal, []string{"go", "vet", "./..."}},
		{testpool.KindSignal, []string{"/usr/local/go/bin/go", "vet", "./pkg"}},
		{testpool.KindSignal, []string{"go", "run", "./cmd/sigguard", "."}},
		{testpool.KindSignal, []string{"/usr/local/go/bin/go", "run", "./cmd/gobudget"}},
		{testpool.KindSignal, []string{"./pkg.test", "-test.v"}},
	}
	for _, tc := range good {
		if err := testpool.ValidateCommand(tc.kind, tc.cmd); err != nil {
			t.Errorf("ValidateCommand(%s, %v) unexpected error: %v", tc.kind, tc.cmd, err)
		}
	}
	bad := []struct {
		kind string
		cmd  []string
	}{
		{testpool.KindSpec, nil},
		{testpool.KindSpec, []string{"/bin/sh", "-c", "echo hi"}},
		{testpool.KindSpec, []string{"lune", "run", "other.luau"}},
		{testpool.KindSpec, []string{"go", "test", "./..."}},
		{testpool.KindSpec, []string{"go", "vet", "./..."}},
		{testpool.KindSpec, []string{"go", "run", "./cmd/sigguard", "."}},
		{testpool.KindSignal, []string{"bash", "-c", "true"}},
		{testpool.KindSignal, []string{"curl", "https://example.invalid"}},
		{testpool.KindSignal, []string{"python3", "-c", "print(1)"}},
		{testpool.KindSignal, []string{".test"}},
		{testpool.KindSignal, []string{"go"}},
		{testpool.KindSignal, []string{"go", "build", "./..."}},
		{testpool.KindSignal, []string{"go", "install", "./..."}},
		{testpool.KindSignal, []string{"go", "generate", "./..."}},
		{testpool.KindSignal, []string{"go", "mod", "tidy"}},
		{"unknown", []string{"go", "test", "./..."}},
	}
	for _, tc := range bad {
		if err := testpool.ValidateCommand(tc.kind, tc.cmd); !errors.Is(err, testpool.ErrDisallowedCommand) {
			t.Errorf("ValidateCommand(%s, %v) = %v, want ErrDisallowedCommand", tc.kind, tc.cmd, err)
		}
	}
}

func TestValidateScratchDir(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	co := filepath.Join(base, "repo")
	okDir := filepath.Join(base, "scratch")
	_ = os.MkdirAll(co, 0o755)
	_ = os.MkdirAll(okDir, 0o755)

	phys, err := testpool.ValidateScratchDir(okDir, []string{co})
	if err != nil || phys == "" {
		t.Fatalf("valid scratch dir rejected: phys=%q err=%v", phys, err)
	}
	if _, err := testpool.ValidateScratchDir("relative/path", []string{co}); !errors.Is(err, testpool.ErrBadScratchDir) {
		t.Fatalf("relative path not rejected: %v", err)
	}
	if _, err := testpool.ValidateScratchDir("/", []string{co}); !errors.Is(err, testpool.ErrBadScratchDir) {
		t.Fatalf("/ not rejected: %v", err)
	}
	if _, err := testpool.ValidateScratchDir(co, []string{co}); !errors.Is(err, testpool.ErrBadScratchDir) {
		t.Fatalf("checkout overlap not rejected: %v", err)
	}
	if _, err := testpool.ValidateScratchDir(filepath.Dir(co), []string{co}); !errors.Is(err, testpool.ErrBadScratchDir) {
		t.Fatalf("ancestor of checkout not rejected: %v", err)
	}
	link := filepath.Join(base, "link")
	_ = os.Symlink(okDir, link)
	if _, err := testpool.ValidateScratchDir(link, []string{co}); !errors.Is(err, testpool.ErrBadScratchDir) {
		t.Fatalf("symlink scratch not rejected: %v", err)
	}
	badTmp := filepath.Join(base, "badtmp")
	_ = os.MkdirAll(badTmp, 0o755)
	_ = os.WriteFile(filepath.Join(badTmp, "tmp"), []byte("x"), 0o600)
	if _, err := testpool.ValidateScratchDir(badTmp, []string{co}); !errors.Is(err, testpool.ErrBadScratchDir) {
		t.Fatalf("non-dir tmp child not rejected: %v", err)
	}
}

func TestSanitizeSpecEnvAndToolPin(t *testing.T) {
	t.Parallel()
	p1 := testpool.ComputeToolPin("spec", "b1", "lune 0.10.5", "rokit1", "/tmp/a")
	p2 := testpool.ComputeToolPin("spec", "b1", "lune 0.10.6", "rokit1", "/tmp/a")
	if p1 == "" || p1 == p2 {
		t.Fatalf("ComputeToolPin did not vary with toolVersion: %q vs %q", p1, p2)
	}

	caller := []string{
		"PATH=/foo/z-nile/bin:/usr/bin:/bin",
		"PICKMAN_WORKER_LANES=/private/tmp/lanes",
		"ZN_LIVE_DIR=/real/live",
		"ZN_LIVE_BIN=/real/znlive",
		"ZN_DISPATCH=1",
		"CLAUDE_CODE_SESSION_ID=sess1",
		"GH_TOKEN=secret",
		"HTTP_PROXY=http://127.0.0.1:8080",
		"GIT_DIR=/elsewhere/.git",
		"GIT_CONFIG_KEY_9=foo",
		"ZN_SCRATCH_DIR=/tmp/x",
		"PICKMAN_REAP_CACHE=/bad",
		"PICKMAN_SWEEP_ONLY=/bad",
		"CUSTOM_KEEP=yes",
	}
	env := testpool.SanitizeSpecEnv(caller, testpool.SpecEnvOpts{
		Here:        "/repo/pickman",
		Ceilings:    []string{"/repo", "/repo/pickman"},
		RealGitDirs: []string{"/repo/.git"},
		WorkerID:    "w-1",
		ReqDir:      "/scratch/w-1/pickman-run.r1",
	})
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	for _, stripped := range []string{
		"ZN_LIVE_DIR", "ZN_LIVE_BIN", "ZN_DISPATCH", "CLAUDE_CODE_SESSION_ID",
		"GH_TOKEN", "HTTP_PROXY", "GIT_DIR", "GIT_CONFIG_KEY_9", "ZN_SCRATCH_DIR",
		"PICKMAN_REAP_CACHE", "PICKMAN_SWEEP_ONLY",
	} {
		if _, ok := m[stripped]; ok {
			t.Errorf("SanitizeSpecEnv leaked %s=%q", stripped, m[stripped])
		}
	}
	if m["PICKMAN_WORKER_LANES"] != "/private/tmp/lanes" || m["CUSTOM_KEEP"] != "yes" {
		t.Errorf("SanitizeSpecEnv dropped kept vars: %v", m)
	}
	if strings.Contains(m["PATH"], "/z-nile/bin") || !strings.HasPrefix(m["PATH"], "/scratch/w-1/pickman-run.r1/guard:/scratch/w-1/pickman-run.r1/bin:") {
		t.Errorf("SanitizeSpecEnv bad PATH: %q", m["PATH"])
	}
	if m["PICKMAN_TEST_JAIL"] != "sandbox-exec" || m["ZN_LIVE"] != "off" || m["ZN_TEST_POOL"] != "off" || m["GIT_CONFIG_COUNT"] != "5" {
		t.Errorf("SanitizeSpecEnv missing required fence vars: %v", m)
	}
	if _, ok := m["PICKMAN_TEST_SCRATCH_BASE"]; ok {
		t.Errorf("SanitizeSpecEnv emitted PICKMAN_TEST_SCRATCH_BASE when ScratchBase is empty: %q", m["PICKMAN_TEST_SCRATCH_BASE"])
	}

	spoofed := append(append([]string{}, caller...), "PICKMAN_TEST_SCRATCH_BASE=/spoofed/tmp")
	envSpoofed := testpool.SanitizeSpecEnv(spoofed, testpool.SpecEnvOpts{
		Here:     "/repo/pickman",
		WorkerID: "w-1",
		ReqDir:   "/scratch/w-1/pickman-run.r1",
	})
	for _, kv := range envSpoofed {
		if strings.HasPrefix(kv, "PICKMAN_TEST_SCRATCH_BASE=") {
			t.Errorf("SanitizeSpecEnv leaked caller-supplied %s", kv)
		}
	}

	envExt := testpool.SanitizeSpecEnv(spoofed, testpool.SpecEnvOpts{
		Here:        "/repo/pickman",
		WorkerID:    "w-1",
		ReqDir:      "/Volumes/ext/tmp/zp-0123456789ab/w-1/pickman-run.r1",
		ScratchBase: "/Volumes/ext/tmp",
	})
	gotScratch := ""
	scratchCount := 0
	for _, kv := range envExt {
		if v, ok := strings.CutPrefix(kv, "PICKMAN_TEST_SCRATCH_BASE="); ok {
			scratchCount++
			gotScratch = v
		}
	}
	if scratchCount != 1 || gotScratch != "/Volumes/ext/tmp" {
		t.Errorf("SanitizeSpecEnv PICKMAN_TEST_SCRATCH_BASE count=%d got=%q want 1, /Volumes/ext/tmp", scratchCount, gotScratch)
	}
}

func TestProfileAndGuardLog(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	cache := filepath.Join(base, ".cache")
	ws := filepath.Join(base, "w-1")
	sock := filepath.Join(base, "zl.sock")
	_ = os.MkdirAll(cache, 0o755)
	_ = os.MkdirAll(ws, 0o700)

	prof, err := testpool.BuildSpecProfile(cache, ws, sock)
	if err != nil {
		t.Fatalf("BuildSpecProfile: %v", err)
	}
	for _, want := range []string{
		"(deny network-outbound (remote ip))",
		`(deny network-outbound (literal "` + sock + `"))`,
		"(vnode-type SYMLINK)",
		"(deny signal (with no-log))",
		"(allow signal (target same-sandbox))",
	} {
		if !strings.Contains(prof, want) {
			t.Errorf("BuildSpecProfile missing %q", want)
		}
	}
	if _, err := testpool.BuildSpecProfile(cache+"\"bad", ws, sock); err == nil {
		t.Errorf("BuildSpecProfile accepted quote in path")
	}

	reqDir := filepath.Join(base, "req")
	_ = os.MkdirAll(filepath.Join(reqDir, "guard"), 0o755)
	if v, _, err := testpool.ReadGuardLog(reqDir); v || err != nil {
		t.Fatalf("clean guard dir reported violated=%v err=%v", v, err)
	}
	_ = os.WriteFile(filepath.Join(reqDir, "guard", "opened.log"), []byte("open https://example.invalid\n"), 0o600)
	if v, log, _ := testpool.ReadGuardLog(reqDir); !v || !strings.Contains(log, "open https://example.invalid") {
		t.Fatalf("regular opened.log not flagged: v=%v log=%q", v, log)
	}
	_ = os.Remove(filepath.Join(reqDir, "guard", "opened.log"))
	secret := filepath.Join(base, "secret")
	_ = os.WriteFile(secret, []byte("SECRET_DATA"), 0o600)
	_ = os.Symlink(secret, filepath.Join(reqDir, "guard", "opened.log"))
	if v, log, _ := testpool.ReadGuardLog(reqDir); !v || strings.Contains(log, "SECRET_DATA") {
		t.Fatalf("symlink opened.log mishandled: v=%v log=%q", v, log)
	}
}

func TestSweepAndAutostartPredicate(t *testing.T) {
	t.Parallel()
	if testpool.CanAutostartDefault(func() bool { return true }, func() bool { t.Fatal("must short-circuit"); return true }) {
		t.Fatal("CanAutostartDefault returned true while outer confined")
	}
	if testpool.CanAutostartDefault(func() bool { return false }, func() bool { return false }) {
		t.Fatal("CanAutostartDefault returned true when probe failed")
	}
	if !testpool.CanAutostartDefault(func() bool { return false }, func() bool { return true }) {
		t.Fatal("CanAutostartDefault returned false when unjailed and probe passed")
	}

	var sent []int
	unconfined := func(target int, sig syscall.Signal) error {
		if sig != 0 {
			sent = append(sent, target)
		}
		return nil
	}
	if _, err := testpool.SweepSandbox(100, 200, func() ([]int, error) { return []int{100, 200, 300}, nil }, unconfined); err == nil {
		t.Fatal("SweepSandbox did not refuse non-EPERM anchor")
	}
	if len(sent) != 0 {
		t.Fatalf("SweepSandbox sent signals despite failed interlock: %v", sent)
	}

	dead := map[int]bool{}
	var killed []int
	jailed := func(target int, sig syscall.Signal) error {
		if target == 100 || target == 900 {
			return syscall.EPERM
		}
		if dead[target] {
			return syscall.ESRCH
		}
		if sig == syscall.SIGKILL {
			dead[target] = true
			killed = append(killed, target)
		}
		return nil
	}
	n, err := testpool.SweepSandbox(100, 200, func() ([]int, error) { return []int{100, 200, 300, 900}, nil }, jailed)
	if err != nil || n != 1 || len(killed) != 1 || killed[0] != 300 {
		t.Fatalf("SweepSandbox jailed failed: n=%d killed=%v err=%v", n, killed, err)
	}

	anc, need, err := testpool.SelectEPERMAnchor(100, 200, func() ([]int, error) { return []int{200, 300, 900}, nil }, func(target int, _ syscall.Signal) error {
		if target == 100 {
			return syscall.ESRCH
		}
		if target == 900 {
			return syscall.EPERM
		}
		return nil
	})
	if err != nil || !need || anc != 900 {
		t.Fatalf("SelectEPERMAnchor failed: anc=%d need=%v err=%v", anc, need, err)
	}
	anc, need, err = testpool.SelectEPERMAnchor(100, 200, func() ([]int, error) { return []int{200}, nil }, func(int, syscall.Signal) error { return syscall.ESRCH })
	if err != nil || need || anc != 0 {
		t.Fatalf("SelectEPERMAnchor empty others failed: anc=%d need=%v err=%v", anc, need, err)
	}
}

func TestPoolReuseEvictAndBusyWait(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool test")
	}
	base := t.TempDir()
	co := filepath.Join(base, "repo")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	_ = os.MkdirAll(filepath.Join(co, "pickman", ".cache"), 0o755)
	co, _ = filepath.EvalSymlinks(co)

	tools := t.TempDir()
	lune := filepath.Join(tools, "lune")
	_ = os.WriteFile(lune, []byte("#!/bin/sh\necho OK\nexit 0\n"), 0o755)

	p, err := testpool.New(testpool.Config{
		GOOS:         "darwin",
		MainCheckout: co,
		StateDir:     filepath.Join(base, "state"),
		SockPath:     filepath.Join(base, "zl.sock"),
		ScratchRoot:  filepath.Join(base, "scratch"),
		MaxWorkers:   1,
		MaxPerKey:    1,
		IdleTimeout:  30 * time.Second,
		Spawner:      newHelperSpawner(nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	req := testpool.ExecRequest{
		CheckoutRoot: co,
		Home:         "pickman",
		Kind:         testpool.KindSpec,
		ToolPin:      "p1",
		Cwd:          filepath.Join(co, "pickman"),
		Command:      []string{lune, "run", "tests/run", "--", "a.spec.luau"},
		Env:          []string{"PATH=" + tools + ":/usr/bin:/bin"},
		Ceilings:     []string{co, filepath.Join(co, "pickman")},
	}
	var out bytes.Buffer
	r1, err := p.Exec(context.Background(), req, func(s string, b []byte) error {
		if s == "stdout" {
			out.Write(b)
		}
		return nil
	})
	if err != nil || r1.ExitCode != 0 || r1.SandboxReused || !r1.ScratchRemoved {
		t.Fatalf("r1 failed: %+v %v", r1, err)
	}
	r2, err := p.Exec(context.Background(), req, nil)
	if err != nil || !r2.SandboxReused || r2.WorkerID != r1.WorkerID {
		t.Fatalf("r2 did not reuse: %+v %v", r2, err)
	}
	if p.BusyCount() != 0 {
		t.Fatalf("BusyCount=%d, want 0", p.BusyCount())
	}
}

func TestDefaultAndResolveMaxWorkers(t *testing.T) {
	t.Parallel()
	gotDef := testpool.DefaultMaxWorkers()
	wantDef := runtime.NumCPU()
	if wantDef < 1 {
		wantDef = 1
	}
	if gotDef != wantDef {
		t.Fatalf("DefaultMaxWorkers() = %d, want %d", gotDef, wantDef)
	}
	cases := []struct {
		raw     string
		want    int
		wantErr bool
	}{
		{"", wantDef, false},
		{"   ", wantDef, false},
		{" 24 ", 24, false},
		{"200", 200, false},
		{"0", 0, true},
		{"-3", 0, true},
		{"abc", 0, true},
	}
	for _, tc := range cases {
		got, err := testpool.ResolveMaxWorkers(tc.raw)
		if tc.wantErr {
			if !errors.Is(err, testpool.ErrBadMaxWorkers) {
				t.Errorf("ResolveMaxWorkers(%q) err = %v, want ErrBadMaxWorkers", tc.raw, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("ResolveMaxWorkers(%q) = (%d, %v), want (%d, nil)", tc.raw, got, err, tc.want)
		}
	}
}

// serial: uses t.Setenv
func TestPoolNewMaxWorkersAndEnvPrecedence(t *testing.T) {
	base := t.TempDir()
	co := filepath.Join(base, "repo")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	co, _ = filepath.EvalSymlinks(co)

	newPool := func(maxW int) (*testpool.Pool, error) {
		return testpool.New(testpool.Config{
			GOOS:         "darwin",
			MainCheckout: co,
			StateDir:     filepath.Join(base, "state"),
			SockPath:     filepath.Join(base, "zl.sock"),
			ScratchRoot:  filepath.Join(base, "scratch"),
			MaxWorkers:   maxW,
			MaxPerKey:    1,
			IdleTimeout:  30 * time.Second,
			Spawner:      newHelperSpawner(nil),
		})
	}

	t.Setenv("ZN_POOL_MAX_WORKERS", "24")
	p, err := newPool(0)
	if err != nil {
		t.Fatalf("New with ZN_POOL_MAX_WORKERS=24: %v", err)
	}
	defer p.Close()
	if got := p.Status().MaxWorkers; got != 24 {
		t.Fatalf("Status().MaxWorkers = %d, want 24", got)
	}

	p2, err := newPool(32)
	if err != nil {
		t.Fatalf("New with explicit MaxWorkers=32: %v", err)
	}
	defer p2.Close()
	if got := p2.Status().MaxWorkers; got != 32 {
		t.Fatalf("Status().MaxWorkers = %d, want 32 (unclamped)", got)
	}

	t.Setenv("ZN_POOL_MAX_WORKERS", "bad")
	if _, err := newPool(0); !errors.Is(err, testpool.ErrBadMaxWorkers) {
		t.Fatalf("New with invalid ZN_POOL_MAX_WORKERS err = %v, want ErrBadMaxWorkers", err)
	}
}

func TestSanitizeSpecEnvStripsMaxWorkers(t *testing.T) {
	t.Parallel()
	env := testpool.SanitizeSpecEnv([]string{
		"PATH=/usr/bin:/bin",
		"ZN_POOL_MAX_WORKERS=24",
	}, testpool.SpecEnvOpts{
		Here:        "/repo/pickman",
		Ceilings:    []string{"/repo", "/repo/pickman"},
		RealGitDirs: []string{"/repo/.git"},
		WorkerID:    "w-1",
		ReqDir:      "/scratch/w-1/pickman-run.r1",
	})
	for _, kv := range env {
		if strings.HasPrefix(kv, "ZN_POOL_MAX_WORKERS=") {
			t.Fatalf("SanitizeSpecEnv leaked %s", kv)
		}
	}
}
