## 2026-12-26, c0135, step

### Decided and why
- Implemented the full Go design for `c0135` using pure helpers in `z-nile/go/internal/trackerfmt/slugs.go`, shared across `audit`, `newcmd`, `ready`, `query`, `work`, `watchcmd`, and `trackerstate`.
- Added `stateutil.ItemDocPath` (handling `""`, `"active/"`, `"done/"`, `"retired/"`) instead of editing `internal/publish` (a non-goal), because `publish.ItemPath` does not strip `retired/`.
- Added `if !strings.Contains(rel, "/issues/") { continue }` in `watchcmd/defect.go:openItem` so a raft sharing a `type: defect` slug never suppresses filing an open defect/chore.
- Updated `c0082/cli.spec.luau` so `DONE10` uses `done-item` (not `first-item`) because line 165 asserts `audit` passes after `renumber` splits `c0010` and `c0021` into distinct IDs.
- Added `z-nile/go/internal/trackerfmt/slugs.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `modtest.TestLiveSpecsWatchEveryGoSource` stays green.
- Recorded minimal fixture adaptations to `acceptance/slugs_cli_test.go` as `G12` (`z-nile/templates/prompt.md` stub in `newFixture`) and `G13` (swap `pull --rebase` before modifying tracked `old.luau` in `TestC0135AC4`).
- Stopped at `questions.md` without calling `./zn finish c0135` because AC7 hits 3 live duplicate raft slugs on `origin/main` created outside `R0544` (`R0093`/`R0543`, `R0418`/`R0541`, `R0538`/`R0540`) and AC8 hits pre-existing `TestWorkRunResolveSafeCLIPathChecksGuard` failing only when `c0135/check.sh` sets `TMPDIR` inside `z-nile/.cache/`.

### Done and left
- Done: All code, unit tests, skill docs, `c0082/cli.spec.luau` override, and `live-cli.watch.txt` are implemented and verified green:
  - `TestC0135AC1`, `TestC0135AC2`, `TestC0135AC3`, `TestC0135AC4`, `TestC0135AC5`, `TestC0135AC6` all PASS.
  - `c0082/cli.spec.luau` PASS (10/10, `stylua` + `selene` clean).
  - `z-nile/check.sh --affected` PASS (`GATE PASSED (affected)`, 149.2s).
- Left:
  - Resolve Q1 (the 3 duplicate raft slugs on `origin/main`) and Q2 (`f0420_test.go:202` under `check.sh`'s `.cache/` `TMPDIR`).
  - Re-run `./zn check c0135` (expect 8/8 PASS), run `./zn finish c0135`, `./zn trace R0544`, final adversarial review (`zz-review --mode final`, auditing `G12`/`G13` in `acceptance/slugs_cli_test.go` with `Acceptance audit:`), confirm harvest, and `./zn done R0544`.

### Key files
- `z-nile/go/internal/trackerfmt/slugs.go`, `slugs_test.go`
- `z-nile/go/internal/cmd/stateutil/render.go` (`ReserveIDOnOriginCheck`, `ItemDocPath`)
- `z-nile/go/internal/cmd/newcmd/newcmd.go`, `ready/ready.go`, `audit/audit.go`, `query/cluster.go`, `query/raftplan.go`, `work/workpick.go`, `watchcmd/defect.go`, `trackerstate/watchvet.go`
- `z-nile/tests/acceptance/c0082/cli.spec.luau`, `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/c0135/acceptance/slugs_cli_test.go`, `guesses.md` (`G12`, `G13`)
- `.trackers/z-nile/issues/active/c0135/c0135.md` (`Verification log`)

### Tried and failed
- Initial `slugTakenOnOrigin` / `takenRaftSlugsOnOrigin` checked `gerr != nil` from `cli.GitRun`, which treated `git grep` exit `1` (no match) as an error; fixed to `code != 0 && code != 1`.
- Initial `slugTakenOnOrigin` / `takenRaftSlugsOnOrigin` called `publish.ItemPath`, which omits `retired/` and missed retired raft `R0013` in AC2; replaced with `stateutil.ItemDocPath`.
- Initial `c0082/cli.spec.luau` override kept `first-item` on both `C10` and `DONE10`, which failed `audit` on line 165 after `renumber` split the IDs; changed `DONE10` to `done-item`.
- Re-running `./zn check c0135` without fixing the 3 `origin/main` duplicate raft slugs (`R0093`/`R0543`, `R0418`/`R0541`, `R0538`/`R0540`) or `f0420_test.go` under `.cache/` `TMPDIR` cannot pass AC7/AC8.

## 2026-12-26, Q1 & Q2 resolution (both Option 1)
- **Q1 (Option 1):** Done on `origin/main` (renamed stopped `R0543` -> `dispatch-retry-passes-answer-2`, orphan `R0418` -> `go-git-local-writes-packfile-2`, orphan `R0538` -> `model-id-bracket-and-legacy-author-match-2`). Sync-merge `origin/main` into `R0544/1/c0135` before re-running `./zn check c0135`.
- **Q2 (Option 1):** Update `TestWorkRunResolveSafeCLIPathChecksGuard` in `z-nile/go/internal/cmd/work/f0420_test.go` to test against an executable outside any `.cache/` directory (e.g., `/bin/sh`) so it passes whether `TMPDIR` sits inside `.cache/` or outside. Do NOT edit `c0135/check.sh`.
- Then run `./zn check c0135` (expect 8/8 PASS), `./zn finish c0135`, `R0544/check.sh`, `./zn trace R0544`, `final-review-001` (`zz-review --mode final` with `Acceptance audit:`), confirm harvest, `./zn explain c0135`, and stage with `./zn done R0544 --stage`.

## 2026-12-26, c0135, step

### Decided and why
- Resolved Q1 (synced `origin/main` `ab5dc0fd5b`) and Q2 (`outside := "/bin/sh"` in `z-nile/go/internal/cmd/work/f0420_test.go`); passed initial `./zn check c0135` (8/8), `./zn finish c0135` (`dead3eb419`), `R0544/check.sh` (3/3), and ran `final-review-001` (`gemini-4-neon-high`, `same-model=no`).
- Fixed both `final-review-001` high findings (`854940f67b`) and wrote `final-refute-001.md` + `R0544/harvest.md` (`489917aafe`):
  - **F1:** Added `WorkRaftSummary.Slug` and `WorkSummary.TakenRaftSlugs` (filtered to `coupled-*` across all states incl. `done/` and `retired/`, ignoring issue slugs) in `trackerindex/{types,query}.go`, forwarded `taken_raft_slugs` in `livecmd/busindex.go`, added `work.Input.TakenRaftSlugs` (`work/work.go`), populated on hot (`hot.go`) and cold (`workread.go`, single `git grep`) paths, unioned in `workpick.go:evalClusterCandidate`. Keeping `TakenRaftSlugs` filtered to `coupled-*` preserves exact hot/cold parity (`TestCollectHotParityWithCollect` PASS) without bloating `work.Input.Rafts`.
  - **F2:** Updated `z-nile/tests/acceptance/d0694/watch-map-miss-dedupe.spec.luau:168-170` (`watch-map-miss-2`), added it to `c0135.md` `Overrides:` with `G14` and `D7`, updated `z-nile/tests/tooling/watch-map.spec.luau` (`suiteRedOnMain` optional `expectedSlug`, `watchmap-red-chore` -> `suite-red-2`), and refreshed `explainer.html` (`contract dd5b0bd3eeb3`).
- Stopped at `questions.md` because `znlive` stopped mid-run during `task-217` (`znlive pool-exec: refused error: context canceled`) and the outer macOS sandbox forbids autostarting `znlive` or nesting `sandbox-exec`, blocking `./zn finish c0135` and `watch-map.spec.luau` re-verification.

### Done and left
- Done: Initial `c0135` 8/8 + `finish` + `R0544/check.sh` 3/3 + `final-review-001`; F1 & F2 fixes committed (`854940f67b`), `final-refute-001.md` & `R0544/harvest.md` committed (`489917aafe`); `trackerindex` (5.26s), `livecmd` (3.89s), `work` (4.30s) Go tests PASS; `d0694/watch-map-miss-dedupe.spec.luau` 4/4 PASS under `ZN_LUAU_SPECS=run`; `stylua`, `selene`, `luau-lsp analyze`, `gofmt`, `go vet`, `./zn explain c0135` all PASS.
- Left (once `znlive` is running outside the sandbox):
  - Re-run `cd z-nile && ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/watch-map.spec.luau` (expect 16/16 PASS).
  - Re-run `./zn finish c0135` (expect 8/8 PASS + full Go suite green).
  - Regenerate `trace-001.md` (`./zn trace R0544 > .trackers/z-nile/rafts/active/R0544/trace-001.md`) and commit it.
  - Run `bash .trackers/z-nile/rafts/active/R0544/check.sh` (expect 3/3 RC0 PASS).
  - Run `final-review-002` (`./zn dispatch zz-review R0544 --mode final`), commit review + address any findings.
  - Owner approves `c0135` (`./zn approve c0135` for `G12`/`G13`/`G14` and updated `Overrides:`) and lands (`./zn done R0544`).

### Key files
- `z-nile/go/internal/trackerindex/{types,query,c0135_slugs_test}.go`, `z-nile/go/internal/livecmd/busindex.go`
- `z-nile/go/internal/cmd/work/{work,hot,workread,workpick,hot_parity_test,plan_test,c0135_slugs_test,f0420_test}.go`
- `z-nile/tests/acceptance/d0694/watch-map-miss-dedupe.spec.luau`, `z-nile/tests/tooling/watch-map.spec.luau`
- `.trackers/z-nile/issues/active/c0135/{c0135.md,guesses.md,decisions.md,explainer.html}`
- `.trackers/z-nile/rafts/active/R0544/{final-review-001.md,final-refute-001.md,harvest.md,trace-001.md,handoff.md}`

### Tried and failed
- Re-running `d0694/watch-map-miss-dedupe.spec.luau` and `watch-map.spec.luau` together (`task-217`): `dedupe` passed 4/4, then `watch-map.spec.luau` failed with `znlive pool-exec: refused error: context canceled`.
- Re-running `watch-map.spec.luau` solo with `ZN_TEST_POOL=off` and without it: outer macOS sandbox refuses nested `sandbox-exec`.
- `./zn live pool-status --autostart`: exit 3 (`outer sandbox prevents autostarting the default daemon`).
- `./zn finish c0135` (`task-248`): AC1–AC6 & AC8 failed with `signal-jail: signal confinement could not be enforced on macOS` and AC7 failed unable to jail `c0082/cli.spec.luau`.

## 2026-12-27, c0135, step

### Decided and why
- `znlive` was back up (`can_sandbox: true`, `ok: true`), so completed the full verification, finish, final-review-002, and per-layer review-001 pipeline.
- Fixed two assertion bugs caught by running `z-nile/tests/tooling/watch-map.spec.luau` under `ZN_LUAU_SPECS=run`: `watchmap-red-chore` now checks `"(suite-red-2)"`, `"pushed defect suite-red"` (per `net.go:639`), and `#suiteRedOnMain(f, "suite-red-2") == 1`; `watchmap-red-quote` was restored to `"pushed defect suite-red"` and `#suiteRedOnMain(f) == 1` (since `d0901` only quotes `slug: suite-red` in its body).
- Updated `c0135.md` Verification log and `final-refute-001.md` to match the observed `16 passed, 0 failed` output.
- Ran `./zn dispatch zz-review R0544 --mode final` (`final-review-002.md`: `Verdict: approve`, F1 & F2 closed, zero findings) and `./zn dispatch zz-review c0135 --mode code` (`review-001.md`: `Verdict: approve`, zero findings, stamped to finish commit `bcb03b61b0`, required because `R0544` has `layers: reviewed` and `c0135` is `risk: risky`).
- Stopped at `questions.md` Q1 without editing `acceptance_audit.go`, `c0135.md`'s `Overrides:`, or `origin/main` because `./zn done R0544 --stage` and `./zn work next R0544` both refuse with `c0135: Overrides: in Regression guard changed alongside acceptance/slugs_cli_test.go (refused)` (`z-nile/go/internal/trackerfmt/acceptance_audit.go:386-393`).

