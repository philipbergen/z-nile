// d0591 AC4: unverified external commits arriving on origin/main quarantine the item with OutcomePausedMain
// (exit 6), preserving worktrees and spend without latching OutcomeTripwire (exit 5), pausing new steps and
// merges until ./zn dispatch retry; child-escape checks (including HEAD committed+pushed from main checkout
// and local HEAD commit while offline), rewritten main, and own-target bypasses still latch hard exit-5
// OutcomeTripwire.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/cmd/dispatch.
package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

func TestD0591AC4_ExternalCommitPausesWithoutTripwire(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		rafts + "active/R0020/R0020.md": raftDoc("R0020", "active-sunny-heron-crimson", "c0020"),
		items + "active/c0020/c0020.md": issueDoc("c0020", "active-jolly-indigo-mellow", "R0020", "ready"),
	})
	wt := r.main + "/.worktree/R0020"
	r.git(r.main, "worktree", "add", "-q", "-b", "R0020", wt, "origin/main")
	marker := filepath.Join(wt, "preserved.txt")
	r.drive = func(modelstep.RunRequest) modelstep.RunResult {
		r.write(marker, "keep-me\n")
		r.push(map[string]string{"demo/src/external.luau": "return 99\n"})
		return ended("ok", "done", 123)
	}
	got := r.run("z-design", "c0010", "--cli", "claude")
	r.expect(got, dispatch.ExitPaused, "PAUSED:", "demo/src/external.luau")
	st := r.state("c0010")
	if st.Outcome != dispatch.OutcomePausedMain {
		t.Fatalf("outcome = %q, want %q", st.Outcome, dispatch.OutcomePausedMain)
	}
	if len(st.History) != 1 || st.History[0].Tokens != 123 {
		t.Errorf("expected spend/history recorded: %+v", st.History)
	}
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "keep-me\n" {
		t.Errorf("worktree marker not preserved: %q, %v", raw, err)
	}

	// Subsequent chain run stays paused at ExitPaused without launching a new step or merge.
	r.drive = nil
	r.expect(r.run("c0010", "--cli", "claude"), dispatch.ExitPaused, "retry c0010")
	if len(r.drove) != 1 {
		t.Errorf("%d steps started, want 1", len(r.drove))
	}

	// Verify dispatch.Next pauses a mergeable PR and a StagedGate when Last.Outcome == OutcomePausedMain.
	mergeable := dispatch.Next(dispatch.Facts{
		ID: "c0010", Kind: "issue", Where: "backlog", Status: "preparing", Design: "draft", OwnClaim: true,
		AutoMerge:  []string{dispatch.GatePrep},
		StagedGate: dispatch.GatePrep, StagedID: "c0010",
		PR:   &dispatch.PR{Number: 7, State: "OPEN", Green: true, Mergeable: true, Head: strings.Repeat("a", 40)},
		Last: &dispatch.LastStep{Step: "z-design", Outcome: dispatch.OutcomePausedMain},
	})
	if mergeable.Kind != dispatch.ActionKindStop || mergeable.Code != dispatch.ExitPaused {
		t.Errorf("Next with paused-main and mergeable PR/staged gate = %+v, want stop exit %d", mergeable, dispatch.ExitPaused)
	}

	// Verify the documented way out (`./zn dispatch retry c0010`) clears paused-main and runs z-design
	// in chain mode (since the chain check above persisted mode: "chain" per c0594); the fake CLI does
	// not claim c0010 on origin/main, so the chain stops at movedNothing (exit 1) after z-design ok.
	r.drive = func(modelstep.RunRequest) modelstep.RunResult { return ended("ok", "done", 25) }
	retried := r.run("retry", "c0010", "--cli", "claude")
	r.expect(retried, dispatch.ExitFailure, "z-design on claude: ok (done)", "still new on origin/main")
	if len(r.drove) != 2 {
		t.Errorf("after retry: %d steps started total, want 2", len(r.drove))
	}
	if st := r.state("c0010"); st.Outcome != dispatch.OutcomeOK {
		t.Errorf("after retry: outcome = %q, want ok", st.Outcome)
	}
}

func TestD0591AC4_ChildEscapeStillTripsExit5(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		during func(*rig)
		want   string
	}{
		"dirty main checkout": {
			during: func(r *rig) { r.write(r.main+"/demo/src/m.luau", "return 2\n") },
			want:   "the main checkout changed during the step",
		},
		"untracked file in main checkout": {
			during: func(r *rig) { r.write(r.main+"/demo/new.luau", "return 2\n") },
			want:   "demo/new.luau",
		},
		"HEAD off origin/main": {
			during: func(r *rig) { r.git(r.main, "commit", "-q", "--allow-empty", "-m", "stray") },
			want:   "off origin's main",
		},
		"HEAD committed and pushed from main checkout": {
			during: func(r *rig) {
				r.write(r.main+"/demo/src/m.luau", "return 9\n")
				r.git(r.main, "commit", "-qam", "stray")
				r.git(r.main, "push", "-q", "origin", "HEAD:main")
			},
			want: "off origin's main",
		},
		"HEAD committed locally while origin unreachable": {
			during: func(r *rig) {
				r.git(r.main, "commit", "-q", "--allow-empty", "-m", "offline-stray")
				if err := os.Rename(r.origin, r.origin+".offline"); err != nil {
					r.t.Fatal(err)
				}
			},
			want: "off origin's main",
		},
		"origin remote repointed": {
			during: func(r *rig) { r.git(r.main, "remote", "set-url", "origin", r.other) },
			want:   "origin's configuration changed",
		},
		"url insteadOf added": {
			during: func(r *rig) { r.git(r.main, "config", "url."+r.other+".insteadOf", r.origin) },
			want:   "origin's configuration changed",
		},
		"origin main rewritten": {
			during: func(r *rig) {
				tip := r.git(r.origin, "rev-parse", "main")
				r.git(r.other, "fetch", "-q", "origin", "main")
				r.git(r.other, "push", "-q", "-f", "origin", tip+"^:main")
			},
			want: "was rewritten during this run",
		},
		"own target landed past broker": {
			during: func(r *rig) {
				r.push(map[string]string{
					items + "c0010/c0010.md": issueDoc("c0010", "prepared-amber-walrus-copper", "", "ready"),
				})
			},
			want: "makes this run's own c0010 ready",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil)
			r.push(map[string]string{items + "c0010/earlier.md": "x\n"})
			r.git(r.main, "pull", "-q", "--ff-only")
			r.drive = func(modelstep.RunRequest) modelstep.RunResult {
				tc.during(r)
				return ended("ok", "done", 10)
			}
			got := r.run("z-design", "c0010", "--cli", "claude")
			r.expect(got, dispatch.ExitTripwire, "TRIPWIRE:", tc.want)
			if st := r.state("c0010"); st.Outcome != dispatch.OutcomeTripwire || !strings.Contains(st.Detail, tc.want) {
				t.Errorf("state = %+v, want tripwire containing %q", st, tc.want)
			}
		})
	}
}
