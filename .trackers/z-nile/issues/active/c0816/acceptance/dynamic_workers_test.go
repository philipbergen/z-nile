package c0816accept

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func requireGoDir(t *testing.T) string {
	t.Helper()
	goDir := os.Getenv("C0816_GO_DIR")
	if goDir == "" {
		t.Fatal("C0816_GO_DIR is not set")
	}
	return goDir
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if d.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copy %s -> %s: %v", src, dst, err)
	}
}

func baseGoEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	tmp := t.TempDir()
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + tmp,
		"GOTMPDIR=" + tmp,
		"GOTOOLCHAIN=local",
		"GOTELEMETRY=off",
		"GIT_OPTIONAL_LOCKS=0",
	}
	if gc := os.Getenv("GOCACHE"); gc != "" {
		env = append(env, "GOCACHE="+gc)
	}
	if gp := os.Getenv("GOPATH"); gp != "" {
		env = append(env, "GOPATH="+gp)
	}
	return append(env, extra...)
}

func runProbe(t *testing.T, goDir, pkg, testName, code string) {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "go")
	copyDir(t, goDir, dst)
	probeFile := filepath.Join(dst, filepath.FromSlash(strings.TrimPrefix(pkg, "./")), "c0816_probe_test.go")
	if err := os.WriteFile(probeFile, []byte(code), 0o600); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-run", "^"+testName+"$", pkg)
	cmd.Dir = dst
	cmd.Env = baseGoEnv(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("probe %s failed: %v\n%s", testName, err, string(out))
	}
	if !strings.Contains(string(out), "--- PASS: "+testName) {
		t.Fatalf("probe %s did not report PASS:\n%s", testName, string(out))
	}
}

func TestAC1_TestpoolDynamicDefaultAndOverride(t *testing.T) {
	goDir := requireGoDir(t)
	probe := `package testpool_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/testpool"
)

func TestC0816AC1Probe(t *testing.T) {
	wantDefault := runtime.NumCPU()
	if wantDefault < 1 {
		wantDefault = 1
	}

	// Default uses runtime.NumCPU() with no hardcoded 8 or 16 cap.
	t.Setenv("ZN_POOL_MAX_WORKERS", "")
	p, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(t.TempDir(), "s1")})
	if err != nil {
		t.Fatalf("default New: %v", err)
	}
	defer p.Close()
	if got := p.Status().MaxWorkers; got != wantDefault {
		t.Fatalf("default MaxWorkers = %d, want runtime.NumCPU() (%d)", got, wantDefault)
	}

	// Explicit Config.MaxWorkers > 16 is not clamped.
	p2, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(t.TempDir(), "s2"), MaxWorkers: 32})
	if err != nil {
		t.Fatalf("MaxWorkers=32 New: %v", err)
	}
	defer p2.Close()
	if got := p2.Status().MaxWorkers; got != 32 {
		t.Fatalf("explicit MaxWorkers=32 got %d (clamped?)", got)
	}

	// ZN_POOL_MAX_WORKERS overrides default when Config.MaxWorkers <= 0, including values > 16.
	t.Setenv("ZN_POOL_MAX_WORKERS", "24")
	p3, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(t.TempDir(), "s3")})
	if err != nil {
		t.Fatalf("env=24 New: %v", err)
	}
	defer p3.Close()
	if got := p3.Status().MaxWorkers; got != 24 {
		t.Fatalf("env ZN_POOL_MAX_WORKERS=24 got %d, want 24", got)
	}

	// Explicit Config.MaxWorkers > 0 wins over ZN_POOL_MAX_WORKERS.
	p4, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(t.TempDir(), "s4"), MaxWorkers: 5})
	if err != nil {
		t.Fatalf("explicit=5 env=24 New: %v", err)
	}
	defer p4.Close()
	if got := p4.Status().MaxWorkers; got != 5 {
		t.Fatalf("explicit Config.MaxWorkers=5 with env=24 got %d, want 5", got)
	}

	// Invalid ZN_POOL_MAX_WORKERS values fail loudly naming the variable.
	for _, bad := range []string{"0", "-3", "abc"} {
		t.Setenv("ZN_POOL_MAX_WORKERS", bad)
		pBad, err := testpool.New(testpool.Config{GOOS: "darwin", StateDir: filepath.Join(t.TempDir(), "bad")})
		if pBad != nil {
			_ = pBad.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "ZN_POOL_MAX_WORKERS") {
			t.Fatalf("ZN_POOL_MAX_WORKERS=%q: got err=%v, want error naming ZN_POOL_MAX_WORKERS", bad, err)
		}
	}
}
`
	runProbe(t, goDir, "./internal/testpool", "TestC0816AC1Probe", probe)
}