### Done and left
- Done (all green, committed, and pushed at `645bcff3b1`):
  - `watch-map.spec.luau` under `ZN_LUAU_SPECS=run` -> PASS (`16 passed, 0 failed`); `d0694/watch-map-miss-dedupe.spec.luau` -> PASS (`4 passed, 0 failed`).
  - `./zn finish c0135` -> PASS (8/8 ACs, all Go packages green, squashed to `bcb03b61b0`).
  - `bash .trackers/z-nile/rafts/active/R0544/check.sh` -> PASS (`3/3 criteria passed`).
  - `./zn trace R0544 --check` -> `ok: R0544`; `./zn promote-check R0544` -> `promote-check OK`; `./zn explain c0135` -> `ok` (`contract dd5b0bd3eeb3`).
  - `final-review-002.md` -> `Verdict: approve` (zero findings, `Acceptance audit: c0135 pass`); `trace-002.md` committed.
  - `c0135/review-001.md` -> `Verdict: approve` (zero findings, stamped to `bcb03b61b0`, `Acceptance audit: c0135 pass`).
- Left:
  - Owner resolves Q1 in `.cache/dispatch/R0544/questions.md` (Option 1 recommended: land `Overrides:` addition and optionally `G12`/`G13` fixture fix on `origin/main`, sync `R0544`, re-finish/re-stage).
  - Owner approves `c0135` (`./zn approve c0135` for `G12`/`G13`/`G14` and updated `Overrides:`) and lands (`./zn done R0544`).

