package livecmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/testpool"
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

func TestResolveServeMaxWorkers(t *testing.T) {
	t.Parallel()
	def := testpool.DefaultMaxWorkers()
	cases := []struct {
		name    string
		visited map[string]bool
		maxW    int
		poolMax int
		env     string
		want    int
		wantErr string
		errIs   error
	}{
		{
			name:    "conflict max-workers and pool-max",
			visited: map[string]bool{"max-workers": true, "pool-max": true},
			maxW:    10,
			poolMax: 4,
			wantErr: "cannot both be set",
		},
		{
			name:    "max-workers zero refused",
			visited: map[string]bool{"max-workers": true},
			maxW:    0,
			wantErr: "positive integer",
		},
		{
			name:    "max-workers negative refused",
			visited: map[string]bool{"max-workers": true},
			maxW:    -2,
			wantErr: "positive integer",
		},
		{
			name:    "max-workers wins over valid env",
			visited: map[string]bool{"max-workers": true},
			maxW:    24,
			env:     "8",
			want:    24,
		},
		{
			name:    "max-workers wins over invalid env",
			visited: map[string]bool{"max-workers": true},
			maxW:    24,
			env:     "bad",
			want:    24,
		},
		{
			name:    "pool-max positive wins over env",
			visited: map[string]bool{"pool-max": true},
			poolMax: 6,
			env:     "24",
			want:    6,
		},
		{
			name:    "pool-max non-positive falls back to env",
			visited: map[string]bool{"pool-max": true},
			poolMax: 0,
			env:     "12",
			want:    12,
		},
		{
			name:    "unset defaults to ResolveMaxWorkers",
			visited: map[string]bool{},
			env:     "",
			want:    def,
		},
		{
			name:    "unset invalid env returns ErrBadMaxWorkers",
			visited: map[string]bool{},
			env:     "nope",
			errIs:   testpool.ErrBadMaxWorkers,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := &optsState{
				visited:    tc.visited,
				maxWorkers: tc.maxW,
				poolMax:    tc.poolMax,
			}
			got, err := resolveServeMaxWorkers(o, tc.env)
			if tc.errIs != nil {
				if !errors.Is(err, tc.errIs) {
					t.Fatalf("got err=%v, want errors.Is(%v)", err, tc.errIs)
				}
				return
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got err=%v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got (%d, %v), want (%d, nil)", got, err, tc.want)
			}
		})
	}
}

func TestMaxWorkersFlagAcceptedOnServeAndRejectedElsewhere(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	code := RunLive([]string{"pool-status", "--max-workers", "4"}, Options{
		Stdout: &out,
		Stderr: &errb,
	})
	if code != ExitUsage {
		t.Fatalf("non-serve --max-workers got exit %d, want ExitUsage (2); stderr=%q", code, errb.String())
	}
	// Verify default-dir serve rejects --pool-max but does not reject --max-workers via named-dir guard.
	o := &optsState{visited: map[string]bool{"max-workers": true}, maxWorkers: 10}
	if got, err := resolveServeMaxWorkers(o, ""); err != nil || got != 10 {
		t.Fatalf("default-dir resolveServeMaxWorkers failed: got=(%d,%v)", got, err)
	}
}
