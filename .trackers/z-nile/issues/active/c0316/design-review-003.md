# Review 003: c0316 (design mode)
Inputs: stage `.cache/plumbing/c0316` (base `24eec30637772a6a9946b4d8e34134b608ebea19`, ref `refs/zn/stage/c0316`): `c0316.md`, `check.sh`, `acceptance/c0316_test.go`, `harvest.md`, `design-review-002.md`, `design-refute-002.md`, `design-refute-001.md`; `./zn check c0316` (against real `zn`); `z-nile/go/internal/cmd/{lessons,query,status,stagegate,done,trace,deliveryutil,work,land,stateutil,cli,ready}/`, `z-nile/go/internal/publish/guard.go`, `z-nile/go/internal/trackerfmt/{contract.go,approval.go}`.

## Round 2 answers
Accepted:
- F2 (`publish/guard.go` and `stateutil/publish.go` added and narrowly scoped to `active -> backlog` raft moves; `git fetch --quiet --prune origin` before `guardutil.LayersOf`; fail-closed `stops:` parse; `check.sh` AC7 includes `./internal/publish` and `./internal/cmd/stateutil`).
- F3 (`--escapes` registered in `cli.defaultBoolFlags`, `lessons.Run`, and help/usage lines; `AC3` pins 0, 1, and 2 positional IDs).
- F4 (`z-nile/skills/z-work/SKILL.md` added and pinned byte-for-byte against `z-work.md`; `./internal/cmd/work` added to `check.sh` AC7; `IsDesignFile` corrected in Design section 3 and E2).
- F6 (`deliveryutil.HarvestOn`, `ReadyRaft.HarvestOn`, and `work/hot.go` wired in parity with `workread.Collect` and `ReadyFactsReason`).

Re-raised or new defects in the Round 2 changes:
- F5: two concrete sequestered-fixture failures introduced in the expanded `TestC0316AC4_GatesAndTrace` (below: F1, F2).
- F1: `PendingRedesign` is not scoped to `backlog` items or `query.PartsOf`, and `AC2`/`AC4` still omit the unchanged-approved-contract cases (below: F3).

### F1 [high] `TestC0316AC4_GatesAndTrace`'s `R0022` `done`/`trace --check` fixture fails unconditionally against real `zn trace --check`
Where: `acceptance/c0316_test.go:605-644` (`TestC0316AC4_GatesAndTrace`); `c0316.md` Unknowns & experiments E1; `design-refute-002.md` F5; `z-nile/go/internal/cmd/trace/trace.go:127,318-383,473-475,630-637,756-768,885-905`; `z-nile/go/internal/cmd/lessons/lessons.go:1264`.
Evidence: Because `TestC0316AC4_GatesAndTrace` currently aborts at its first assertion (line 516), real `zn` never executed lines 605-644 during `E1`. Against real `z-nile/go/internal/cmd/trace/trace.go`, `f.znDir(rWT, "trace", "R0022", "--check")` (line 641) fails unconditionally even with a correct `c0316` implementation for five separate fixture defects:
1. Line 617 commits `"c0022: finish Traced"`, whereas `trace.go:473-475` requires `fmt.Sprintf("%s: %s", issue.ID, layer.Title)` = `"c0022: Traced"` (matching `title: Traced` at line 608), failing `c0022 is not finished (expected "c0022: Traced", got "c0022: finish Traced")`.
2. Line 620 writes `Finish commit: <sha>`, whereas `trace.go:127` (`hdrCommitRe = ^Commit:\s*(\S+)`) requires `Commit: <sha>`, failing `table is stale (missing Commit: header)`.
3. Line 620 omits the `## Claims` heading; `trace.go:630-637` (`ParseTable`) ignores all claim rows until `## Claims`.
4. Line 620 includes only `c0022:AC1`, omitting `c0022:P1` and `c0022:S1` which `trace.go:318-383` (`DeriveClaims`) derives from `c0022.md`'s `## Problem` (`p`) and `## Solution` (`s`).
5. Line 620 cites bare `c0022.md:10` and `check.sh:2` instead of repo-relative paths `.trackers/z-nile/issues/active/c0022/c0022.md:<line>` and `.trackers/z-nile/issues/active/c0022/check.sh:2` required by `trace.go:756-768,885-905`.
In addition, lines 636-638 file the late lesson as `zz-rules/late-harvest-lesson` while `harvest.md` attributes it to `(erred zz-execute)`, which violates `lessons.go:1264` (lesson skill must match `erred` or `upstream`).
Critique: `acceptance/c0316_test.go` is sequestered and cannot be edited during execution (`zz-test`, Sequestered). Leaving five broken assertions in the `R0022` fixture guarantees `AC4` fails against a correct implementation and blocks execution. Checking only that `TestC0316AC4_GatesAndTrace` fails at line 516 against real `zn` does not validate lines 517-644.
Consequences: Fixing `R0022`'s commit subject, `trace.md` format/claims/paths, and lesson skill makes `trace R0022 --check` pass on real `zn` *before* the late harvest commit and fail *strictly* on `commit <sha> added to R0022/1/c0022 after trace.md` *after* committing `harvest.md` + lesson file, proving the sequestered fixture works end-to-end.
Recommendation: Fix `acceptance/c0316_test.go:615-643`:
1. Commit the finished layer with message `"c0022: Traced"` (matching `title: Traced`).
2. Write `trace.md` with `Commit: <finishSHA>`, a `## Claims` heading, all three derived claims (`c0022:P1`, `c0022:S1`, `c0022:AC1`), and repo-relative `file:line` references (`.trackers/z-nile/issues/active/c0022/c0022.md:<line>`, `.trackers/z-nile/issues/active/c0022/check.sh:2`, `a.txt:1`), and assert `trace R0022 --check` passes right after committing `final-review-001.md` (before the late harvest commit) so the trace baseline itself is verified.
3. File the late lesson under `zz-execute/late-harvest-lesson` to match `(erred zz-execute)`.
4. Verify against the real `zn` binary (recording the result in `E1`) that the `R0022` sub-scenario passes `trace R0022 --check` before the late harvest commit and fails strictly on `after trace.md` after committing `harvest.md` and the lesson file.
Erred: z-design
Upstream: none