### Key files
- `z-nile/tests/tooling/watch-map.spec.luau`
- `z-nile/go/internal/trackerfmt/acceptance_audit.go:386-393` (guard refusing `Overrides:` + `acceptance/` edit together)
- `.trackers/z-nile/issues/active/c0135/{c0135.md,review-001.md,guesses.md,decisions.md,explainer.html,acceptance/slugs_cli_test.go}`
- `.trackers/z-nile/rafts/active/R0544/{final-review-002.md,final-refute-001.md,trace-001.md,trace-002.md,handoff.md}`
- `.cache/dispatch/R0544/questions.md`

### Tried and failed
- First `./zn finish c0135` (`task-70`): hit unrelated 40ms timing flake in `znile/internal/cmd/done` (`TestPRSyncReconcileConcurrentAndFallback`, `maxInFlight=1`); passed cleanly on retry (`task-79`).
- First `watch-map.spec.luau` run (`task-40`): failed lines 238 (`"pushed defect suite-red-2"` vs `net.go:639`'s `"pushed defect suite-red"`) and 253 (`watchmap-red-quote` mistakenly changed to `suite-red-2`); fixed and passed 16/16 (`task-61`).
- `./zn done R0544 --stage`: initially refused because `74c2d01f10` wasn't pushed to `origin/R0544/1/c0135` (pushed), then refused for missing `review-001.md` (ran per-layer `zz-review --mode code`, committed & pushed), then refused at `acceptance_audit.go:391` (`Overrides:` changed alongside `acceptance/slugs_cli_test.go`).