func startServeAndQueryMaxWorkers(t *testing.T, bin string, extraEnv []string, extraArgs ...string) int {
	t.Helper()
	shortDir, err := os.MkdirTemp("", "c816")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortDir) })
	stateDir := filepath.Join(shortDir, "st")
	env := append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + shortDir,
		"TMPDIR=" + shortDir,
	}, extraEnv...)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := append([]string{"serve", "--dir", stateDir, "--sock-dir", shortDir, "--idle-exit", "20s"}, extraArgs...)
	srv := exec.CommandContext(ctx, bin, args...)
	srv.Env = env
	var srvErr bytes.Buffer
	srv.Stderr = &srvErr
	if err := srv.Start(); err != nil {
		t.Fatalf("start znlive serve %v: %v", args, err)
	}
	defer func() {
		sh := exec.Command(bin, "shutdown", "--dir", stateDir)
		sh.Env = env
		_ = sh.Run()
		cancel()
		_ = srv.Wait()
	}()

	for i := 0; i < 200; i++ {
		c := exec.Command(bin, "pool-status", "--dir", stateDir)
		c.Env = env
		out, err := c.Output()
		if err == nil {
			var rep map[string]any
			if json.Unmarshal(out, &rep) == nil && rep["ok"] == true {
				v, ok := rep["max_workers"].(float64)
				if !ok {
					t.Fatalf("pool-status missing numeric max_workers: %s", string(out))
				}
				return int(v)
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("znlive serve %v did not answer pool-status; stderr:\n%s", args, srvErr.String())
	return 0
}

func runServeExpectUsageError(t *testing.T, bin string, extraEnv []string, args ...string) string {
	t.Helper()
	shortDir, err := os.MkdirTemp("", "c816e")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortDir) })
	env := append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + shortDir,
		"TMPDIR=" + shortDir,
	}, extraEnv...)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("znlive %v unexpectedly succeeded: %s", args, string(out))
	}
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 2 {
		t.Fatalf("znlive %v: got err=%v, want exit 2; output:\n%s", args, err, string(out))
	}
	return string(out)
}

