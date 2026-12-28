## 2026-12-27, c0822, step

### Decided and why
- Applied the exact 7 edits specified in `c0822.md` (`stripSvgOverlayHelper` in the 5 DOM-measurement checks and refreshed `L=`/`G=` masked digests in `done/f0588/check.sh` and `done/f0630/check.sh`).
- Stopped and escalated without finishing `c0822` because the shared `znlive` test pool switched to `can_sandbox: false` mid-run after a `context canceled` error in `task-52` AC3, and this worker runs inside an outer macOS sandbox where nested `/usr/bin/sandbox-exec` is unavailable. Did not bypass `pickman_signal_jail` or touch the host `znlive` daemon.

### Done and left
- Done (committed on `R0565/1/c0822`):
  - All 5 `stripSvgOverlayHelper` edits: `z-nile/tests/acceptance/f0588/list.test.mjs`, `z-nile/tests/acceptance/f0630/godview.test.mjs`, `z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs`, `z-nile/tests/acceptance/f0755/grand_plan_test.go`, `z-nile/tests/tooling/app-live.node.js`.
  - Refreshed `L=63c0624aec8570f039fd45e57b1cd29af5578ef3f97ab7b614838d28c06856ae` in `.trackers/z-nile/issues/done/f0588/check.sh` and `G=a97f07c83dc9fa4851d80fe4aa29616425dfe5e81d337ec28396e02e36f3c629` in `.trackers/z-nile/issues/done/f0630/check.sh` (`C=` unchanged).
  - Observed in `task-52` before `znlive` lost `can_sandbox: true`: `AC1: PASS`, `AC2: PASS`, `AC3: --- PASS: TestAC3_DigestsAndNoProdChanges (0.12s)` (followed by `znlive pool-exec: refused error: context canceled`).
  - Observed directly: `node z-nile/tests/tooling/app-live.node.js z-nile/app` exited 0; `node --test` on `f0588/list.test.mjs`, `f0630/godview.test.mjs`, `f0703/tributary-tiers.test.mjs` passed 22/23 (only failure is `f0630 AC3`'s `pickman_signal_jail` call).
- Left:
  - Re-run `./zn check c0822` (expect 4/4 PASS) once `znlive` reports `can_sandbox: true` or run in an unsandboxed host shell.
  - Append Verification log to `c0822.md`, record `decisions.md` if needed, run `./zn finish c0822`, `./zn trace R0565`, final review (`zz-review --mode final`), harvest check, and `Ready to merge`.

### Key files
- `z-nile/tests/acceptance/f0588/list.test.mjs`
- `z-nile/tests/acceptance/f0630/godview.test.mjs`
- `z-nile/tests/acceptance/f0703/tributary-tiers.test.mjs`
- `z-nile/tests/acceptance/f0755/grand_plan_test.go`
- `z-nile/tests/tooling/app-live.node.js`
- `.trackers/z-nile/issues/done/f0588/check.sh`
- `.trackers/z-nile/issues/done/f0630/check.sh`
- `z-nile/lib/fence.sh` (`pickman_signal_jail`)

### Tried and failed
- `./zn check c0822` (run 1, `task-52`): AC1 PASS, AC2 PASS, AC3 test body PASS then `znlive pool-exec: refused error: context canceled`, AC4 22/23 PASS (f0630 AC3 failed `signal-jail`).
- `node --test --test-name-pattern "^AC3:" tests/acceptance/f0630/godview.test.mjs` (both default `TMPDIR` and `.cache/.tmp`): failed with `signal-jail: signal confinement could not be enforced on macOS`.
- `./zn check c0822` (run 2, `task-86`): AC1/AC2/AC3 all immediately failed `signal-jail` because `znlive pool-status --dir /Users/philipbergen/code/pickman/.cache/live` now reports `"can_sandbox":false`.
