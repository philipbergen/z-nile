package land

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/plumbing"
)

type noopSpend struct{}

func (noopSpend) PrepareCapture(context.Context, guardutil.Env, string, map[string]string, []string) (*PlannedSpend, error) {
	return nil, nil
}

func (noopSpend) MarkCapture(context.Context, guardutil.Env, []string) {}

func TestUnderDispatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  []string
		want bool
	}{
		{name: "empty", env: []string{}, want: false},
		{name: "explicit empty values", env: []string{"ZN_DISPATCH=", "ZN_DISPATCH_DIR=", "ZN_PUBLISH_BROKER="}, want: false},
		{name: "ZN_DISPATCH=1", env: []string{"ZN_DISPATCH=1"}, want: true},
		{name: "ZN_DISPATCH=yes", env: []string{"ZN_DISPATCH=yes"}, want: true},
		{name: "ZN_DISPATCH_DIR set", env: []string{"ZN_DISPATCH_DIR=/tmp/dispatch"}, want: true},
		{name: "ZN_PUBLISH_BROKER set", env: []string{"ZN_PUBLISH_BROKER=/tmp/broker"}, want: true},
		{name: "unrelated vars only", env: []string{"HOME=/tmp", "PATH=/bin"}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := underDispatch(tc.env); got != tc.want {
				t.Fatalf("underDispatch(%v) = %v, want %v", tc.env, got, tc.want)
			}
		})
	}
}

func TestStagedDoneSkipsPullMainUnderDispatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		extraEnv []string
		wantPull bool
	}{
		{name: "ZN_DISPATCH=1", extraEnv: []string{"ZN_DISPATCH=1"}, wantPull: false},
		{name: "ZN_DISPATCH_DIR", extraEnv: []string{"ZN_DISPATCH_DIR=/tmp/dispatch"}, wantPull: false},
		{name: "ZN_PUBLISH_BROKER", extraEnv: []string{"ZN_PUBLISH_BROKER=/tmp/broker"}, wantPull: false},
		{name: "non-dispatched", extraEnv: nil, wantPull: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			ctx := context.Background()

			// Open a prep stage for c0001 in s.main.
			meta, stageDir, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindPrep, "c0001")
			if err != nil {
				t.Fatalf("OpenStage: %v", err)
			}
			beforeHead := s.git(s.main, "rev-parse", "HEAD")

			// Advance origin/main without moving s.main.
			s.write(s.doc(s.race), doc("title: old", "title: advanced\nslug: one"))
			s.git(s.race, "commit", "-qam", "advance origin main")
			s.git(s.race, "push", "-q", "origin", "main")
			newHead := s.git(s.race, "rev-parse", "HEAD")
			if newHead == beforeHead {
				t.Fatalf("expected origin/main to advance past %s", beforeHead)
			}

			// Build env: put tc.extraEnv first so cli.EnvLookup sees those values, then clear any remaining dispatch vars.
			runEnv := append([]string{}, tc.extraEnv...)
			runEnv = append(runEnv, "ZN_DISPATCH=", "ZN_DISPATCH_DIR=", "ZN_PUBLISH_BROKER=")
			runEnv = append(runEnv, s.env...)

			var stdout, stderr bytes.Buffer
			kicks := 0
			sl := &stagedLanding{
				lander: &lander{
					ctx:  ctx,
					root: s.main,
					env: guardutil.Env{
						RepoRoot: s.main,
						Environ:  runEnv,
						Stdout:   &stdout,
						Stderr:   &stderr,
					},
					opts: Options{
						Spend: noopSpend{},
						WatchKick: func(context.Context, guardutil.Env) error {
							kicks++
							return nil
						},
					},
				},
				kind: plumbing.KindPrep,
				id:   "c0001",
				st: stateutil.Staged{
					Main: s.main,
					Dir:  stageDir,
					Meta: meta,
				},
			}

			if err := sl.done(newHead); err != nil {
				t.Fatalf("sl.done: %v", err)
			}

			// Stage must always be dropped.
			if _, err := os.Stat(stageDir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("expected stage dir %s to be removed, stat err = %v", stageDir, err)
			}
			// Must always announce landed sha and kick watch-net.
			wantLine := "landed " + newHead + " on main: c0001's prep, from its stage (no pull request)\n"
			if !strings.Contains(stdout.String(), wantLine) {
				t.Errorf("stdout = %q, want substring %q", stdout.String(), wantLine)
			}
			if kicks != 1 {
				t.Errorf("WatchKick called %d times, want 1", kicks)
			}
			if strings.Contains(stderr.String(), "the main checkout was not brought up to") {
				t.Errorf("unexpected PullMain warning in stderr: %q", stderr.String())
			}

			afterHead := s.git(s.main, "rev-parse", "HEAD")
			if tc.wantPull {
				if afterHead != newHead {
					t.Errorf("non-dispatched HEAD = %s, want %s (fast-forwarded)", afterHead, newHead)
				}
			} else {
				if afterHead != beforeHead {
					t.Errorf("dispatched HEAD = %s, want %s (unchanged)", afterHead, beforeHead)
				}
			}
		})
	}
}
