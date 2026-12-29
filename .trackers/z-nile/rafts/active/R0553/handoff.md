## 2026-12-27, f0446, step

### Decided and why
- Kept all `f0446` code strictly in native Go (`z-nile/go/`) and browser JS (`z-nile/app/{index.html,live.js}`) with zero `.luau`/`.spec.luau` files, preserving `c0433` column-12 `work_profile` and appending telemetry columns 13..21.
- Placed pure shared stats types, query engine, and saved-view logic in `z-nile/go/internal/stats` (zero `os`/`os/exec`/`internal/cmd` imports) so both `internal/cmd/stats` and `internal/web/stats.go` share one reader.
- Replaced `sliceReader` in `internal/web/stats.go` with `bytes.NewReader(body)` to satisfy `zz-arch` Rule 2 exported doc comment checks.
- Deleted unused `money` and `prng` kit helpers from `z-nile/app/index.html` after removing `<script data-mock="god.stats">` so `app-surfaces.node.js` passes.
- Added fallback `if (!isGodPage() && e.target.closest('[data-gv-act="toggle-stats"]'))` in `z-nile/app/live.js` so `stats-explorer-ui.test.mjs` sandbox (without `SURFACES`) triggers lazy `/api/stats` fetch and SSE `If-None-Match` refresh.
- Applied minimal fixture adaptations to `acceptance/stats_measures_and_rework_test.go` and `acceptance/stats_web_and_live_test.go`: `[[project]]` TOML syntax required by `projects.Parse`, `.trackers/next` required by `inRepoLayoutOnDisk`, `pdi_test.go` `/z-nile/bin` `PATH` filter when `ZN_DISPATCH` is stripped, and positional `znlive emit spent`. Final reviewer must audit these with an unfenced `Acceptance audit:` line.

### Done and left
- Done: all production code, unit tests, `cmd/zn` wiring (`nativeGoCommands` 103 -> 104), `web` routes (`/api/stats`, `/api/stats/views`), `app/live.js` live `god.stats` pane, `zz-rules`/`zz-stats` docs, `live-cli.watch.txt`, `gofmt`, and direct passes of AC1–AC5 plus `app-surfaces`/`app-live`/`app-links`.
- Left:
  1. Run `./zn check f0446` in an environment where `znlive` warm test pool or `sandbox-exec` is available.
  2. Build `.trackers/z-nile/issues/active/f0446/mutants.md` (rules R1–R12) and run `./zn finish f0446`.
  3. Run `./zn trace R0553`, commit `trace.md`, run the final adversarial review (`final-review-001.md`, including `Acceptance audit:` for the 2 fixture edits), confirm harvest, and run `./zn done R0553`.
  4. Record the `acceptance/` fixture adaptations with `./zn guess f0446 --step build` (if not already recorded outside `ZN_DISPATCH=1`).

### Key files
- `z-nile/go/internal/stats/{types,query,views,stats_test}.go`
- `z-nile/go/internal/cmd/stats/{collect,facts,stats,stats_test}.go`
- `z-nile/go/internal/web/{stats,stats_test,web,approvals,approvals_test}.go`
- `z-nile/go/internal/cmd/spendutil/{ledger,buffer,costrow}.go`
- `z-nile/go/internal/cmd/guardutil/sessionread.go`
- `z-nile/go/internal/trackerfmt/spend.go`
- `z-nile/go/internal/cmd/deliveryutil/derivedspend.go`
- `z-nile/go/internal/cmd/record/record.go`
- `z-nile/go/internal/cmd/spend/spend.go`
- `z-nile/go/internal/live/{types,ops}.go`
- `z-nile/go/internal/livecmd/{opts,appd}.go`
- `z-nile/go/cmd/zn/{commands,commands_test,main,wave_b2}.go`
- `z-nile/app/{index.html,live.js}`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/skills/zz-{rules,stats}/SKILL.md`

### Tried and failed
- `ZN_TEST_POOL=off ./zn check f0446` failed with `signal-jail: signal confinement could not be enforced on macOS` because `/usr/bin/sandbox-exec` is unavailable inside the nested sandbox when the warm pool is disabled.
- Initial `acceptance/stats_measures_and_rework_test.go` and `acceptance/stats_web_and_live_test.go` failed on `[projects.z-nile]` (rejected by `projects.Parse`), `z-nile/bin/git` wrapper on `PATH` with `ZN_DISPATCH` stripped, missing `.trackers/next` in the fixture repo, and `--kind spent` flag instead of positional `spent` on `znlive emit`.

## 2026-12-27, f0446, step

### Decided and why
- Recorded `G8` (`--step build`) in `.trackers/z-nile/issues/active/f0446/guesses.md` for the two minimal fixture adaptations in `acceptance/stats_measures_and_rework_test.go` and `acceptance/stats_web_and_live_test.go` (no invariant or `Overrides:` change; needs final-review `Acceptance audit:` line).
- Confirmed `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"` and `lessons_harvest = "suspended"`, so `mutants.md` is not required for `./zn finish f0446`.
- Verified `bash .trackers/z-nile/issues/active/f0446/check.sh` passes `5/5 criteria passed` (AC1–AC5) while `znlive` is running.

