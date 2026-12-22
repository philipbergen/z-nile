# Review 002: c0433 (design mode)
Inputs: stage refs/zn/stage/c0433 (base 24eec30637772a6a9946b4d8e34134b608ebea19); .cache/plumbing/c0433/.trackers/z-nile/issues/c0433/{design-review-001.md,design-refute-001.md,c0433.md,check.sh,acceptance/c0433_test.go,guesses.md,harvest.md}; main checkout repo files

Round-1 answers checked: F6 and F7 are cleanly fixed. F1, F2, F3, F4, F5, and F8 leave defects in the changed lines or omit claimed fixes, raised below.

### F1 [high] `TestC0433AC5` calls `zn commit` on a non-raft branch (unsatisfiable on real `zn`) and omits the claimed `spend.d/*.tsv` and `metrics` round-trip checks
Where: `acceptance/c0433_test.go:575-582`; `design-refute-001.md` (F1); `c0433.md` (`## Acceptance criteria` AC5); `check.sh:56`; `z-nile/go/internal/cmd/commit/commit.go:73-79`
Evidence:
1. `TestC0433AC5_ProvenanceAndSpendCarryProfile` runs `zn commit -m "c0010: touch dummy" --issue c0010` in `wt`, which `seedFixtureRepo` creates on branch `work-c0010` with no active raft. Real `zn commit` (`z-nile/go/internal/cmd/commit/commit.go:73-79`) always exits non-zero when `stateutil.CurrentRaft` is nil (`not on an active raft's branch (work-c0010): run it in the raft's worktree (./zn worktree <R-id>)`).
2. Although `c0433.md` AC5, `check.sh:56`, and `design-refute-001.md` F1 all claim `TestC0433AC5` checks `spend.d/*.tsv` from `zn commit`, lines 575–582 only inspect `git log -1 --format=%B` and never check any `spend.d/*.tsv` file, nor do they run `zn metrics` on the fixture to verify that `trackerfmt.ParseSpendTSV` and `statebus.MergeSpendTSV` round-trip the 13-column spend rows.
Critique: As written, AC5 will fail unconditionally against a correct `zn commit` implementation, and deleting the `deliveryutil/recording.go` `spend.d/*.tsv` 13th-column writer would not be caught. E4's synthetic stub masked this because it did not enforce `zn commit`'s active-raft-branch requirement.
Consequences: Running the `zn commit` portion of AC5 in a fixture worktree checked out on an active layer branch (`R0010-1-c0010` with active raft `R0010` and active issue `c0010`, dropping the backlog copy as `TestC0433AC6` already does) exercises the real `commit.go` -> `deliveryutil.RecordAndCommit` path, writes `.trackers/z-nile/issues/active/c0010/spend.d/*.tsv`, and allows verifying both `spend.d/*.tsv` and the commit message non-leak; running `zn metrics --include-active` afterward verifies both `refs/zn/state/spend` and `spend.d/*.tsv` parse cleanly end-to-end.
Recommendation:
- Update `TestC0433AC5_ProvenanceAndSpendCarryProfile` to run `zn record` + `zn commit -m "c0010: touch dummy" --issue c0010` inside a fixture worktree checked out on active layer branch `R0010-1-c0010` (with active `R0010` and `c0010`), and assert: (a) commit message contains neither `profile=` nor `Profile:`, (b) `.trackers/z-nile/issues/active/c0010/spend.d/*.tsv` exists with the 13-column header ending in `work_profile` and last row column 13 == `fast`, and (c) `zn metrics --include-active` exits `0` and lists `fast` under `Cost by work profile`.
- Probe that `zn commit` fixture against the real `zn` binary with `ZN_WORK_PROFILE` unset during prep so the fixture's preconditions are proven against real `commit.go` rather than only a synthetic stub.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F2 [high] `TestC0433AC4` still omits behavioural checks for `merge`, `gate`, and `unapproved_guesses = true`, and its `raft_required = false` check passes vacuously
Where: `acceptance/c0433_test.go:459-534`; `c0433.md` (`## Acceptance criteria` AC4); `check.sh:55`; `design-refute-001.md` (F3); `z-nile/go/internal/cmd/work/workpick.go:490-525`
Evidence:
1. Although `c0433.md` AC4 and `check.sh:55` assert `merge`, `gate`, and `unapproved_guesses`, `TestC0433AC4_WorkerStartupLineAndSettings` has zero assertions exercising `merge` (`who = "human"|"dispatch"|"agent"`, `when`), zero assertions exercising `gate` (`static|affected|full` on `finish`/`done`/`land`), and zero assertions exercising `unapproved_guesses = true` vs `false` on a guessed ticket (lines 527–533 only test `ZN_DISPATCH=1 ZN_WORK_PROFILE=relaxed zn approve c0010` failing, which already fails without any `c0433` code).
2. Lines 519–524 check `!strings.Contains(out, "z-raft") && !strings.Contains(out, "new raft")` on `zn work next stewardship` under `fast` (`raft_required = false`) without asserting that `full` (`raft_required = true`) emits `new raft` on the same fixture. Because `c0011` and `c0012` omit `## Regression guard` (`Overrides: none`), `Mutants: mutants.md`, `check "AC1: ..."` in `check.sh`, and `approval.md`, `deliveryutil.ReadyCheck` sets `ReadyWhy != ""`, so `evalClusterCandidate` (`z-nile/go/internal/cmd/work/workpick.go:490`) returns `Action: "fix"` rather than `"rafting"` (`new raft`) even when `raft_required = true`.
Critique: Three of the five profile choices (`merge`, `gate`, `unapproved_guesses = true`) remain untested by `check.sh`, and the fourth (`raft_required = false`) passes vacuously even if `raft_required` is completely unimplemented.
Consequences: Each behavioural choice needs a strict-vs-relaxed pair on a fixture whose strict baseline is verified against real `zn`:
- `raft_required`: a valid coupled pair (`c0011`, `c0012`) that passes `ReadyCheck` (`Overrides: none`, `Mutants: mutants.md`, valid `check "AC1: ..."` in `check.sh`, and `approval: auto` or matching `approval.md`) where `zn work next stewardship` under `full` (`raft_required = true`) prints `new raft` and under `fast` (`raft_required = false`) prints `ready` (`./zn ready`) and not `new raft`.
- `unapproved_guesses`: a prepared backlog issue carrying `guesses.md` (no `approval.md`) where `zn work next <id>` (or `zn ready <id>`) blocks under `full` (`unapproved_guesses = false`) and unblocks under `relaxed` (`unapproved_guesses = true`), while `ZN_DISPATCH=1 ZN_WORK_PROFILE=relaxed zn approve <id>` still exits non-zero.
- `merge`: an active raft with a finished layer and settled final review (or `review_rounds = 0`) under `ZN_DISPATCH=1` where `zn work next <R-id>` emits `wait` under `fast` (`who = "dispatch"`) and `done` under `relaxed`/`zero` (`who = "agent", when = "green"`).
- `gate`: a fixture with a recording `z-nile/check.sh` stub where `zn land` (or `zn done` / `zn finish`) records `--static` under a `land = "static"` profile and `--full` (or `--affected`) under a `land = "full"` / `"affected"` profile.
Recommendation:
- Fix the `c0011`/`c0012` fixture in `TestC0433AC4` (and probe it with real `zn work next stewardship` under unset `ZN_WORK_PROFILE` during prep) so `ZN_WORK_PROFILE=full` emits `new raft`, and assert both `full` -> `new raft` and `fast` -> `ready` (not `new raft`).
- Add strict-vs-relaxed assertions in `TestC0433AC4` covering `unapproved_guesses` (`false` blocks vs `true` unblocks a ticket with `guesses.md`), `merge` (`dispatch` emits `wait` vs `agent` + `green` emits `done` under `ZN_DISPATCH=1`), and `gate` (a recording `z-nile/check.sh` stub verifying the gate flag passed by `zn land` changes with `gate.land`).
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-test
Upstream: z-design

