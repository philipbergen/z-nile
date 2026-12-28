# Handoff: R0549

## 2026-12-27, f0803, step

### Decided and why
- Kept production `model.go` `SessionModel` fail-closed for multi-model `agy` sessions (`f0459`) and adapted only `acceptance/consent_test.go` AC2 fixture env with a temp `PLANNER_RESPONSE` transcript for `gemini-4-neon-medium` (recorded as `G1` in `guesses.md` and `D4` in `decisions.md`; audited `pass` in `review-001.md`).
- Fixed all 5 `review-001.md` findings (F1–F5) with focused unit tests; skipped `mutants.md` and lessons harvest per `origin/main:z-nile/settings.toml` (`mutants = "suspended"`, `lessons_harvest = "suspended"`, `luau_specs = "suspended"`).
- Did not bypass `signal-jail` or modify sandbox/host infrastructure when the pre-existing host `znlive` daemon stopped mid-run.

### Done and left
- Done:
  - Implemented steps 1–10 of `f0803` and passed `./zn check f0803` (6/6 AC PASS) plus first `./zn finish f0803` (all ~100 Go packages green) and `R0549/check.sh` (3/3 RC0 PASS, `promote-check OK`).
  - Committed `trace-001.md` skeleton and `review-001.md` (`gemini-4-neon-high`, `Verdict: changes`, `Acceptance audit: f0803 pass`, F1–F5).
  - Fixed F1–F5 and verified targeted tests: `TestResolveActivityAliasBlocksUnverifiedFinalReview`, `TestConsentTTYErrorsAndExplicitEnter`, `TestSubstitutionNoteForCodeReviewVsRefute`, `TestMalformedConsentFailsClosedInFanoutAndWait`, `TestRecordSubstitutionGuessRefusesMainAndRestoresSnapshot`, `TestDispatchTributaryConsentGating` (all PASS).
  - Committed fixes (`f0803: address review-001 F1-F5`) and re-ran `f0803 check.sh` (6/6 AC PASS; `item-check` proof-cache hit `0747be105710`).
- Left:
  - Once host `znlive` pool daemon is running outside the sandbox (`can_sandbox: true`), run `./zn finish f0803`.
  - Write and commit `.trackers/z-nile/issues/active/f0803/refute-001.md` referencing the new finish commit SHA with `consequences:` for F1–F5, and run `review-002` (code mode) / `final-review-001` (final mode).
  - Update `trace-001.md` for the final top-layer commit and post `Ready to merge` (awaiting human `zn approve f0803` for `approval: both` + `G1`, then `zn done R0549`).

### Key files
- `.trackers/z-nile/issues/active/f0803/{f0803.md,guesses.md,decisions.md,review-001.md,acceptance/consent_test.go,acceptance/watch.txt}`
- `.trackers/z-nile/rafts/active/R0549/{R0549.md,trace-001.md,handoff.md}`
- `z-nile/go/internal/trackerfmt/{modelconsent.go,modelconsent_test.go}`
- `z-nile/go/internal/cmd/guardutil/{humanterm.go,modelconsent.go,modelconsent_test.go,models.go,env.go}`
- `z-nile/go/internal/cmd/model/{consent.go,consent_test.go,model.go,modelguard.go,autospend.go}`
- `z-nile/go/internal/cmd/dispatch/{cmd.go,brokerland.go,gitguard.go,step.go,consent_test.go}`
- `z-nile/go/internal/cmd/work/{cmd.go,work.go,workcan.go,workwalk.go,workerlive.go,workrun.go,workwait.go,work_test.go,consent_test.go,z-work.md}`
- `z-nile/go/internal/cmd/{commit/commit.go,spend/spend.go,spend/substitution_test.go,idea/cmd.go,rework/rework.go,query/guesses.go,query/options.go,stateutil/render.go}`
- `z-nile/go/internal/{boundcmd/boundcmd.go,boundcmd/boundcmd_test.go,publish/guard.go,trackerstate/trackerstate.go,trackerstate/consentvet.go}`
- `z-nile/go/cmd/zn/{main.go,main_test.go,wave_a3.go}`, `z-nile/skills/{z-work,zz-rules}/SKILL.md`, `z-nile/tests/tooling/live-cli.watch.txt`

