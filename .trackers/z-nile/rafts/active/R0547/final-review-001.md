# Review 001: R0547 (final mode)
Inputs: `20a684fb12` (`R0547/1/c0256`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0547/R0547.md`, `.trackers/z-nile/issues/active/c0256/{c0256.md,check.sh,guesses.md,decisions.md,harvest.md,acceptance/dispatch_exchange_test.go}`, `z-nile/go/internal/{dispatch,cmd/dispatch,cmd/guardutil,cmd/stateutil,porttest}`, `z-nile/go/cmd/zn/{main.go,wave_d1.go}`, `z-nile/{README.md,skills/z-idea/SKILL.md,skills/zz-rules/SKILL.md}`, `taste.md`, `ZN_PROOF_CACHE=off ./zn check c0256` (10/10 PASS), `./zn trace R0547 --check`.

Acceptance audit: c0256 pass — acceptance/dispatch_exchange_test.go adds one fixture line in TestAC3_RetryAnswersAndSafety (fLink) seeding mode="step"/step="z-design" in state.json (covered by G1 --step build in guesses.md) without weakening the symlink refusal or exchange-forgotten-* preservation assertions.

### F1 [high] `modelStep` never verifies `exchangeRead(st)` after a step finishes without `questions.md`, leaving step tampering undetected
Where: `z-nile/go/internal/cmd/dispatch/step.go:330-375`; `.trackers/z-nile/issues/active/c0256/c0256.md:139-140,247`
Evidence: Design §6 requires "Verify `exchangeRead(st)` after the step ends. Symlink `questions.md`, invalid question (`QuestionRefusal`), or exchange tampering: rename `questions.md` to `questions-refused-N.md`, mark step `failed` with reason, still record spend, save `st`." In `step.go:330-375`, `modelStep` runs `r.start(prompt)`, appends `r.attempts`, runs `adopt()` / `fileReview()`, records spend, and saves `st.Outcome = r.outcome` without calling `r.exchangeRead(st)`. Only when `questions.md` is present does `chain.go:326` or `cmd.go:690` call `d.exchangeAdd`, which calls `exchangeRead(st)`. If a step modifies, adds, or deletes a file inside `$ZN_DISPATCH_DIR/exchange/` and exits 0 without writing `questions.md`, `modelStep` returns `OutcomeOK`, lets `adopt()` / `fileReview()` and subsequent chain steps proceed, and saves `outcome: "ok"`. The unit test promised in `c0256.md:247` ("step-tampering spend recording") is also absent from `z-nile/go/internal/cmd/dispatch/exchange_test.go`.
Critique: Because the step runs as the user's OS user with write access to `.cache/`, post-step seal verification is the guard that prevents a step from rewriting earlier `001-ask.md` / `NNN-answer.md` records or planting fake answers and exiting cleanly. Checking `exchangeRead(st)` only inside `chain.go` would miss `oneStep` and would run after `adopt()` / `fileReview()` already acted on the tampered run.
Consequences: Checking `r.exchangeRead(st)` inside `modelStep` right after `r.start(prompt)` (before `adopt()`, `fileReview()`, and spend recording) stops a tampered step from adopting a capture or filing a review, still records its spend row, and saves `st.Outcome = outcomeFailed` with the tamper error in `st.Detail`. When `questions.md` is also present, `chain.go` / `oneStep` still sets `questions.md` aside as `questions-refused-N.md` and fails the step. For a nested review step (`ZN_DISPATCH_DIR != ""`), `r.st` is the nested step's own state (whose `exchange/` is empty), so checking `r.exchangeRead(st)` does not falsely fail nested runs.
Recommendation: In `z-nile/go/internal/cmd/dispatch/step.go` (`modelStep`), immediately after `r.start(prompt)` returns (when `r.outcome == dispatch.OutcomeOK`), call `if _, _, terr := r.exchangeRead(st); terr != nil` to set `r.outcome = outcomeFailed` and record `terr.Error()` on the last attempt's `Detail` (so `st.Detail` carries the tamper message, `adopt()` and `fileReview()` are skipped, and spend is still recorded). Add a unit test in `z-nile/go/internal/cmd/dispatch/exchange_test.go` where a model step tampers with `001-ask.md` and exits 0 without `questions.md`, asserting `outcome == "failed"`, `detail` names `changed 001-ask.md` and `--forget-exchange`, and the spend row is still recorded.
Lesson: z-design/results-land-on-every-path
Erred: zz-execute
Upstream: none

### F2 [high] Quota fallback loop omits `r.pushedThisAttempt`, allowing a second fallback CLI to run after a non-`z-ticket` fallback pushed
Where: `z-nile/go/internal/cmd/dispatch/step.go:1040-1046` (compare `step.go:911-922,1019`); `.trackers/z-nile/issues/active/c0256/c0256.md:261` (AC8)
Evidence: In `step.go:911-922`, the broker intent hook appends to `st.Pushes` only when `r.step == "z-ticket"`; for every other step (`z-design`, `z-raft`, `z-run`, etc.) it only sets `r.pushedThisAttempt = true`. At `step.go:1019`, the primary quota check guards on `r.pushedThisAttempt || len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile))`. At `step.go:1043`, inside the fallback loop, the guard checks only `len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile))`, omitting `r.pushedThisAttempt`. If a non-`z-ticket` step hits quota on the primary (without pushing), falls back to fallback #1, pushes a commit via the broker, and hits quota on fallback #1, `len(r.st.Pushes) > pushesBefore` is `0 > 0` (false), so the dispatcher invokes fallback #2 in violation of AC8. Neither `TestAC8_QuotaFallbackStopsAfterAction` nor `z-nile/go/internal/cmd/dispatch/exchange_test.go` exercises the "already pushed + quota" branch (only `questions.md` + quota is tested).
Critique: AC8 requires stopping fallback on either a broker push or `questions.md`. Adding `r.pushedThisAttempt` at line 1043 without resetting it at the start of `runOne` would leave stale state across attempts if a future retry path reuses `modelRun`.
Consequences: Resetting `r.pushedThisAttempt = false` at the top of `runOne` and checking `r.pushedThisAttempt || len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile))` in both the primary and fallback quota checks keeps both branches symmetric and prevents duplicate pushes across CLIs.
Recommendation: Reset `r.pushedThisAttempt = false` at the top of `runOne` in `z-nile/go/internal/cmd/dispatch/step.go`, and check `r.pushedThisAttempt || len(r.st.Pushes) > pushesBefore || pathExists(filepath.Join(r.stateDir, questionsFile))` at both `step.go:1019` and `step.go:1043`. Add a unit test in `z-nile/go/internal/cmd/dispatch/exchange_test.go` covering a non-`z-ticket` step that pushes through the broker and returns `quota` (both primary and fallback #1 with fallback #2 configured), asserting no subsequent fallback CLI runs.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: zz-execute
Upstream: z-design

### F3 [high] `modelRun.adopt()` overwrites an existing target issue's `state.json` instead of failing naming `zn dispatch retry new`, and leaks the target lock on `joinAndMoveExchange` error
Where: `z-nile/go/internal/cmd/dispatch/step.go:1405-1450`; `.trackers/z-nile/issues/active/c0256/c0256.md:148-153` (Design §8)
Evidence: Design §8 requires: "On `z-ticket` step end: if target already has `state.json`, fail naming `zn dispatch retry new` (never overwrite target's state)." In `step.go:1410-1450`, `adopt()` acquires `r.lock(newDir)` and proceeds directly to `joinAndMoveExchange`, removes `new/state.json`, copies only 5 fields (`History`, `Pending`, `Merged`, `Pushed`, `Sealed`) from `existing` onto `r.st`, and lets `modelStep` overwrite `newDir/state.json` with `r.st` — clobbering `existing.Step`, `existing.Mode`, `existing.Outcome`, `existing.Detail`, `existing.Worktree`, `existing.Answering`, `existing.Follows`, and `existing.ReviewMode`. In addition, if `joinAndMoveExchange` fails at `step.go:1418-1421`, `adopt()` returns `r.id, ""` without calling `r.unlock(newDir)`.
Critique: When an issue already has dispatch state in `.cache/dispatch/<id>/state.json`, `adopt()` destroys its active step/mode/worktree/answering state instead of refusing and deferring to `zn dispatch retry new` (`finishCapture`), which preserves the target's `state.json` whole.
Consequences: Checking `pathExists(filepath.Join(newDir, stateFile))` right after `r.lock(newDir)` succeeds (before `joinAndMoveExchange` or removing `wasDir/state.json`) and unlocking `newDir` on any early error return leaves both `new/state.json` and `<newID>/state.json` intact so `zn dispatch retry new` can adopt safely.
Recommendation: In `z-nile/go/internal/cmd/dispatch/step.go` (`adopt()`), right after `r.lock(newDir)` succeeds, check `if pathExists(filepath.Join(newDir, stateFile))`, call `r.unlock(newDir)`, call `r.refuse(outcomeFailed, "", "", "", fmt.Sprintf("%s already has dispatch state; run zn dispatch retry new to adopt its exchange without overwriting it", newID))`, and return `r.id, ""`. Also call `r.unlock(newDir)` before returning if `joinAndMoveExchange` returns an error. Add a unit test in `z-nile/go/internal/cmd/dispatch/exchange_test.go` verifying `adopt()` fails naming `zn dispatch retry new` when `<newID>/state.json` exists, leaves `<newID>/state.json` untouched, and releases the target lock.
Lesson: zz-arch/moved-records-join-under-the-owners-lock
Erred: zz-execute
Upstream: none

### F4 [high] Trace commit is stale: commit `20a684fb1227` was added to `R0547/1/c0256` after `./zn finish c0256`
Where: `.trackers/z-nile/issues/active/c0256/results.txt` vs `HEAD` (`20a684fb1227`)
Evidence: `./zn trace R0547 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0547/trace.md` reports `row Commit, commit: table is stale (commit 20a684fb1227 added to R0547/1/c0256 before trace.md)`. `results.txt` was stamped at `3443c55348`, and `20a684fb1227` (`R0547: refresh c0256 explainer contract hash for G1`) was committed afterward without re-running `./zn finish c0256`.
Critique: Per `zz-review` Final mode item 2, a stale trace line naming a commit added after the finish stamp is a high finding; the final review's trace must bind the branch tip.
Consequences: Re-running `./zn finish c0256` after fixing F1–F5 stamps the new HEAD commit in `results.txt` so `zn trace R0547 --check` passes cleanly in round 2.
Recommendation: After committing the fixes for F1–F5, re-run `./zn finish c0256` (outside any `/bin/ps`-restricted sandbox if needed) so `results.txt` is stamped at the final HEAD commit before round 2.
Erred: zz-execute
Upstream: none

### F5 [medium] Duplicated 40-line `questions.md` post-step handler across `chain.go` and `cmd.go`
Where: `z-nile/go/internal/cmd/dispatch/chain.go:291-331` and `z-nile/go/internal/cmd/dispatch/cmd.go:654-695`
Evidence: Both `chain()` and `oneStep()` inline near-identical 40-line blocks to check `pathExists(qPath)`, define `failQuestion`, reject symlinks and `QuestionRefusal`, run `issuesAddedBy` for `z-ticket`, call `d.exchangeAdd(st, "question", qText, ...)`, and emit `"stop: needs the user: ..."`.
Critique: Duplicating the post-step question validation and recording logic makes the two entry points prone to drifting whenever a guard or refusal message changes.
Consequences: Extracting one helper `(d *dispatcher) handleStepQuestions(st *State, step, id string, pushesBefore int, nested bool) (int, bool, error)` keeps `chain()` and `oneStep()` in lockstep and removes ~40 lines of duplication.
Recommendation: Extract the shared `questions.md` post-step block into one helper method in `z-nile/go/internal/cmd/dispatch/exchange.go` and call it from both `chain.go` and `cmd.go`.
Erred: zz-execute
Upstream: none

### F6 [low] Undocumented `withLauncher` change in `z-nile/go/cmd/zn/main.go` leaves its doc comment stale
Where: `z-nile/go/cmd/zn/main.go:595-618`
Evidence: `main.go:614` widens `withLauncher` from `args[0] == "work"` to `args[0] == "work" || (args[0] == "dispatch" && len(args) > 1 && args[1] == "zz-review")` so nested `dispatch zz-review` invoked via the main checkout's `zn` shim from a worktree resolves `d.launcherTop` to that worktree. This change is not noted in `c0256.md` Design and leaves the comment on `main.go:598` saying "except that `work` started in another worktree of the same repository runs in that worktree".
Critique: Stale comments on launcher trust boundaries mislead future readers of `main.go`.
Consequences: Updating the comment on `main.go:598` keeps the launcher contract accurate.
Recommendation: Update the doc comment above `withLauncher` in `z-nile/go/cmd/zn/main.go:598` to mention `dispatch zz-review` alongside `work`.
Erred: zz-execute
Upstream: none

## Code mode checks summary
- **Correctness**: `ZN_PROOF_CACHE=off ./zn check c0256` passed 10/10; F1, F2, F3 identify real correctness/guard gaps not caught by AC1–AC10.
- **Sequestration**: 1-line `M` fixture adaptation in `acceptance/dispatch_exchange_test.go` audited above (`Acceptance audit: c0256 pass`); `acceptance/watch.txt` added by `zn finish`. No edits to `check.sh` or `Overrides:`.
- **Weak tests**: F1 (missing step-tampering spend test promised in Test plan) and F2 (AC8 "already pushed + quota" branch untested).
- **Design adherence**: F1 (Design §6), F3 (Design §8), F6 (undocumented `withLauncher` change). `createdIssueRe` in `exchange.go:19` uses `^[^/]+(?:/[^/]+)*/issues/...` rather than Design's single-segment `^[^/]+/issues/...` to match `.trackers/<project>/issues/...` while still excluding `active/` and `done/` — sound adaptation.
- **Architecture rules**: Pure `internal/dispatch/exchange.go` with zero I/O; adapter in `internal/cmd/dispatch/exchange.go`; stdlib-only Go; `gofmt`/`go vet` clean.
- **Performance**: O(n log n) over at most 999 small files; no per-frame or hot-loop allocations.
- **Repository safety**: All acceptance and unit tests run in `t.TempDir()` with `GIT_CONFIG_NOSYSTEM=1`, `@example.invalid`, `ZN_LIVE=off`, `pickman_signal_jail`; no guards weakened; no signal/kill calls added.
- **Overrides**: `c0256.md` names `z-nile/tests/acceptance/c0594/`; diff updates only the 3 `c0594` golden files and their 3 `internal/porttest/testdata/port/` mirrors.
- **Bounded commands / Ruling lines / Avoid list / Taste / Mutants**: No unbounded commands or ruling lines; no Avoid list or `taste.md` violations; `mutants = "suspended"` on `origin/main:z-nile/settings.toml`.
- **Unreviewed normal design (`c0256`)**: Scope matches `./zn capture c0256` + quoted `"Widen c0256"` ruling; `./zn explain c0256` passes; Producer/Consumer/Lifecycle matrix complete; no `Level:` raise needed (defects are implementation fixes within normal scope).

## Judged criteria (final mode)
- None (c0256 has no Judged criteria).

Verdict: changes