### F2 [high] `TestC0316AC4_GatesAndTrace` tests `harvest.md`, `approval.md`, and `redesign 2` on a defect missing `reworks:`, contradicting `c0316.md`'s check order
Where: `acceptance/c0316_test.go:510-553` (`TestC0316AC4_GatesAndTrace`); `c0316.md` Design section 3 (`./zn status <id> prepared`).
Evidence:
1. `c0316.md` Design section 3 specifies the check order for `./zn status <id> prepared` (and `stagegate`) as:
   - First: if `type == "defect"` and `reworks` is empty, refuse with `<id>: a defect issue needs reworks: ...`.
   - Second: `deliveryutil.HarvestProblem(local, []string{id})` (unparseable `harvest.md`, unparseable `approval.md`, uncovered findings/escapes).
   - Third: if `approval.md` exists and contract hash differs, require `- escape redesign <ApprovalCount+1> ...`.
2. In `acceptance/c0316_test.go:510-553`, `d0020` has `type: defect` and **no `reworks:` line** during lines 513-548 (it does not add `reworks: untracked` until line 551). Yet lines 514-518 assert `status d0020 prepared` refuses with `"harvest.md"`, lines 521-528 assert `"approval.md"`, and lines 530-539 assert `"redesign 2"`, before lines 541-548 test `"reworks:"`.
An executor following `c0316.md`'s exact check order fails lines 518, 528, and 539 with the missing-`reworks:` refusal instead of `"harvest.md"`, `"approval.md"`, and `"redesign 2"`.
Critique: Because `acceptance/c0316_test.go` is sequestered, a check-order contradiction between the Design and the acceptance test traps the executor in an unnecessary failure and forces an undocumented ordering workaround.
Consequences: Ordering the `d0020` checks in `TestC0316AC4_GatesAndTrace` to verify missing `reworks:` first, then add `reworks: untracked` (and cover `rework 1` while testing `redesign 2`, or test `harvest.md`/`approval.md`/`redesign 2` after `reworks:` is set) makes every assertion independent of check order between missing `reworks:` and `HarvestProblem`, and aligns the Design and sequestered test.
Recommendation: Reorder `acceptance/c0316_test.go:510-565` so `TestC0316AC4_GatesAndTrace`:
1. Tests missing `reworks:` on `d0020` first (with clean/absent `harvest.md` and `approval.md`), asserting `"reworks:"`.
2. Adds `reworks: untracked` to `d0020.md` before testing unparseable `harvest.md` (`"harvest.md"`), unparseable `approval.md` (`"approval.md"`), pending changed-contract `redesign 2` (with `- escape rework 1` already harvested so `"redesign 2"` is the sole missing escape), unharvested `design-review-001 F1`, and unharvested `rework 1`.
3. State the exact check precedence explicitly in `c0316.md` Design section 3 (`defect` missing `reworks:` -> `HarvestProblem` fail-closed parse errors -> uncovered findings/escapes -> pending `redesign`, or fail-closed parse errors first) so `status.go`, `stagegate.go`, and `AC4` agree unambiguously.
Erred: z-design
Upstream: none