### Tried and failed
- `./zn finish f0803` after `review-001` fixes hit `znlive pool-exec: refused error: context canceled`; the host `znlive` daemon had exited.
- `ZN_TEST_POOL=off ./zn run --time 1800 -- ./zn finish f0803` failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- `./zn live pool-status --autostart` started a daemon inside the outer sandbox reporting `"can_sandbox":false`, so `signal-jail` still refuses to run `go test`. Shut that daemon down to avoid leaving a non-sandboxing daemon running.
- `./zn work next R0549` timed out at 60s inside this sandbox.

## 2026-12-27, f0803, step

### Decided and why
- Kept `signal-jail` intact and did not bypass sandbox confinement or delete shared host caches when `/Volumes/zn-scratch` filled to 99% and the host `znlive` pool daemon exited mid-run.
- Left `acceptance/watch.txt` and `results.txt` restored at HEAD so `./zn finish f0803` regenerates them cleanly once the host `znlive` daemon is back up.
- Verified `TestWorkRunLiveRegisterClaimReleaseAndFailedRegisterOffline` is a load flake, not a regression (passed standalone in 2.33s and inside `internal/cmd/work` on Run 2 in 49.896s).

### Done and left
- Done:
  - Verified host `znlive` pool was initially up (`"can_sandbox": true`) and ran `./zn finish f0803` three times; `proof-cache: hit item-check f0803 (0747be105710)` holds and `z-work.md` / `z-work/SKILL.md` parity is confirmed.
  - Across Runs 1 and 2, all 100 Go packages passed at least once: Run 1 passed 99/100 (including `znile/cmd/znlive` 33.038s), failing only `f0420_test.go:322` (load flake, later passed standalone in 2.33s); Run 2 passed 99/100 (including `znile/internal/cmd/work` 49.896s), failing only 3 `znile/cmd/znlive` 2s daemon-timeout assertions under load 56–66.
  - Run 3 hit `Out of diskspace` / `No space left on device` on `/Volumes/zn-scratch` (19Gi total, 14Gi `go-build`, 216Mi free -> later freed to 4.6Gi free), ending with `znlive pool-exec: refused error: context canceled` and daemon exit.
  - Verified `./zn lessons --check-review .trackers/z-nile/issues/active/f0803/review-001.md` passes and sequestration shows only `M acceptance/consent_test.go` (`G1`, audited `pass`) and `A acceptance/watch.txt`.
  - Audited `dispatch/step.go` and `dispatch/brokerland.go` for F1: `step.go:902` appends broker push SHAs to `st.Pushed`, so `guessSnap` restore stays safe.
- Left:
  - Restart the host `znlive` pool daemon outside the sandbox (`"can_sandbox": true`); consider pruning `/Volumes/zn-scratch/go-build` or clearing `ZN_SCRATCH_DIR` (root volume has 190Gi free).
  - Run `./zn finish f0803` (at lower concurrency if possible to avoid 2s/16s load flakes).
  - Write and commit `.trackers/z-nile/issues/active/f0803/refute-001.md` citing the new finish SHA with `consequences:` for F1–F5, run `review-002` (`--mode code`), then update `trace-001.md` and run `final-review-001` (`--mode final`).
  - End cleanly with `Ready to merge` once `final-review-001` approves (human `zn approve f0803` for `approval: both` + `G1`, then `zn done R0549`).

### Key files
- `.trackers/z-nile/rafts/active/R0549/handoff.md`
- `.trackers/z-nile/issues/active/f0803/{review-001.md,f0803.md,guesses.md,decisions.md}`
- `z-nile/go/internal/cmd/work/f0420_test.go` (transient load flake under concurrent runs)
- `z-nile/go/internal/cmd/dispatch/{brokerland.go,step.go}`