### F3 [high] `TestC0433AC7` is unsatisfiable against real `zn metrics` (`HistoryDoneDays` date mismatch), and `TestC0433AC6` still lacks the claimed runtime review-stamp check and masks `gh pr create` with `gh pr edit`
Where: `acceptance/c0433_test.go:584-715, 717-783`; `design-refute-001.md` (F2, F5); `z-nile/go/internal/cmd/spendutil/history.go:539-585`; `z-nile/go/internal/cmd/spendutil/rework.go:108-115`
Evidence:
1. **AC7 unsatisfiable date mismatch**: `TestC0433AC7` hardcodes `"created: 2026-11-22"` on `f0002` and `d0003` (`fixes: [f0002]`, line 732), while `seedFixtureRepo` commits `.trackers/z-nile/issues/done/f0002/f0002.md` using the current wall-clock committer date (`>= 2026-12-21`, no `GIT_COMMITTER_DATE`). Real `zn metrics` calls `spendutil.HistoryDoneDays` (`history.go:539`, `git log --format=@@C %cI %H`), giving `doneDay["f0002"]` equal to today's date (`> "2026-11-22"`). `spendutil.ClassifyRework` (`rework.go:108`) requires `day <= d.Created`, so `d0003` is classified `"open"` instead of `"shipped"`, making `fast`'s rework `0.0%` instead of `20.0%` / `50.0%` and causing lines 779–782 to fail unconditionally on real `zn metrics`. AC7 also does not assert that the unprofiled headline `Rework =` section (before `Rework by work profile`) excludes `d0003`/`f0002`.
2. **AC6 missing runtime review-stamp check**: `design-refute-001.md` F5 claims `"strengthened TestC0433AC6 with unset negative check and runtime review-stamp check"`, and `c0433.md` AC6 / `check.sh:57` claim `"filed reviews carry Profile: <name>"`, yet `TestC0433AC6` (`acceptance/c0433_test.go:584-715`) never runs any review-filing command (`zn idea` or `zn dispatch zz-review`) and never asserts `Profile:` on a filed review file — only two `SKILL.md` files and `zn start R0010`.
3. **AC6 fake `gh` masks `pr create` with `pr edit`**: `acceptance/c0433_test.go:686-688` runs `cp "$edit" "$state"` inside `gh pr edit`, and line 699 reads `stateFile` as `createBody`. Thus `fastCreate` actually reads the post-`edit` body, so a broken `PushAndOpenPR` that omits `Profile: fast` on `gh pr create` still passes if `RefreshPRBodies` adds it on `gh pr edit`.
Critique: AC7 cannot pass on a real `zn metrics` implementation, AC6 still allows deleting review-file stamping (`dispatch/step.go:fileReview()` and `idea/cmd.go`) without failing `check.sh`, and AC6 cannot distinguish `pr create` from `pr edit`.
Consequences: Pinning `f0002`'s commit date (`GIT_COMMITTER_DATE=2026-11-20T12:00:00Z` / `GIT_AUTHOR_DATE=2026-11-20T12:00:00Z`) or setting `d0003`'s `created:` to a date after today (`2099-01-01`) guarantees `doneDay["f0002"] <= d0003.Created` on every machine and date. Adding a runtime review-filing case in AC6 exercises `idea/cmd.go` or `dispatch/step.go:fileReview()` for both `fast` and unset, and separating `createFile` from `stateFile` in the `gh` stub verifies `pr create` and `pr edit` independently.
Recommendation:
- In `TestC0433AC7`: set `d0003`'s `created:` to `2099-01-01` (or commit `extra` with `GIT_COMMITTER_DATE=2026-11-20T12:00:00Z` and `GIT_AUTHOR_DATE=2026-11-20T12:00:00Z`) so `ClassifyRework` classifies `d0003` as `shipped`, and assert that the headline `Rework =` section (before `Rework by work profile`) reports `0.0%` by lines and `0.0%` by issues while `Rework by work profile` reports `20.0%` and `50.0%` for `fast`.
- In `TestC0433AC6`: write `gh pr create`'s `--body` to a separate `createFile` never overwritten by `gh pr edit`, and add a runtime review-filing sub-test (e.g., `zn idea` or `zn dispatch zz-review --mode design` with a minimal stub CLI) asserting the filed review file contains `Profile: fast` when `ZN_WORK_PROFILE=fast` and contains no `Profile:` line when unset.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F4 [high] Adding `ZN_WORK_PROFILE` to `fence.luau`'s `STEP_VARS` without updating `testpool/types.go` breaks `TestStrippedSpecVarsMatchFenceLuau`, and omitting `gittest/gittest.go` leaves Go unit tests unisolated
Where: `c0433.md` (`## Design` Wiring #2, `## Touched modules`, `## Producer / Consumer / Lifecycle Matrix`); `z-nile/go/internal/testpool/pool_review_test.go:432-455`; `z-nile/go/internal/testpool/types.go:309-335`; `z-nile/go/internal/gittest/gittest.go:35-48`
Evidence:
1. In response to round-1 F4, `c0433.md` added `"ZN_WORK_PROFILE"` to `fence.STEP_VARS` in `z-nile/tests/lib/fence.luau`.
2. `z-nile/go/internal/testpool/pool_review_test.go:432-455` (`TestStrippedSpecVarsMatchFenceLuau`) parses `fence.STEP_VARS` and `fence.CLI_VARS` from `z-nile/tests/lib/fence.luau` and fails if any listed variable is missing from `strippedSpecVars` in `z-nile/go/internal/testpool/types.go:309-335` (`fence.STEP_VARS names ZN_WORK_PROFILE, which SanitizeSpecEnv does not strip`). Neither `testpool/types.go` nor `gittest/gittest.go` appears in `c0433.md`.
3. `z-nile/go/internal/gittest/gittest.go:35-48` (`isolated`) is the Go test harness's mirror of `STEP_VARS`/`CLI_VARS` (tested by `gittest_test.go:56`). Without `"ZN_WORK_PROFILE"` in `isolated`, running `go test ./...` inside a session with `export ZN_WORK_PROFILE=fast` still leaks `ZN_WORK_PROFILE` into every `gittest.Env(t)` fixture repo.
Critique: Implementing Wiring #2 as written immediately breaks `internal/testpool` in `z-nile/check.sh` and leaves Go unit tests broken inside profiled sessions.
Consequences: Updating all five spec-isolation lists together (`z-nile/lib/ac.sh`, `z-nile/lib/fence.sh`, `z-nile/tests/lib/fence.luau`, `z-nile/go/internal/testpool/types.go`, and `z-nile/go/internal/gittest/gittest.go` plus `gittest_test.go`) keeps `TestStrippedSpecVarsMatchFenceLuau` green and isolates Luau specs, `testpool` workers, `check.sh`, and Go tests uniformly.
Recommendation:
- Add `z-nile/go/internal/testpool/types.go` (`"ZN_WORK_PROFILE": true` under `// fence.STEP_VARS` in `strippedSpecVars`), `z-nile/go/internal/gittest/gittest.go` (`"ZN_WORK_PROFILE"` in `isolated`), and `z-nile/go/internal/gittest/gittest_test.go` (`TestEnvDropsTheStep`) to `Touched modules`, the Producer/Consumer matrix, Wiring #2, and Implementation step 2.
Lesson: zz-rules/exhaustive-lists-name-new-things
Erred: z-design
Upstream: none

### F5 [medium] `check.sh` calls `ensure_zn_bin` inside two subshells (`ac.sh` `check` and `run_ac() (...)`), so it still rebuilds `zn` 8 times and leaks all 8 temp directories
Where: `check.sh:11-51`; `z-nile/lib/ac.sh:120`
Evidence:
1. `z-nile/lib/ac.sh:120` executes every `check` handler inside command substitution `out=$("$@" 2>&1)` (a subshell), and `check.sh:32` defines `run_ac() ( ... )` as a second subshell.
2. Calling `ensure_zn_bin` on line 35 sets `_c0433_bin_dir` and `_c0433_zn_bin` only inside that subshell; the parent shell's variables remain empty `""`. When `ZN_PREBUILT_ZN` is unset, `check.sh` still executes `go build -o ... ./cmd/zn` eight separate times.
3. Line 34 sets `trap '[[ -n $work ]] && rm -rf -- "${work:?}"' EXIT` inside `run_ac`, replacing `cleanup_c0433` in the subshell while the parent shell's `_c0433_bin_dir` stays empty, so every `c0433-zn.XXXXXX` directory (8 compiled `zn` binaries per run) is leaked in `$TMPDIR`.
Critique: The round-1 F8 fix neither avoids the 7 redundant Go builds nor cleans up the temp binary directories it creates.
Consequences: Running `if [[ -z ${AC_LIST:-} ]]; then ensure_zn_bin || exit 1; fi` once at top level in `check.sh` (after `source ac.sh` and before the `check` lines) still does zero work under `AC_LIST=1` and zero work on proof-cache hits (`ac.sh:97` exits `0` before returning to `check.sh`), builds `zn` once per run, passes `$_c0433_zn_bin` into all 8 `run_ac` subshells, and lets `trap cleanup_c0433 EXIT` in the parent shell remove the single `_c0433_bin_dir` cleanly.
Recommendation:
- In `check.sh`, move `if [[ -z ${AC_LIST:-} ]]; then ensure_zn_bin || exit 1; fi` to the top level immediately before the `check "AC1: ..."` lines, and remove `ensure_zn_bin || return 1` from inside `run_ac`.
Erred: z-design
Upstream: none

Verdict: changes
