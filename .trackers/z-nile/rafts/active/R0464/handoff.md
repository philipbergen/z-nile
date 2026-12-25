## 2026-12-24, c0736, step
### Decided and why
- Applied the exact 5 `narrowedHunks` from `.trackers/z-nile/issues/active/c0736/acceptance/c0736_test.go` to the three promoted specs without modifying any sequestered file, runtime code, or helper.
- Escalated via `questions.md` and a `BLOCKED:` PR comment instead of editing `.trackers/z-nile/issues/active/c0736/check.sh`, which is sequestered and immutable during execution.

### Done and left
- Done:
  - Applied all 5 hunks in `z-nile/tests/acceptance/f0465/rework-guards.spec.luau`, `z-nile/tests/acceptance/c0522/guess-and-rework.spec.luau`, and `z-nile/tests/acceptance/c0522/parity-cmds.spec.luau`.
  - `stylua --check` exit 0; `selene` 0 errors / 0 warnings; `./zn promote-check c0736` `promote-check OK`.
  - `TestC0736AC1_NarrowedStubs` passes (`--- PASS: TestC0736AC1_NarrowedStubs (0.41s)`).
  - All three Luau specs pass with `ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off`: `c0522/parity-cmds` 3/3, `c0522/guess-and-rework` 1/1, `f0465/rework-guards` 2/2 (6 passed, 0 failed).
- Left:
  - Fix the regex bug in `.trackers/z-nile/issues/active/c0736/check.sh` line 25 (`grep -qE -- "^--- PASS: ${pat#^}"` leaves the trailing `$` from `pat="^TestC0736AC1_NarrowedStubs$"`, failing to match `(0.41s)`), rerun `./zn check c0736`, `./zn finish c0736`, trace/final review, and `./zn done R0464`.

### Key files
- `z-nile/tests/acceptance/f0465/rework-guards.spec.luau` (edited, committed)
- `z-nile/tests/acceptance/c0522/guess-and-rework.spec.luau` (edited, committed)
- `z-nile/tests/acceptance/c0522/parity-cmds.spec.luau` (edited, committed)
- `.trackers/z-nile/issues/active/c0736/check.sh` (sequestered, unedited; bug at line 25 / line 33)
- `.trackers/z-nile/issues/active/c0736/acceptance/c0736_test.go` (sequestered, unedited)

### Tried and failed
- `./zn check c0736`: exited 1 with AC1 `FAIL` even though `TestC0736AC1_NarrowedStubs` passed (`0.41s`), because `run_go_ac` runs `grep -qE -- "^--- PASS: ${pat#^}"` with `pat="^TestC0736AC1_NarrowedStubs$"` (retaining the trailing `$`), which cannot match Go's `--- PASS: TestC0736AC1_NarrowedStubs (0.41s)` line. Confirmed with `grep exit=1`.