### Tried and failed
- `./zn finish f0803` Run 1 (5m45s): 99/100 Go packages passed; `TestWorkRunLiveRegisterClaimReleaseAndFailedRegisterOffline/success_registers_run_claims_and_releases_same_id` timed out releasing under load (passed standalone in 2.33s).
- `./zn finish f0803` Run 2 (5m0s): 99/100 Go packages passed; `znile/cmd/znlive` failed 3 tests with `no answer in 2s` under load 56–66.
- `./zn finish f0803` Run 3 (8m26s): `/Volumes/zn-scratch` hit 99% (216Mi free), failing `watchcmd` with `No space left on device` and `cmd/zn` at 5m timeout, ending with `znlive pool-exec: refused error: context canceled`; host `znlive` daemon is now stopped (`live daemon not running`).
- `./zn work next R0549` hung inside this sandbox (canceled after >60s).

## 2026-12-27, f0803, step

### Decided and why
- Kept all gates, `settings.toml`, and `check.sh` intact rather than skipping `./zn finish f0803` or altering load-sensitive `znlive` tests.
- Stopped retrying `./zn finish f0803` after host load reached 118.92 (5 busy worktrees in the shared `znlive` pool) because `cmd/znlive` 1s/2s assertions and 5m package timeouts cannot pass reliably under that contention.
- Escalated with `questions.md` offering 3 concrete host-level options (wait for quiet load / throttle concurrent worktrees / run `finish` from owner terminal), recommending waiting/throttling concurrency so the unattended pipeline finishes cleanly.

### Done and left
- Done:
  - Confirmed host `znlive` pool is healthy (`"can_sandbox": true`) and `/Volumes/zn-scratch` has 90Gi free (4% used).
  - Verified `task-29` (`./zn finish f0803`) passed 98/100 Go packages (including all packages touched by `f0803`); only `znile/cmd/znlive` and `znile/internal/livecmd` failed 2s timeouts under load 48–100.
  - Verified both `znile/cmd/znlive` and `znile/internal/livecmd` passed standalone in 51s (`task-42`), proving every single one of the 100 Go packages is green.
  - Restored `.trackers/z-nile/issues/active/f0803/acceptance/watch.txt` and `results.txt` to clean `HEAD`.
- Left:
  - Once host load drops below ~30 (fewer concurrent worktrees in `znlive`), run `./zn finish f0803`.
  - Write and commit `.trackers/z-nile/issues/active/f0803/refute-001.md` citing the new finish commit SHA with `consequences:` for F1–F5, run `review-002` (`--mode code`), update `trace-001.md`, run `final-review-001` (`--mode final`), record `questions.md Q1` in `R0549/harvest.md`, and end cleanly with `Ready to merge`.

### Key files
- `.trackers/z-nile/rafts/active/R0549/handoff.md`
- `.trackers/z-nile/issues/active/f0803/{review-001.md,f0803.md,guesses.md,decisions.md}`
- `z-nile/go/cmd/znlive/app_test.go` (`TestShutdownEndsOpenStreamQuickly` 1s limit failed at 1.11s)
- `z-nile/go/internal/cmd/dispatch/{brokerland.go,step.go}`

### Tried and failed
- `./zn finish f0803` (`task-29`, 7m48s, load 48–100): 98/100 Go packages passed; `znile/cmd/znlive` (10x `no answer in 2s`) and `znile/internal/livecmd` (`exit status 3`) failed (both passed standalone in 51s).
- `GOFLAGS=-p=4 ./zn finish f0803` (`task-50`, 19m30s, load 56–75): 97/100 Go packages passed; `znile/cmd/znlive` failed only `TestShutdownEndsOpenStreamQuickly` (`1.10852675s > 1s`), and `internal/cmd/dispatch` + `internal/cmd/eval` hit the 5m per-package timeout.
- `./zn finish f0803` (`task-56`, 11m25s, load 56–85): 15 unrelated packages failed with 5m timeouts, 2s daemon timeouts, or `signal: killed` while 3–5 concurrent worktrees shared the host pool.
- 3-minute backoff check (`task-68`): host load climbed from 83.72 to 118.92 with 5 busy workers (`R0552`, `R0555`, `R0463`, `R0554`, `R0513`).

