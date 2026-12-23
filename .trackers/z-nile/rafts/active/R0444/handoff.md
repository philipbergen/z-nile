## 2026-12-23, d0751, step

### Decided and why
- Implemented the exact fix specified in `d0751.md`: added `"--no-track"` to both `git switch -c` calls and their `deliveryutil.GitFailure` slices in `z-nile/go/internal/cmd/start/start.go` (lines 110–111 and 338–339).
- Added unit tests `TestStartNoTrackReadiedAndBacklog` (4 subtests: readied, backlog, readied-failure-message, backlog-failure-message) in `z-nile/go/internal/cmd/start/guards_test.go`, verified red before the fix and green after.
- Did NOT edit the sequestered `.trackers/z-nile/issues/active/d0751/check.sh`. When `./zn check d0751` ran, AC1 and AC2's underlying Go acceptance tests (`TestD0751AC1_StartReadiedNoTrack` and `TestD0751AC2_StartBacklogNoTrack`) both printed `--- PASS`, and AC3 passed, but `check.sh`'s `run_ac_test` regex check failed because it leaves a trailing `$` anchor on `${want#^}`. Escalated via `questions.md` and a `BLOCKED:` PR comment.

### Done and left
- Done:
  - Red-first unit tests in `z-nile/go/internal/cmd/start/guards_test.go` (failed before fix for `.git/config` change and missing `--no-track` in stderr).
  - Fix in `z-nile/go/internal/cmd/start/start.go` (2 replacements).
  - `./zn check d0751` run: AC3 `PASS`; AC1/AC2 Go tests `--- PASS` (0.37s and 0.35s) but rejected by `check.sh:40` grep bug.
- Left:
  - Human decision on how to repair `.trackers/z-nile/issues/active/d0751/check.sh` line 40 (or lines 61–62).
  - Re-run `./zn check d0751` (expect 3/3 PASS), `./zn finish d0751`, trace skeleton, final review, and `./zn done R0444`.

### Key files
- `z-nile/go/internal/cmd/start/start.go` (lines 110–111, 338–339): `--no-track` fix committed on layer.
- `z-nile/go/internal/cmd/start/guards_test.go`: `TestStartNoTrackReadiedAndBacklog` unit tests committed on layer.
- `.trackers/z-nile/issues/active/d0751/check.sh` (lines 40, 61–62): sequestered check with the trailing `$` grep bug (`^--- PASS: ${want#^}`).
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0444/questions.md`: escalation with 3 alternatives and recommendation.

### Tried and failed
- `./zn check d0751` fails AC1 and AC2 solely due to `check.sh:40`: `grep -qE -- "^--- PASS: ${want#^}" "$log"` does not match `--- PASS: TestD0751AC1_StartReadiedNoTrack (0.37s)` because `want` ends with `$`. Do not retry expecting AC1/AC2 to pass until `check.sh` is repaired.
