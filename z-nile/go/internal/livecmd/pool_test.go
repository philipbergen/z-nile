package livecmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serial: changes the process's environment (t.Setenv)
func TestResolveDirForOpBoundedDeadline(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, ".git"), 0o755)
	realTmp, _ := filepath.EvalSymlinks(tmp)

	envBounded := []string{"ZN_BOUNDED_DEADLINE=9999999999", "ZN_LIVE_ROOT=" + realTmp}
	o := &optsState{}
	// Regular op must refuse default dir under ZN_BOUNDED_DEADLINE.
	if _, _, err := resolveDirFromForOp(o, realTmp, "status", envBounded); err == nil {
		t.Fatalf("status unexpectedly allowed default dir under ZN_BOUNDED_DEADLINE")
	}
	// Pool ops must allow default dir under ZN_BOUNDED_DEADLINE.
	for _, op := range []string{"pool-exec", "pool-status", "pool-drain"} {
		dir, named, err := resolveDirFromForOp(o, realTmp, op, envBounded)
		if err != nil || named || !strings.HasSuffix(dir, ".cache/live") {
			t.Fatalf("%s under ZN_BOUNDED_DEADLINE failed: dir=%q named=%v err=%v", op, dir, named, err)
		}
	}
	// Pool ops must STILL refuse default dir under PICKMAN_FENCE_SPECS or PICKMAN_TEST_FENCE.
	for _, marker := range []string{"PICKMAN_FENCE_SPECS=1", "PICKMAN_TEST_FENCE=" + realTmp} {
		envFenced := []string{marker, "ZN_LIVE_ROOT=" + realTmp}
		for _, op := range []string{"pool-exec", "pool-status", "pool-drain"} {
			if _, _, err := resolveDirFromForOp(o, realTmp, op, envFenced); err == nil {
				t.Fatalf("%s unexpectedly allowed default dir under %s", op, marker)
			}
		}
	}
}

// serial: changes the process's working folder
func TestPoolNamedDirFlagRefusal(t *testing.T) {
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, ".git"), 0o755)
	var out, errb bytes.Buffer
	code := RunLive([]string{"pool-status", "--pool-max", "2"}, Options{
		Stdout: &out,
		Stderr: &errb,
		Env:    []string{"PATH=/usr/bin:/bin", "HOME=" + tmp},
	})
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage (2), got %d stderr=%q", code, errb.String())
	}
}

// serial: changes the process's working folder
func TestPoolExecUsageRefusal(t *testing.T) {
	var out, errb bytes.Buffer
	code := RunLive([]string{"pool-exec", "--kind", "signal"}, Options{
		Stdout: &out,
		Stderr: &errb,
	})
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage (2) for missing command, got %d stderr=%q", code, errb.String())
	}
}