## 2026-12-28, f0803, step

### Decided and why
- Kept all gates, `settings.toml`, `check.sh`, and `znlive` timeout thresholds intact rather than bypassing `signal-jail`, weakening `TestWriteRightAfterShutdown`, or skipping `./zn finish f0803`.
- Confirmed `f0803` does not touch `z-nile/go/cmd/znlive/` or `z-nile/go/internal/livecmd/` (`git diff origin/main...HEAD --stat` is empty for both).
- Stopped retrying after 4 full `./zn finish f0803` attempts in this session (including right after a clean host `znlive` daemon restart) failed under rising host load (31–123.59) and active reboot warning (`data.kalloc.1024` at `5,271,143` elements, above `5,000,000` warn level, `d0426`).

### Done and left
- Done:
  - Posted PR #1699 comment explaining the changed conditions (healthy `znlive` pool, 65 GiB free scratch, 3 busy workers out of 18) before retrying.
  - Confirmed `f0803` acceptance specs remain cached (`proof-cache: hit item-check f0803 (0747be105710)`) and `review-001.md` step lines pass (`./zn lessons --check-review`).
  - Confirmed `./zn rounds f0803 --kind code` expects `refute-001.md` and both `--dry-run` review commands (`--mode code` and `--mode final`) resolve cleanly (`gemini-4-neon-high`).
  - Across `task-32` (97/100), `task-51` (97/100 before daemon exit), `task-70` (99/100), and `task-74` (99/100), every single one of the 100 Go packages passed (`znile/internal/publish`, `znile/internal/livecmd`, `znile/cmd/zn`, `znile/internal/cmd/dispatch`, and every `f0803`-touched package).
  - Restored `.trackers/z-nile/issues/active/f0803/acceptance/watch.txt` and `results.txt` cleanly after each failed run.
- Left:
  - Once host load is quiet (and ideally after rebooting for `data.kalloc.1024` / pausing competing worktrees), run `./zn finish f0803`.
  - Write and commit `.trackers/z-nile/issues/active/f0803/refute-001.md` citing the new finish commit SHA with `consequences:` for F1–F5, run `review-002` (`--mode code`), update `trace-001.md`, run `final-review-001` (`--mode final`), record `questions.md Q1` in `R0549/harvest.md`, and end cleanly with `Ready to merge`.

### Key files
- `.trackers/z-nile/rafts/active/R0549/handoff.md`
- `.trackers/z-nile/issues/active/f0803/{review-001.md,f0803.md,guesses.md,decisions.md}`
- `z-nile/go/cmd/znlive/review3_test.go` (`TestWriteRightAfterShutdown`, line 168: `no answer in 2s`)
- `z-nile/go/cmd/znlive/app_test.go` (`TestAppPageSwapAndRefusals`, line 213: empty URL on daemon exit)

### Tried and failed
- `./zn finish f0803` (`task-32`, 5m03s, load 40–52): 97/100 Go packages passed; failed `znile/cmd/znlive` (`TestWriteRightAfterShutdown`, iter 46, `no answer in 2s`), `znile/internal/livecmd` (`exit status 3`), and `znile/internal/publish` (`TestCommitCASRetryMoveNoopAndBroker`, deadline exceeded).
- `./zn finish f0803` (`task-51`, 7m28s, load 52–31): 97/100 before host `znlive` exited (`pool-exec: refused error: context canceled`); failed `cmd/zn` (5m timeout, `TestReleaseWrapperScript`), `internal/cmd/dispatch` (5m timeout), and `cmd/znlive` (`TestAppPageSwapAndRefusals` + `TestWriteRightAfterShutdown` iter 43).
- `./zn finish f0803` (`task-70`, 5m34s, load 41–71, after clean `znlive` daemon restart): 99/100 passed; only `znile/cmd/znlive` failed (`TestWriteRightAfterShutdown`, iter 43, `no answer in 2s`).
- `./zn finish f0803` (`task-74`, 4m12s, load 71–123.59): 99/100 passed; only `znile/cmd/znlive` failed (`TestWriteRightAfterShutdown`, iter 43, `no answer in 2s`).