func TestAC2_ZnliveServeMaxWorkersAndEnv(t *testing.T) {
	goDir := requireGoDir(t)
	buildDir := filepath.Join(t.TempDir(), "go")
	copyDir(t, goDir, buildDir)
	bin := filepath.Join(t.TempDir(), "znlive")
	buildCtx, buildCancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer buildCancel()
	buildCmd := exec.CommandContext(buildCtx, "go", "build", "-o", bin, "./cmd/znlive")
	buildCmd.Dir = buildDir
	buildCmd.Env = baseGoEnv(t)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build znlive failed: %v\n%s", err, string(out))
	}

	wantDefault := runtime.NumCPU()
	if wantDefault < 1 {
		wantDefault = 1
	}

	if got := startServeAndQueryMaxWorkers(t, bin, []string{"ZN_POOL_MAX_WORKERS="}); got != wantDefault {
		t.Fatalf("default serve max_workers = %d, want runtime.NumCPU() (%d)", got, wantDefault)
	}
	if got := startServeAndQueryMaxWorkers(t, bin, []string{"ZN_POOL_MAX_WORKERS=24"}); got != 24 {
		t.Fatalf("serve with ZN_POOL_MAX_WORKERS=24 got max_workers = %d, want 24", got)
	}
	if got := startServeAndQueryMaxWorkers(t, bin, []string{"ZN_POOL_MAX_WORKERS="}, "--max-workers", "30"); got != 30 {
		t.Fatalf("serve --max-workers 30 got max_workers = %d, want 30", got)
	}
	if got := startServeAndQueryMaxWorkers(t, bin, []string{"ZN_POOL_MAX_WORKERS=24"}, "--max-workers", "12"); got != 12 {
		t.Fatalf("serve --max-workers 12 with env=24 got max_workers = %d, want 12", got)
	}
	if got := startServeAndQueryMaxWorkers(t, bin, []string{"ZN_POOL_MAX_WORKERS="}, "--pool-max", "4"); got != 4 {
		t.Fatalf("serve --pool-max 4 got max_workers = %d, want 4", got)
	}

	// Rejections must exit 2 (ExitUsage) without starting a daemon.
	dummyDir := filepath.Join(t.TempDir(), "d")
	runServeExpectUsageError(t, bin, nil, "serve", "--dir", dummyDir, "--max-workers", "0")
	runServeExpectUsageError(t, bin, nil, "serve", "--dir", dummyDir, "--max-workers", "-2")
	bothMsg := runServeExpectUsageError(t, bin, nil, "serve", "--dir", dummyDir, "--max-workers", "8", "--pool-max", "4")
	if !strings.Contains(bothMsg, "max-workers") || !strings.Contains(bothMsg, "pool-max") {
		t.Fatalf("conflict error should name both flags, got: %s", bothMsg)
	}
	for _, bad := range []string{"notanumber", "0"} {
		msg := runServeExpectUsageError(t, bin, []string{"ZN_POOL_MAX_WORKERS=" + bad}, "serve", "--dir", dummyDir)
		if !strings.Contains(msg, "ZN_POOL_MAX_WORKERS") {
			t.Fatalf("invalid ZN_POOL_MAX_WORKERS=%q error should name variable, got: %s", bad, msg)
		}
	}
	runServeExpectUsageError(t, bin, nil, "status", "--dir", dummyDir, "--max-workers", strconv.Itoa(4))
}

func TestAC3_DaemonEnvAndNoHardCap(t *testing.T) {
	goDir := requireGoDir(t)

	whereProbe := `package where_test

import (
	"slices"
	"testing"

	"znile/internal/where"
)

func TestC0816AC3WhereProbe(t *testing.T) {
	got := where.DaemonEnv([]string{"PATH=/usr/bin", "ZN_POOL_MAX_WORKERS=24", "ZN_DISPATCH=1"})
	if !slices.Contains(got, "ZN_POOL_MAX_WORKERS=24") {
		t.Fatalf("DaemonEnv dropped ZN_POOL_MAX_WORKERS=24: %v", got)
	}
	if slices.Contains(got, "ZN_DISPATCH=1") {
		t.Fatalf("DaemonEnv leaked ZN_DISPATCH=1: %v", got)
	}
}
`
	runProbe(t, goDir, "./internal/where", "TestC0816AC3WhereProbe", whereProbe)

	tpProbe := `package testpool_test

import (
	"strings"
	"testing"

	"znile/internal/testpool"
)

func TestC0816AC3SpecEnvProbe(t *testing.T) {
	env := testpool.SanitizeSpecEnv([]string{"PATH=/usr/bin", "ZN_POOL_MAX_WORKERS=24"}, testpool.SpecEnvOpts{
		Here:   "/tmp/h",
		ReqDir: "/tmp/r",
	})
	for _, kv := range env {
		if strings.HasPrefix(kv, "ZN_POOL_MAX_WORKERS=") {
			t.Fatalf("SanitizeSpecEnv leaked %s", kv)
		}
	}
}
`
	runProbe(t, goDir, "./internal/testpool", "TestC0816AC3SpecEnvProbe", tpProbe)

	for _, rel := range []string{"internal/testpool/types.go", "internal/testpool/pool.go"} {
		data, err := os.ReadFile(filepath.Join(goDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if idx := strings.Index(line, "//"); idx >= 0 {
				line = line[:idx]
			}
			if strings.Contains(line, "MaxWorkersLimit") {
				t.Fatalf("%s:%d still references MaxWorkersLimit: %s", rel, i+1, trimmed)
			}
		}
	}
}