### F3 [high] `PendingRedesign` is unscoped across `done/` items (misaccepting `c0011`'s `redesign 3`), omits `query.PartsOf`, and `AC2`/`AC4` still lack unchanged-contract cases
Where: `c0316.md` Design section 2 (`Load` and `LoadTree`, rule 11); `acceptance/c0316_test.go:382-432` (`TestC0316AC2_EscapeEntriesAndCheck`), `530-548` (`TestC0316AC4_GatesAndTrace`); `design-refute-002.md` F1; `z-nile/go/internal/cmd/query/approval.go:24-46`.
Evidence:
1. `c0316.md` Design section 2 says `Load` and `LoadTree` compute `PendingRedesign` (`ApprovalCount+1` when `approval.md` parses and the current contract hash differs from the last row's hash via `query.BuildContract`/`query.HashContract`, else `0`), without restricting `PendingRedesign` to `item.State == "backlog"` and without naming `query.PartsOf` (which includes `check.sh`, `acceptance/*.spec.luau`, and `guesses.md`).
   - In `TestC0316AC2_EscapeEntriesAndCheck` (`acceptance/c0316_test.go:383-394`), `c0011` is in `issues/done/c0011/` with a 2-row `approval.md` holding dummy hash `hA` (`aaaa...`), whereas `c0011.md` hashes to a real SHA-256 `!= hA`. Computing `PendingRedesign` on `done/` items sets `c0011.PendingRedesign = 3`, causing `lessons.Check` to accept `c0011`'s invalid `- escape redesign 3` entry (masked at line 425 because `requireContains(..., "redesign 3")` matches `c0012`'s `redesign 3` instead).
   - On real repository items, omitting `State == "backlog"` or omitting `query.PartsOf`'s `check.sh`/`acceptance/*.spec.luau`/`guesses.md` computes a mismatched hash against every approved item that carries a `check.sh` or acceptance spec, falsely setting `PendingRedesign` on unchanged approved tickets and on `done/` items whose specs were promoted out of `acceptance/`.
2. Round 2 F1 explicitly required cases verifying that an unchanged approved contract refuses `redesign <rows+1>` and a changed approved contract accepts `redesign <rows+1>` in both `status prepared` and `lessons --check`. Neither case was added:
   - `AC2` (`acceptance/c0316_test.go:396-405`) tests only a changed backlog contract (`c0012`), with no unchanged approved backlog item asserting `lessons --check` refuses `redesign 2`. An implementation that unconditionally sets `PendingRedesign = ApprovalCount + 1` whenever `approval.md` exists (ignoring contract hashes) passes both `AC2` and `AC4`.
   - `AC4` (`acceptance/c0316_test.go:530-544`) tests `status prepared` refusing when `redesign 2` is missing on `d0020`, then deletes `approval.md` without testing `status prepared` accepting a changed approved contract once `- escape redesign 2` is harvested or passing an unchanged approved contract without a `redesign` entry.
Critique: Leaving `PendingRedesign` unscoped to `backlog` and disconnected from `query.PartsOf` misclassifies real approved tickets and `done/` items, while omitting the unchanged-contract test lets a hash-ignoring implementation pass `AC2` and `AC4`.
Consequences: Restricting `PendingRedesign` to `item.State == "backlog"` and computing the hash via `query.PartsOf(id, folderFiles, nil)` + `query.HashContract` matches `approve` and `readycheck.go` exactly and works identically in `stagegate.lessonsAdded`'s exported tree (where a backlog item's `check.sh`, `acceptance/*.spec.luau`, and `guesses.md` live inside its folder).
Recommendation:
1. In `c0316.md` Design section 2 (`Load`/`LoadTree`, rule 11) and section 3 (`status prepared`/`stagegate`), specify that `PendingRedesign` is computed only when `item.State == "backlog"` (always `0` for `active`, `done`, and `retired`), using `query.PartsOf(id, folderFiles, nil)` + `query.HashContract` (leaving `PendingRedesign = 0` on `PartsOf` error in `lessons.Load`, while `status prepared`/`stagegate` fail closed on contract-build errors).
2. In `acceptance/c0316_test.go` `TestC0316AC2_EscapeEntriesAndCheck`:
   - Add a backlog item `c0013` whose `approval.md` carries the exact real hash of its unchanged contract (using `trackerfmt.BuildContract`/`HashContract`/`PartHashes` or the canonical contract hash) plus `- escape redesign 2`, and assert `lessons --check` reports a problem on `c0013/harvest.md` for `redesign 2`.
   - Assert `c0011/harvest.md` specifically reports `redesign 3` (in addition to `c0012/harvest.md`), proving `done/` items never receive `PendingRedesign`.
3. In `acceptance/c0316_test.go` `TestC0316AC4_GatesAndTrace`: verify `status prepared` passes on a changed approved contract once `- escape redesign 2` is harvested and passes on an unchanged approved contract without requiring a `redesign` entry.
Erred: z-design
Upstream: none

Verdict: changes