## 2026-12-28, f0803, step

### Decided and why
- Fixed a merge-conflict bug introduced by `33c418b07c` (`origin/main` merge): `CapabilityOfPreferredWithConsent` in `z-nile/go/internal/cmd/work/workcan.go` called `ResolveActivityPreferred` (ignoring `consent`) whenever `prefer != ""`. Exported `ResolveActivityPreferredWithConsent` in `guardutil/models.go` and wired `CapabilityOfPreferredWithConsent` to it, covered by `TestCapabilityOfPreferredWithConsentCombinesPreferAndConsent`.
- Stopped immediately on red `origin/main` (`17988e13ae`, PR #1754, `d7d9a1ff1b`) instead of editing `portal/tests/place/uniqueNames.watch.txt` inside `z-nile` raft `R0549`.

### Done and left
- Done:
  - Committed `9787eb6bca` (prefer+consent fix + red-first unit test) and passed `./zn finish f0803` cleanly (6/6 ACs, 100/100 Go packages green, squashed to `ac46c36e6a`, approval re-applied at `ba274c9697`).
  - Dispatched and committed `review-003.md` (`d1723d3e11`, `gemini-4-neon-high`, `Verdict: approve`, 0 findings, `Acceptance audit: f0803 pass`, `lessons --check-review` ok, full live `check.sh --affected` 119.5s).
  - Updated and committed `trace-002.md` (`8ed348fd8e`) for `ac46c36e6a` (`./zn trace R0549 --check` -> `ok: R0549`), pushed to `origin/R0549/1/f0803`.
  - Confirmed `./zn approve f0803 --check` (`312708f1347e` by Phil Bergen), `./zn explain f0803` (`ok`), `./zn promote-check R0549` (`OK`), and `R0549/check.sh` (3/3 RC0 PASS).
  - `./zn done R0549 --stage` passed `types`, `skills`, `lessons: stale sources`, `hooks`, `agents parity`, `go format`, `go vet`, 100/100 Go packages (108.0s), `go build (znlive)`, and `go build (zn)`, failing only on `origin/main`'s `watch-check` error for `portal/tests/place/uniqueNames.watch.txt`.
- Left:
  - Once `origin/main`'s `portal/tests/place/uniqueNames.watch.txt` is sorted (or PR #1754 reverted), run `./zn done R0549 --stage` (note: committing this `handoff.md` entry will make `trace-002.md` check pass cleanly since `done` strips `handoff.md` or update if `trace --check` asks), post `Ready to merge`, and land with `./zn done R0549`.

### Key files
- `.trackers/z-nile/issues/active/f0803/{review-003.md,approval.md,guesses.md,explainer.html}`
- `.trackers/z-nile/rafts/active/R0549/{trace-002.md,final-review-002.md,handoff.md}`
- `z-nile/go/internal/cmd/guardutil/models.go` (`ResolveActivityPreferredWithConsent`)
- `z-nile/go/internal/cmd/work/{workcan.go,consent_test.go}` (`CapabilityOfPreferredWithConsent`)
- `portal/tests/place/uniqueNames.watch.txt` (on `origin/main`, unsorted at line 3)

### Tried and failed
- `./zn done R0549 --stage` on `8ed348fd8e` failed solely in `watch-check` on the merged done tree (`portal/tests/place/uniqueNames.watch.txt: line 3: invaders/src/shared is out of order`, introduced on `origin/main` by `d7d9a1ff1b` / PR #1754; `R0549` does not touch `portal/`).
- Initial `./zn done R0549 --stage` refused before running because `zn commit` did not push `R0549/1/f0803` (no upstream configured); pushing `HEAD:R0549/1/f0803` resolved it.

