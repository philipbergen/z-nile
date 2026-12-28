## 2026-12-27, c0821, step

### Decided and why
- Applied the exact `hasReadyBand` branch from `c0821.md` Design to `TestAC1_ExclusiveCrossTributaryPlacementAndOrdering` in `z-nile/tests/acceptance/f0755/grand_plan_test.go` (no deviations, no production changes).
- Stopped at the outer-sandbox `pickman_signal_jail` refusal rather than weakening or bypassing any repository guard. Wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0568/questions.md` with 3 options and recommended rerunning `./zn check c0821`, `z-nile/check.sh --project z-nile --affected`, `./zn finish c0821`, and final review outside the nested `sandbox-exec` restriction.

### Done and left
- Done: `R0568/1/c0821` opened (draft PR #1724); red check reproduced expected `AssertionError: R.god.PLACEMENTS defines exact precedence`; `grand_plan_test.go` updated; `gofmt -l` clean; direct `./zn run` runs of `band_order_narrow_test.go` (AC1–AC3, 1.293s) and `f0755/grand_plan_test.go` (4/4, 0.122s) passed; `./zn promote-check R0568` passed; `z-nile/check.sh --project z-nile --affected` passed all steps except `go test (z-nile/go)`.
- Left: run `./zn check c0821` and `z-nile/check.sh --project z-nile --affected` in an environment where `pickman_signal_jail` can enforce macOS `sandbox-exec` signal confinement, then `./zn finish c0821`, `./zn trace R0568`, final review (`zz-review --mode final`), and `./zn done R0568`.

### Key files
- `z-nile/tests/acceptance/f0755/grand_plan_test.go` (edited `TestAC1_ExclusiveCrossTributaryPlacementAndOrdering`, lines 117–179)
- `.trackers/z-nile/issues/active/c0821/c0821.md` (`Verification log` updated)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0568/questions.md` (escalation written)

### Tried and failed
- `./zn check c0821` failed 0/4 with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- `z-nile/check.sh --project z-nile --affected` failed at `go test (z-nile/go)` with the same `signal-jail` refusal.
