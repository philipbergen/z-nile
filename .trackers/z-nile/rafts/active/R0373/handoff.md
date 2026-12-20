## 2026-12-19, c0665, step
### Decided and why
- Appended c0665's `zz-review/SKILL.md` Design mode item as `15. **Over-pinning & stub-fixture check** (c0665)` after `14. **Taste** (f0531)` because `f0531` already occupies item 14; tests do not pin item numbers (per R5). Deviation recorded in `c0665.md` Verification log.
- Did not unset `ZN_DISPATCH` / `ZN_PUBLISH_BROKER` to run `./zn finish c0665` (AGENTS.md forbids agents from modifying dispatch session variables) and did not edit `statebus/bus.go` or the failing tests (outside `c0665`'s `Touched modules`).

### Done and left
- Done:
  - `./zn start R0373` opened branch `R0373/1/c0665` (draft PR #1507).
  - Confirmed expected-red `./zn check c0665` (0/3) and red-first `TestOverpinDocs`.
  - Updated `z-nile/skills/z-design/SKILL.md`, `z-nile/skills/zz-review/SKILL.md`, and `z-nile/go/internal/goaffected/goaffected.go`.
  - Added `z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go`.
  - Ran mutants R1–R6 under `./zn run --time 120` + `pickman_signal_jail --require` (6/6 killed) and committed `mutants.md`, `Verification log`, and `acceptance/watch.txt`.
  - `./zn check c0665` passes 3/3 ACs.
- Left:
  - `./zn finish c0665` (blocked by unrelated `statebus/bus.go:67` `os.Getenv("ZN_PUBLISH_BROKER")` leak under `ZN_DISPATCH=1`).
  - Whole-raft verification, `trace.md`, final review, harvest confirmation, and `./zn done R0373`.

### Key files
- `z-nile/skills/z-design/SKILL.md`
- `z-nile/skills/zz-review/SKILL.md`
- `z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go`
- `z-nile/go/internal/goaffected/goaffected.go`
- `.trackers/z-nile/issues/active/c0665/mutants.md`
- `.trackers/z-nile/issues/active/c0665/c0665.md`
- `.trackers/z-nile/issues/active/c0665/acceptance/watch.txt`
- `z-nile/go/internal/statebus/bus.go:67` (unrelated blocker reading `os.Getenv("ZN_PUBLISH_BROKER")`)

### Tried and failed
- `./zn finish c0665` (twice): both failed `preflight static` in `go test` on `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`hotlist_test.go:112: hits before=0 after=0`) and `TestCollectHotParityWithCollect` (`hot_parity_test.go:212: CollectHot(asked="") returned ok=false`). All other packages (including `checkdesign`, `goaffected`, `modtest`) passed.
- Verified root cause: under `pickman_signal_jail`, both tests pass immediately with `env -u ZN_DISPATCH -u ZN_HEADLESS -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN` because `gittest.Env` strips those vars from the child env slice, while `z-nile/go/internal/statebus/bus.go:67` still reads `os.Getenv("ZN_PUBLISH_BROKER")` from the test process environment.
