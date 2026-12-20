// d0591 AC3: transient fetch failures (fresh == "" after retries in gitguard.go) return retryable OutcomeNetwork
// (exit 1) instead of latching hard exit-5 OutcomeTripwire; mid-step failures clear on the next plain chain run;
// and a transient fetch failure never overwrites an already latched OutcomeTripwire or OutcomePausedMain.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/cmd/dispatch.
package dispatch

import (
	"os"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

func TestD0591AC3_TransientFetchNotTripwire(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	offline := r.origin + ".offline"

	// 1. Pre-step fetch failure in begin(): exit 1, OutcomeNetwork, auto-clears when origin returns.
	if err := os.Rename(r.origin, offline); err != nil {
		t.Fatal(err)
	}
	got := r.run("z-design", "c0010", "--cli", "claude")
	if got.code == dispatch.ExitTripwire {
		t.Fatalf("transient fetch failure returned ExitTripwire (5): out=%s err=%s", got.out, got.err)
	}
	r.expect(got, dispatch.ExitFailure, "could not be fetched")
	if st := r.state("c0010"); st.Outcome != dispatch.OutcomeNetwork {
		t.Fatalf("begin() state.Outcome = %q, want %q", st.Outcome, dispatch.OutcomeNetwork)
	}
	if err := os.Rename(offline, r.origin); err != nil {
		t.Fatal(err)
	}

	// 2. Mid-step fetch failure in chain mode (st.Mode == modeChain, st.Step == "z-design"): exit 1,
	// OutcomeNetwork, stopFirst prints retryable network guidance.
	r.drive = func(modelstep.RunRequest) modelstep.RunResult {
		if err := os.Rename(r.origin, offline); err != nil {
			t.Fatal(err)
		}
		return ended("ok", "done", 40)
	}
	mid := r.run("c0010", "--cli", "claude")
	r.expect(mid, dispatch.ExitFailure, "NETWORK:", "transient network error", "rerun ./zn dispatch c0010")
	if st := r.state("c0010"); st.Mode != modeChain || st.Outcome != dispatch.OutcomeNetwork || st.Step != "z-design" {
		t.Fatalf("mid-step state = %+v, want mode=%s step=z-design outcome=%s", st, modeChain, dispatch.OutcomeNetwork)
	}
	if err := os.Rename(offline, r.origin); err != nil {
		t.Fatal(err)
	}

	// 3. Plain chain run with st.Mode == modeChain (bypasses chain.go:208's modeStep reset) must clear
	// OutcomeNetwork in top() and invoke z-design without retry.
	r.drive = func(modelstep.RunRequest) modelstep.RunResult { return ended("ok", "done", 50) }
	res := r.run("c0010", "--cli", "claude")
	if len(r.drove) != 2 {
		t.Fatalf("plain chain after OutcomeNetwork started %d steps total, want 2 (out=%s err=%s)", len(r.drove), res.out, res.err)
	}
	if st := r.state("c0010"); st.Outcome != dispatch.OutcomeOK {
		t.Fatalf("after origin restored: Outcome = %q, want %q", st.Outcome, dispatch.OutcomeOK)
	}
}

func TestD0591AC3_NetworkDoesNotOverwriteLatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		trigger   func(*rig)
		wantCode  int
		wantState string
	}{
		{
			name:      "tripwire stays latched",
			trigger:   func(r *rig) { r.write(r.main+"/demo/src/m.luau", "return 2\n") },
			wantCode:  dispatch.ExitTripwire,
			wantState: dispatch.OutcomeTripwire,
		},
		{
			name:      "paused-main stays latched",
			trigger:   func(r *rig) { r.push(map[string]string{"demo/src/ext.luau": "return 9\n"}) },
			wantCode:  dispatch.ExitPaused,
			wantState: dispatch.OutcomePausedMain,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil)
			r.drive = func(modelstep.RunRequest) modelstep.RunResult {
				tc.trigger(r)
				return ended("ok", "done", 10)
			}
			r.expect(r.run("z-design", "c0010", "--cli", "claude"), tc.wantCode)
			if st := r.state("c0010"); st.Outcome != tc.wantState {
				t.Fatalf("initial outcome = %q, want %q", st.Outcome, tc.wantState)
			}
			// Make origin unreachable and run plain chain: exit 1, latched outcome must NOT be overwritten.
			offline := r.origin + ".offline"
			if err := os.Rename(r.origin, offline); err != nil {
				t.Fatal(err)
			}
			r.expect(r.run("c0010", "--cli", "claude"), dispatch.ExitFailure, "could not be fetched")
			if st := r.state("c0010"); st.Outcome != tc.wantState {
				t.Fatalf("after network failure: outcome = %q, want %q preserved", st.Outcome, tc.wantState)
			}
			// Restore origin: plain chain must still refuse at the latched exit code without starting a step.
			if err := os.Rename(offline, r.origin); err != nil {
				t.Fatal(err)
			}
			r.drive = nil
			r.expect(r.run("c0010", "--cli", "claude"), tc.wantCode)
			if len(r.drove) != 1 {
				t.Fatalf("expected 1 step total (latch bypassed), got %d", len(r.drove))
			}
		})
	}
}
