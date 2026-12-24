## 2026-12-22, d0454, step
### Decided and why
- Implemented Rules 1-3 of d0454 verbatim: updated `deliveryutil.GitPush` to record `refs/zn/pushed/<layer>` only after exit 0 when on a valid layer branch whose upstream is `origin/<branch>`; added `noteLayerPush` in `approve/approve.go`, called it from `(*work).push`, removed the duplicate `NotePushed` block in `(*work).countActive`, and added `NotePushed`/`noteLayerPush` calls after exit 0 in `pushWorktreeBranchesBatch`, `pushActiveLayersBatch`, and `approveOriginLayerBatch`.
- Added unit tests `TestGitPushRecordsLayerTipAndGuards` (`deliveryutil_test.go`) and `TestWorkPushRecordsLayerTipAndKeepsOnFailure` (`batch_test.go`); confirmed both failed red before implementation and pass after.
- Stopped at `questions.md` instead of editing the sequestered acceptance test `acceptance/layer_push_test.go`, because AC2 fails due to `f0339` (ticket explainer page, landed on `origin/main` at `2251449992` / `a8f2dbb62`) requiring `explainer.html` during `approve` when d0454's pre-`f0339` test fixture has none.

### Done and left
- Done: Code changes for Rules 1-3, unit tests (red-then-green), `gofmt`, `go vet`, and `./zn check d0454` ran with AC1, AC3, AC4, AC5, AC6 PASS (5/7).
- Left:
  - AC2 fails solely on missing `explainer.html` in the sequestered `acceptance/layer_push_test.go` fixture after `f0339` landed on `origin/main`.
  - AC7 fails in this outer sandbox because `pickman_signal_jail` cannot use `/usr/bin/sandbox-exec`.
  - `/Users/philipbergen/code/pickman/.git/config` was read-only (`Operation not permitted`) in this sandbox, so `./zn start R0432` created local branch `R0432/1/d0454` at `origin/main` (`a8f2dbb62`) but failed to set upstream tracking; start commit and edits are committed locally on `R0432/1/d0454`, not pushed.
  - Not yet done: `mutants.md`, `./zn finish d0454`, `trace.md`, final review, and `./zn done R0432`.

### Key files
- `z-nile/go/internal/cmd/deliveryutil/recording.go`
- `z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go`
- `z-nile/go/internal/cmd/approve/approve.go`
- `z-nile/go/internal/cmd/approve/batch.go`
- `z-nile/go/internal/cmd/approve/batch_test.go`
- `.trackers/z-nile/issues/active/d0454/acceptance/layer_push_test.go` (sequestered, untouched)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0432/questions.md`

### Tried and failed
- `./zn start R0432`: created branch `R0432/1/d0454` at `origin/main` (`a8f2dbb62`) then exited 1 with `could not lock config file /Users/philipbergen/code/pickman/.git/config: Operation not permitted`. Switched to `R0432/1/d0454` and added the empty start commit manually.
- `./zn check d0454`: AC1/AC3/AC4/AC5/AC6 PASS; AC2 FAIL because `f0339` requires `explainer.html` in the sequestered fixture; AC7 FAIL because `pickman_signal_jail` cannot enforce signal confinement inside the outer sandbox.

## 2026-12-23, d0454, step
### Decided and why
- Resolved the merge conflict in `z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go` by keeping both `TestGitPushRecordsLayerTipAndGuards` (d0454) and `TestRebaseUpstream` (d0487), then completed `./zn sync` to `40792b531f`.
- Added `.trackers/z-nile/issues/active/d0454/explainer.html` for contract `620ebc522491817a9072a8f24c44290b850e96e51c95a516411b0c0927ab94a3` and verified `./zn explain d0454` passes (`ok`).
- Stopped at `questions.md` instead of modifying `d0487`'s `finishParentOf` in `restack.go` (outside d0454 scope) or editing sequestered `d0454/check.sh`.

### Done and left
- Done:
  - `./zn sync` succeeded (HEAD merged with `origin/main` at `40792b531f`).
  - `./zn check d0454` now passes **AC1, AC2, AC3, AC4, AC6 (5/7)** — `f0339` explainer fix in AC2 works cleanly.
  - `gofmt`, `go vet`, and `go test -count=1` pass on all 5 packages in AC7 (`deliveryutil`, `approve`, `restack`, `commit`, `modtest`).
  - `explainer.html` created and `./zn explain d0454` passes (`ok`).
  - `[gate] mutants = "suspended"` and `lessons_harvest = "suspended"` in `z-nile/settings.toml`.
- Left:
  - AC5 fails after layer 1 resolves and pushes because `d0487` (`f936e49ded`) on `origin/main` causes `finishParentOf` (`restack.go:307-322`) to return `""` when `c0041`'s top commit is amended with a non-metadata file (`z-nile/c0041.txt`), falling back to `forkSHA` and replaying `c0040`'s `shared.txt` change onto `new c0040`.
  - AC7 fails in this outer sandbox because sequestered `d0454/check.sh:29` explicitly sets `export ZN_TEST_POOL=off`, bypassing the `znlive` pool fast path where `/usr/bin/sandbox-exec` is unavailable.
  - Not yet done: `./zn finish d0454`, `trace.md`, final review, and `./zn done R0432`.

### Key files
- `.trackers/z-nile/issues/active/d0454/explainer.html`
- `.trackers/z-nile/issues/active/d0454/check.sh` (line 29: `ZN_TEST_POOL=off`, sequestered)
- `.trackers/z-nile/issues/active/d0454/acceptance/layer_push_test.go` (AC5 `TestD0454AC5_ApproveThenRestack`, sequestered)
- `z-nile/go/internal/cmd/restack/restack.go` (lines 297-322, `d0487` `finishParentOf`)
- `z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go` (merge conflict resolved)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0432/questions.md`

