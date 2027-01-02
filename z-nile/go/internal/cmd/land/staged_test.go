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
			// Must always announce merged sha and kick watch-net.
			wantLine := "merged " + newHead + " on main: c0001's prep, from its stage (no pull request)\n"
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

func TestStagedLandRaceAndNoAnswer(t *testing.T) {
	t.Parallel()

	t.Run("broker_no_answer_stops_immediately", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		ctx := context.Background()
		_, stageDir, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindCapture, "c0001")
		if err != nil {
			t.Fatalf("OpenStage: %v", err)
		}
		s.write(stageDir+"/"+root+"/issues/c0001/c0001.md", doc("title: old", "title: staged\nslug: one"))
		tries := 0
		var out bytes.Buffer
		code := RunWithOptions(ctx, guardutil.Env{
			RepoRoot: s.main,
			Environ:  s.env,
			Stdout:   &out,
			Stderr:   &out,
		}, []string{"--capture", "c0001"}, Options{
			Spend: noopSpend{},
			BrokerPush: func(context.Context, string, string, string) (bool, string) {
				tries++
				s.mainMoves()
				return false, "no answer from the dispatcher's publish broker in 10m0s"
			},
			WatchKick: func(context.Context, guardutil.Env) error { return nil },
		})
		if code != 1 || !strings.Contains(out.String(), "no answer from the dispatcher's publish broker") {
			t.Fatalf("staged broker no-answer: code=%d out=%q", code, out.String())
		}
		if tries != 1 {
			t.Fatalf("staged broker no-answer tried %d times, want 1", tries)
		}
	})

	t.Run("code_move_regates_staged_capture", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		ctx := context.Background()
		_, stageDir, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindCapture, "c0001")
		if err != nil {
			t.Fatalf("OpenStage: %v", err)
		}
		s.write(stageDir+"/"+root+"/issues/c0001/c0001.md", doc("title: old", "title: staged-regate\nslug: one"))
		gates := 0
		tries := 0
		var out bytes.Buffer
		code := RunWithOptions(ctx, guardutil.Env{
			RepoRoot: s.main,
			Environ:  s.env,
			Stdout:   &out,
			Stderr:   &out,
		}, []string{"--capture", "c0001"}, Options{
			Spend: noopSpend{},
			GateRunner: func(context.Context, guardutil.Env, string) (bool, int) {
				gates++
				return true, 0
			},
			BrokerPush: func(_ context.Context, _, _, sha string) (bool, string) {
				tries++
				if tries == 1 {
					s.write(s.race+"/non-tracker.txt", "code\n")
					s.git(s.race, "add", "-A")
					s.git(s.race, "commit", "-qm", "code move")
					s.git(s.race, "push", "-q", "origin", "main")
					return false, "rejected"
				}
				s.git(s.main, "push", "-q", "origin", sha+":refs/heads/main")
				return true, ""
			},
			WatchKick: func(context.Context, guardutil.Env) error { return nil },
		})
		if code != 0 || !strings.Contains(out.String(), "main moved by more than tracker state:") || !strings.Contains(out.String(), "running the gate again") {
			t.Fatalf("staged code race: code=%d out=%q", code, out.String())
		}
		if gates != 2 || tries != 2 {
			t.Fatalf("staged code race: gates=%d tries=%d, want 2, 2", gates, tries)
		}
	})

	t.Run("already_landed_on_rerun_and_empty_stage_still_refused", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		ctx := context.Background()

		// 1. Unedited empty stage still fails with nothing to publish.
		_, _, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindCapture, "c0001")
		if err != nil {
			t.Fatalf("OpenStage empty: %v", err)
		}
		var emptyOut bytes.Buffer
		emptyCode := RunWithOptions(ctx, guardutil.Env{
			RepoRoot: s.main,
			Environ:  s.env,
			Stdout:   &emptyOut,
			Stderr:   &emptyOut,
		}, []string{"--capture", "c0001"}, Options{
			Spend:      noopSpend{},
			GateRunner: func(context.Context, guardutil.Env, string) (bool, int) { return true, 0 },
			WatchKick:  func(context.Context, guardutil.Env) error { return nil },
		})
		if emptyCode != 1 || !strings.Contains(emptyOut.String(), "nothing to publish") {
			t.Fatalf("empty stage: code=%d out=%q", emptyCode, emptyOut.String())
		}
		if err := plumbing.DropStage(ctx, s.main, s.env, "c0001"); err != nil {
			t.Fatalf("DropStage empty: %v", err)
		}

		// 2. Edited stage whose identical change landed on origin/main exits 0, runs 0 gates, and drops the stage.
		_, stageDir, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindCapture, "c0001")
		if err != nil {
			t.Fatalf("OpenStage edited: %v", err)
		}
		edited := doc("title: old", "title: already-landed\nslug: one")
		s.write(stageDir+"/"+root+"/issues/c0001/c0001.md", edited)
		s.write(s.doc(s.race), edited)
		s.git(s.race, "commit", "-qam", "already landed")
		s.git(s.race, "push", "-q", "origin", "main")
		gates := 0
		var out bytes.Buffer
		code := RunWithOptions(ctx, guardutil.Env{
			RepoRoot: s.main,
			Environ:  s.env,
			Stdout:   &out,
			Stderr:   &out,
		}, []string{"--capture", "c0001"}, Options{
			Spend: noopSpend{},
			GateRunner: func(context.Context, guardutil.Env, string) (bool, int) {
				gates++
				return true, 0
			},
			WatchKick: func(context.Context, guardutil.Env) error { return nil },
		})
		if code != 0 || !strings.Contains(out.String(), "already landed on main:") {
			t.Fatalf("already landed stage: code=%d out=%q", code, out.String())
		}
		if gates != 0 {
			t.Fatalf("already landed stage ran %d gates, want 0", gates)
		}
		if _, err := os.Stat(stageDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected stage dir %s to be removed, stat err = %v", stageDir, err)
		}
	})

	t.Run("silent_push_preserves_spend_buffer", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		ctx := context.Background()
		_, stageDir, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindCapture, "c0001")
		if err != nil {
			t.Fatalf("OpenStage: %v", err)
		}
		s.write(stageDir+"/"+root+"/issues/c0001/c0001.md", doc("title: old", "title: silent-push\nslug: one"))
		wroteBuf := 0
		restored := 0
		spend := recordingSpend{
			onWrite:   func() { wroteBuf++ },
			onRestore: func() { restored++ },
		}
		var out bytes.Buffer
		code := RunWithOptions(ctx, guardutil.Env{
			RepoRoot: s.main,
			Environ:  s.env,
			Stdout:   &out,
			Stderr:   &out,
		}, []string{"--capture", "c0001"}, Options{
			Spend:      spend,
			GateRunner: func(context.Context, guardutil.Env, string) (bool, int) { return true, 0 },
			BrokerPush: func(_ context.Context, _, _, sha string) (bool, string) {
				s.git(s.main, "push", "-q", "origin", sha+":refs/heads/main")
				return false, "connection reset after push"
			},
			WatchKick: func(context.Context, guardutil.Env) error { return nil },
		})
		if code != 0 || !strings.Contains(out.String(), "merged ") {
			t.Fatalf("silent push staged: code=%d out=%q", code, out.String())
		}
		if wroteBuf != 1 || restored != 0 {
			t.Fatalf("silent push spend: wroteBuf=%d restored=%d, want 1, 0", wroteBuf, restored)
		}
	})

	t.Run("ten_tracker_only_races_give_up_with_last_push", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		ctx := context.Background()
		_, stageDir, err := plumbing.OpenStage(ctx, s.main, s.env, plumbing.KindCapture, "c0001")
		if err != nil {
			t.Fatalf("OpenStage: %v", err)
		}
		s.write(stageDir+"/"+root+"/issues/c0001/c0001.md", doc("title: old", "title: ten-races\nslug: one"))
		gates := 0
		tries := 0
		var out bytes.Buffer
		code := RunWithOptions(ctx, guardutil.Env{
			RepoRoot: s.main,
			Environ:  s.env,
			Stdout:   &out,
			Stderr:   &out,
		}, []string{"--capture", "c0001"}, Options{
			Spend: noopSpend{},
			GateRunner: func(context.Context, guardutil.Env, string) (bool, int) {
				gates++
				return true, 0
			},
			BrokerPush: func(context.Context, string, string, string) (bool, string) {
				tries++
				s.mainMoves()
				return false, "late"
			},
			WatchKick: func(context.Context, guardutil.Env) error { return nil },
		})
		if code != 1 || !strings.Contains(out.String(), "lost the race to main 10 times: run publish again (last push: late)") {
			t.Fatalf("ten races staged: code=%d out=%q", code, out.String())
		}
		if gates != 1 || tries != 10 {
			t.Fatalf("ten races staged: gates=%d tries=%d, want 1, 10", gates, tries)
		}
	})
}

type recordingSpend struct {
	onWrite   func()
	onRestore func()
}

func (r recordingSpend) PrepareCapture(context.Context, guardutil.Env, string, map[string]string, []string) (*PlannedSpend, error) {
	return &PlannedSpend{
		WriteBuffer: func() error {
			if r.onWrite != nil {
				r.onWrite()
			}
			return nil
		},
		Restore: func() error {
			if r.onRestore != nil {
				r.onRestore()
			}
			return nil
		},
	}, nil
}

func (recordingSpend) MarkCapture(context.Context, guardutil.Env, []string) {}