### Done and left
- Done: `G8` recorded and committed; `bash .trackers/z-nile/issues/active/f0446/check.sh` passed `5/5`; `f0446.md` Verification log updated and committed.
- Left:
  1. Ensure the host `znlive` daemon is running (`znlive pool-status --autostart --dir /Users/philipbergen/code/pickman/.cache/live` outside the nested sandbox).
  2. Run `./zn finish f0446`.
  3. Run `./zn trace R0553`, commit `trace.md`, run final adversarial review (`final-review-001.md` with `Acceptance audit:` line for `G8`), and proceed to `./zn done R0553` (after human `./zn approve f0446`, since `G8` changed `guesses.md`).

### Key files
- `.trackers/z-nile/issues/active/f0446/guesses.md` (`G8` recorded)
- `.trackers/z-nile/issues/active/f0446/f0446.md` (Verification log updated with 5/5 pass)
- `/Users/philipbergen/code/pickman/.cache/live/daemon.log` (shows `znlive` exited when `/Users/philipbergen/code/pickman/.cache/bin/znlive` was replaced)

### Tried and failed
- `./zn finish f0446` failed first on `AC1` (`TestReleaseWrapperScript` hit its 2-minute timeout under load: `signal: killed` on `./zn release --help`).
- Second `./zn finish f0446` hit `znlive pool-exec: refused error: context canceled` because another process replaced `/Users/philipbergen/code/pickman/.cache/bin/znlive`, causing `znlive` to exit (`daemon.log`).
- Third `./zn finish f0446` failed with `signal-jail: signal confinement could not be enforced on macOS` because `znlive` was not running and `pool-status --autostart` exits 3 (`outer sandbox prevents autostarting the default daemon`).

## 2026-12-27, f0446, step

### Decided and why
- Fixed all four code findings from `final-review-001.md` (F2, F3, F4, F5) and JC1 in commit `40b614eea2` with zero weakened assertions.
- Escalated F1 (`z-nile/tests/acceptance/f0578/surfaces.test.mjs:103` fails `AC2` with `ReferenceError: money is not defined` after deleting unused `money`/`prng` required by `app-surfaces.node.js:304` `FAIL unused-kit`) because `f0446` declares `Overrides: none` and cannot edit a promoted acceptance spec directly.