### Tried and failed
- `./zn check d0454`: AC1/AC2/AC3/AC4/AC6 PASS (5/7); AC5 FAIL on `R0040/2/c0041` spurious conflict in `z-nile/shared.txt` caused by `d0487` (`f936e49ded`) falling back to `forkSHA` after hand amend touches `z-nile/c0041.txt` (no `"someone else's work"` refusal); AC7 FAIL because `d0454/check.sh:29` sets `ZN_TEST_POOL=off` and `/usr/bin/sandbox-exec` is unavailable in the outer sandbox.

## 2026-12-23, d0454, step
### Decided and why
- Re-verified both remaining blockers directly in this session rather than retrying edits to sequestered files or `d0487`'s `restack.go` (outside `d0454` scope).
- Wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0432/questions.md` with plain-English `## Choice prompts` framing (Q1 for AC5/`d0487`, Q2 for AC7/`pickman_signal_jail`) and stopped cleanly without modifying `restack.go`, `check.sh`, or `acceptance/layer_push_test.go`.

### Done and left
- Done:
  - Independently reproduced `AC5` failure with `ZN_ROOT=/Users/philipbergen/code/pickman/.worktree/R0432`: `restack after approve + amend` passes, then `continue after approve conflict` fails exit 3 on `R0040/2/c0041` spurious conflict in `z-nile/shared.txt`.
  - Independently reproduced `pickman_signal_jail` refusal on macOS outer sandbox (`rc=1`, `/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals`).
  - Confirmed `./zn work next R0432` reports `R0432 layer 1 d0454: finish d0454`.
- Left:
  - Owner decision on Q1 (`d0487` `finishParentOf` vs `d0454` scope vs `AC5` test) and Q2 (`AC7` sandbox/`ZN_TEST_POOL=off`).
  - Once unblocked: `./zn finish d0454`, `trace.md`, final review, and `./zn done R0432`.

### Key files
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0432/questions.md`
- `z-nile/go/internal/cmd/restack/restack.go` (lines 297-322, `d0487` `finishParentOf`)
- `.trackers/z-nile/issues/active/d0454/check.sh` (line 29: `ZN_TEST_POOL=off`)
- `.trackers/z-nile/issues/active/d0454/acceptance/layer_push_test.go` (`TestD0454AC5_ApproveThenRestack`)

### Tried and failed
- `pickman_signal_jail -- echo "jail-ok"`: `rc=1` (`signal-jail: signal confinement could not be enforced on macOS`).
- `TestD0454AC5_ApproveThenRestack` with `ZN_ROOT=/Users/philipbergen/code/pickman/.worktree/R0432`: exit 1, `continue after approve conflict failed (3)` with spurious conflict in `z-nile/shared.txt` on `R0040/2/c0041`.
- Note: running `TestD0454AC5_` with `ZN_ROOT=/Users/philipbergen/code/pickman` (main checkout) tests the unfixed binary and hits `"someone else's work"` instead; always pass the worktree `ZN_ROOT`.