### Done and left
- Done:
  - F4 (`z-nile/go/internal/stats/{query,stats_test}.go`): multi-target defect rework split evenly across `Fixes:` targets (exact integer remainders, zero double-counting) and per-slice `qualityStats` in `QueryFacts`; `go test ./internal/stats` PASS.
  - F3 (`z-nile/go/internal/cmd/stats/{collect,stats_test}.go`): single-counted ticket `review_rounds`/`findings`/`guesses`/`send_backs` on first `StepRow` (or metadata `StepRow` when `len(rows) == 0`), passed `sendBacks > 0, fTotal > 0` to `InferReworkKind`, decoded those 4 fields in `readLiveEvents`; `TestCollectAttributesTicketCountsOnce` PASS.
  - F2/JC1 (`z-nile/app/live.js`): implemented all 11 `divide_by` modes, all 29 measures with per-slice quality, `#st-from`/`#st-to` custom range inputs, and `.st-table` slice summary table; `stats-explorer-ui.test.mjs` (4/4), `app-surfaces.node.js`, `app-live.node.js`, and direct Node assertions for `stQuery`/`stView` PASS.
  - F5 (`z-nile/go/internal/cmd/{commit,finish,done,board,sync}`): wired best-effort `cmdstats.RefreshFacts`; `go vet` and `go test` PASS on all 5 packages (`done`'s `TestPRSyncReconcileConcurrentAndFallback` passed on re-run).
  - Wrote `final-refute-001.md`, `R0553.md` `## Open to the human`, and `questions.md` Q1 for F1.
- Left:
  1. Owner ruling on `questions.md` Q1 / F1 (recommended: file narrowing chore to guard `t === "undefined"` in `z-nile/tests/acceptance/f0578/surfaces.test.mjs:103`).
  2. After F1 is resolved, run final review round 2 (checking `40b614eea2` and F1), `./zn finish f0446`, `./zn restack R0553`, update `trace-001.md`, and `./zn done R0553`.

### Key files
- `.trackers/z-nile/rafts/active/R0553/final-refute-001.md`
- `.trackers/z-nile/rafts/active/R0553/R0553.md` (`## Open to the human`)
- `z-nile/go/internal/stats/{query,stats_test}.go`
- `z-nile/go/internal/cmd/stats/{collect,stats_test}.go`
- `z-nile/go/internal/cmd/{commit/commit,finish/finish,done/done,board/board,sync/sync}.go`
- `z-nile/app/live.js`

### Tried and failed
- `z-nile/tests/acceptance/f0578/surfaces.test.mjs` `AC2` fails with `ReferenceError: money is not defined` at line 103 because it calls `through(money, 0)` without checking `t === "undefined"`.
- `go test ./internal/cmd/done` hit one transient timing flake in `TestPRSyncReconcileConcurrentAndFallback` (`maxInFlight=1`), which passed immediately on re-run (`0.136s`).

## 2026-12-27, f0446, step

### Decided and why
- Restacked `R0553/1/f0446` onto `origin/main` (`fd55420c60`, which landed narrowing chore `c0831` / `R0576` resolving F1).
- Resolved all 4 rebase conflicts keeping both sides: `z-nile/app/live.js` (kept `god.outbox-staged`, `god.sidepane-explainer`, `sanitizeSvg` and `god.stats`, `STATS_RULES`, `STATS_CSS`), `z-nile/go/cmd/zn/commands_test.go` and `z-nile/go/internal/cmd/gostatus/gostatus_test.go` (command count `105`, keeping `f0818: backtest` and `f0446: stats`), and `z-nile/skills/zz-rules/SKILL.md` (kept `c0485`'s bare `zn` form plus `zn stats`).
- Classified `stats` in `z-nile/go/cmd/zn/conflicts.go` (read-only unless `--refresh`, `--save`, or `--delete-view` is passed) and updated `conflicts_test.go`.
- Added `z-nile/go/internal/cmd/finish/preserve_approval.go` (introduced on `origin/main` by `d0834`) to `z-nile/tests/tooling/live-cli.watch.txt` so `TestLiveSpecsWatchEveryGoSource` passes.
- Marked F1 resolved in `final-refute-001.md` and `Ruled (user, 2026-12-27)` in `R0553.md`.
- Escalated the `c0485` vs `f0446/check.sh` AC5 catch-22 in `questions.md` Q1 instead of modifying sequestered `f0446/check.sh` or hacking `allowProseRe` prose into `SKILL.md`.

### Done and left
- Done:
  - Rebase onto `fd55420c60` complete with all 4 conflicts resolved and F2–F5 intact.
  - `f0578/surfaces.test.mjs` 3/3 PASS; `app-surfaces`/`app-live`/`app-links` PASS; `stats-explorer-ui.test.mjs` 4/4 PASS.
  - `go test ./cmd/zn ./internal/cmd/gostatus ./internal/stats ./internal/cmd/stats ./internal/web` PASS (after `conflicts.go` fix); `TestLiveSpecsWatchEveryGoSource` PASS (`0.800s`).
  - `f0446/check.sh` passed 4/5 (AC1–AC4 PASS).
- Left:
  1. Owner ruling on `questions.md` Q1: resolve the conflict between `f0446/check.sh` AC5 (`grep -qF "./zn stats" skills/zz-{rules,stats}/SKILL.md`) and `c0485`'s `z-nile/tests/acceptance/c0485/path_zn_test.go` (`TestC0485AC2_BareZnInvocationsAndMirror`, forbids `./zn stats`).
  2. Once Q1 is resolved, change `zz-stats/SKILL.md:32` (and `f0446/check.sh` if authorized), run `./zn finish f0446`, update `trace-001.md`, run final review round 2, confirm harvest, and stage/land `R0553` (after `zn approve f0446` for `G8`).

### Key files
- `z-nile/go/cmd/zn/conflicts.go` and `conflicts_test.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/skills/zz-rules/SKILL.md` (`zn stats`) and `z-nile/skills/zz-stats/SKILL.md` (still has `./zn stats`)
- `.trackers/z-nile/issues/active/f0446/check.sh` (AC5 `grep -qF "./zn stats"`)
- `z-nile/tests/acceptance/c0485/path_zn_test.go` (`TestC0485AC2_BareZnInvocationsAndMirror`)

### Tried and failed
- `./zn finish f0446` failed only on AC5 (`4/5 criteria passed`): `skills/zz-rules/SKILL.md` has `zn stats` (not `./zn stats`), and `TestLiveSpecsWatchEveryGoSource` initially missed `preserve_approval.go` (fixed in `live-cli.watch.txt`).
- `go test -v -count=1 ../tests/acceptance/c0485/path_zn_test.go` fails `TestC0485AC2_BareZnInvocationsAndMirror` on `z-nile/skills/zz-stats/SKILL.md:32 still invokes ./zn`.
- `./zn restack R0553 --continue` completed the rebase cleanly but refused to push because `origin/R0553/1/f0446` (`7a01a95783`) was not an ancestor of the rebased local branch (`9dc9f97c68`).

## 2026-12-28, f0446, step

### Decided and why
- Applied the owner's Option A ruling (`exchange/004-answer.md`): updated `.trackers/z-nile/issues/active/f0446/check.sh` lines 31-32 from `grep -qF "./zn stats"` to `grep -qF "zn stats"` and `z-nile/skills/zz-stats/SKILL.md:32` from `./zn stats` to `zn stats`.
- Ran `GOFLAGS=-p=4 zn finish f0446` to prevent CPU starvation across concurrent `go test` timers; all 120+ Go packages and `GATE PASSED (static)` passed.
- Did not bypass the macOS sandbox jail guard on `preflight c0193-tree`; escalated the host-environment block in `questions.md` Q1.

### Done and left
- Done:
  - Committed the authorized `f0446/check.sh` and `zz-stats/SKILL.md` edits (`zn commit`).
  - `TestC0485AC2_BareZnInvocationsAndMirror` PASS (`0.07s`).
  - `f0446/check.sh` PASS `5/5` (AC1-AC5; cached as `proof-cache: hit item-check f0446 (b2a39f8021ee)`).
  - `zn finish f0446` (`GOFLAGS=-p=4`): `GATE PASSED (static)` (`277.9s`; `types`, `skills`, `hooks`, `agents parity`, `app page`, `gofmt`, `go vet`, all 120+ `go test` packages, `go build znlive/zn`).
  - Restored `acceptance/watch.txt` and `results.txt` left dirty by the failed `preflight c0193-tree` step.
- Left:
  1. Run `GOFLAGS=-p=4 zn finish f0446` outside the nested macOS sandbox so `preflight c0193-tree` (`z-nile/tests/acceptance/c0193/tree.spec.luau`) can execute jailed.
  2. Run final review round 2 (on `final-review`'s model), update `trace-001.md` if needed, run `zn approve f0446` (required because `check.sh` and `guesses.md` changed), and land `R0553`.

### Key files
- `.trackers/z-nile/issues/active/f0446/check.sh` (AC5 `grep -qF "zn stats"`)
- `z-nile/skills/zz-stats/SKILL.md` (line 32 `zn stats`)
- `z-nile/go/internal/cmd/preflight/preflight.go` (`c0193-tree` runs `lune` via `deliveryutil.RunSpecs`)

### Tried and failed
- `zn finish f0446` run 1 failed on AC2/AC3/AC5 due to a transient `znlive` binary replacement restart (`daemon.log`: `pid 57523` restarted cleanly with `can_sandbox: true`).
- `zn finish f0446` run 2 (`f0446/check.sh` 5/5) failed on load flake `TestWriteRightAfterShutdown` (`review3_test.go:168`, passed standalone in `3.20s`).
- `zn finish f0446` runs 3-4 (proof-cache hit on `f0446/check.sh`) failed on load flakes `TestRunNotifierOffRequestPathAndFiltered`, `TestAppPageSwapAndRefusals`, `TestHTTPOffByDefault`, and `TestCommitCASRetryMoveNoopAndBroker` (each passed in the alternate run).
- `GOFLAGS=-p=4 zn finish f0446` passed `GATE PASSED (static)` completely (all 120+ Go packages green), then failed `preflight c0193-tree` because macOS cannot nest `sandbox-exec` inside this agent's outer sandbox (`cannot jail this run (already inside a sandbox, and macOS can't nest them)`).

## 2026-12-28, f0446, step

### Decided and why
- Ran `zn restack R0553` because `zn work next R0553` returned `restack` (`origin/main` had advanced to `c165c94f73` with 8 merge conflicts against `f9c5f770a9`).
- Resolved all 8 conflicts keeping both sides:
  - `z-nile/app/live.js`: kept `god.run-controls`, `god.sidepane-run`, and `god.stats`.
  - `z-nile/go/cmd/zn/commands_test.go` and `z-nile/go/internal/cmd/gostatus/gostatus_test.go`: updated `nativeGoCommands` count to `106` (`c0394: reject` + `f0446: stats`).
  - `z-nile/go/internal/livecmd/appd.go` and `z-nile/go/internal/web/web.go`: kept `QueuePath`, `DispatchDir`, `StatsPath`, and `StatsViewsPath`.
  - `z-nile/go/internal/web/approvals.go` and `z-nile/go/internal/web/approvals_test.go`: kept all routes sorted (including `/api/queue`, `/api/claims/release`, `/api/workers/spawn`, `/api/run/control`, `/api/stats`, `/api/stats/views`).
  - `z-nile/tests/tooling/live-cli.watch.txt`: kept `z-nile/go/internal/cmd/finish/preserve_approval_test.go`.
- Did not bypass `signal-jail` / `sandbox-exec`; escalated the host-environment block in `questions.md` Q1.

### Done and left
- Done:
  - Clean restacked tip committed on local `R0553/1/f0446` at `b595b06cc3` (parent `c165c94f73` `origin/main`), unpushed.
  - Verified `TestNativeGoCommands`, `TestReworkEnvGuards`, `TestWaveB3ApproveEnvGuards`, `gostatus`, `livecmd`, `web`, `TestLiveSpecsWatchEveryGoSource`, `app-surfaces.node.js`, `app-live.node.js`, `f0578/surfaces.test.mjs` (3/3), and `f0446/check.sh` AC4 all PASS.
- Left:
  1. Start host `znlive` daemon (or run outside the nested macOS sandbox) and run `GOFLAGS=-p=4 zn finish f0446` + `zn restack R0553` on the resolved tip `b595b06cc3`.
  2. Update `trace.md` / run final review round 2 (which is due: `zn rounds R0553 --kind final` = round 2 of 2).
  3. Stage `R0553` (owner will run `zn approve f0446`).

### Key files
- `z-nile/app/live.js`
- `z-nile/go/cmd/zn/commands_test.go`
- `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `z-nile/go/internal/livecmd/appd.go`
- `z-nile/go/internal/web/{approvals,approvals_test,web}.go`
- `z-nile/tests/tooling/live-cli.watch.txt`

### Tried and failed
- `zn restack R0553 --continue` completed the rebase cleanly at `b595b06cc3` (unpushed), then failed `f0446/check.sh` 1/5 (AC4 PASS) because `znlive pool-status` is not running (`live daemon not running for /Users/philipbergen/code/pickman/.cache/live`): AC1 hit `znlive pool-exec: refused error: context canceled`, and AC2/AC3/AC5 hit `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals)`.

## 2026-12-28, f0446, step

### Decided and why
- Restacked `R0553/1/f0446` onto `origin/main` (`d2827fac81`) per `exchange/010-answer.md`, resolving all 9 additive conflicts cleanly (keeping `god.sidepane-talk`/`talk` alongside `god.stats`/`stats`, command count `107`, all routes/handler fields, and `live-cli.watch.txt`).
- Fixed two post-rebase issues caught by the affected gate:
  - `z-nile/tests/lib/cachepaths.luau:429`: aligned `BoardPath` spacing with `gofmt`-aligned `z-nile/go/internal/web/web.go` (`00d0e2a918`).
  - `z-nile/app/index.html`: removed leftover `<script data-mock="god.sidepane-talk">` block restored during conflict resolution (`0743b2ce1b`).
- Refreshed `trace-001.md` and `trace-002.md` to restacked finish commit `d241fafa2e0e9eee2119f562311ab608d3f1dfc5` (`zn trace R0553 --check`: `ok: R0553`).
- Did not bypass `signal-jail` / `sandbox-exec`; escalated the host-sandbox block on `zn finish f0446` in `questions.md`.

### Done and left
- Done:
  - `zn restack R0553 --continue`: `f0446 check.sh` `5/5 criteria passed`, pushed.
  - `zn approve --check f0446`: PASS (`0a6c39e9efd88ebc75fdd545d296cfb9a999ed84298fc8fda906aaccde198c64` at `2026-12-28T17:02:16Z` by Phil Bergen).
  - `zn trace R0553 --check`: `ok: R0553`.
  - `GOFLAGS=-p=4 zn done R0553 --stage`: `R0553 check.sh` `3/3 criteria passed` (affected gate, `f0446` acceptance checks, promotion check), stopped only on `f0446 is not finished: zn finish f0446`.
- Left:
  1. Run `GOFLAGS=-p=4 zn finish f0446` outside the nested macOS sandbox (host shell) so `preflight static` can run `go test` with `signal-jail`, then run `zn done R0553 --stage` (or `zn done R0553`) to land.
  2. Note: kernel zone warning printed by `preflight` (`data.kalloc.1024 holds 5821533 elements`, warning at 5M, refuse at 10M) — reboot is recommended soon.

### Key files
- `z-nile/app/index.html` (removed leftover `god.sidepane-talk` mock)
- `z-nile/tests/lib/cachepaths.luau:429` (`BoardPath` spacing)
- `.trackers/z-nile/rafts/active/R0553/trace-001.md`, `trace-002.md` (`Commit: d241fafa2e0e9eee2119f562311ab608d3f1dfc5`)

### Tried and failed
- `GOFLAGS=-p=4 zn done R0553 --stage` run 1 failed `TestCachePaths` (`BoardPath` spacing mismatch in `cachepaths.luau:429`, fixed in `00d0e2a918`).
- `GOFLAGS=-p=4 zn done R0553 --stage` run 2 failed `live-block god.sidepane-talk` in `app-surfaces.node.js` (fixed in `0743b2ce1b`).
- `GOFLAGS=-p=4 zn done R0553 --stage` run 3 hit load flake `TestShutdownCancelsWaits` (`internal/wire/wire_test.go:160`, passed in prior and subsequent runs).
- `GOFLAGS=-p=4 zn done R0553 --stage` run 4 passed `3/3 criteria passed`, stopping only on `f0446 is not finished: zn finish f0446`.
- `GOFLAGS=-p=4 zn finish f0446` hit `proof-cache: hit item-check (4164e2a6477f)` and passed all checks up to `go test (z-nile/go)`, then refused with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
