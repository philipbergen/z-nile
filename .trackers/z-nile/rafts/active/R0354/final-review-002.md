# Review 002: R0354 (final mode)
Inputs: commit a0de5b6b4415c3da1a0b080dd6e239b97e8f1319 (HEAD) / c146f6b56d1de4746e4e0ad8dba19b091b6026ba (round-1 fixes), `.trackers/z-nile/rafts/active/R0354/{final-review-001.md,final-refute-001.md,harvest.md,trace.md}`, `git show c146f6b56d1de4746e4e0ad8dba19b091b6026ba`

### F1 [high] `trace.md` is stale and missing two changed source files after the round-1 fix commit
Where: `.trackers/z-nile/rafts/active/R0354/trace.md:3` and `## Source files`
Evidence: Running `./zn trace R0354 --check` exits 1 with:
- `row Commit, commit: table is stale (commit c146f6b56d1d added to R0354/1/f0600 after trace.md)`
- `row z-nile/go/internal/cmd/work/budget_test.go, file: changed source file missing from table`
- `row z-nile/go/internal/cmd/work/workwalk.go, file: changed source file missing from table`
Commit `c146f6b56d1d` added non-tracker source changes (`z-nile/go/internal/cmd/work/{budget_test.go,work.go,workpick.go,workwalk.go}` and `z-nile/go/internal/modelstep/adapters.go`) after `trace.md` (`374500b34b`) without re-running `./zn finish f0600` and updating `trace.md`.
Critique: Per `zz-review/SKILL.md` (Final mode, step 2), every gap reported by `./zn trace R0354 --check` is a high finding, and `./zn done R0354` refuses to land a raft whose trace check fails. Editing only `trace.md`'s `Commit:` header to `c146f6b56d1d` will not fix it, because `StaleReason` (`z-nile/go/internal/cmd/trace/trace.go:497-520`) requires `Commit:` to match the top layer's finish commit and rejects non-tracker files in any commit after finish.
Consequences: Re-finishing `f0600` (`./zn finish f0600`) folds `c146f6b56d1d` into a new finish commit for layer 1, so `trace.md` must be updated to cite the new finish commit SHA and list `z-nile/go/internal/cmd/work/budget_test.go` and `z-nile/go/internal/cmd/work/workwalk.go` under `## Source files` (both serving `f0600:AC3`).
Recommendation: Run `./zn finish f0600` (and `./zn restack R0354` if needed, per `zz-execute/SKILL.md` Phase 4 step 4), update `.trackers/z-nile/rafts/active/R0354/trace.md` with the new finish commit SHA and the two missing source files (`z-nile/go/internal/cmd/work/budget_test.go` and `z-nile/go/internal/cmd/work/workwalk.go` mapped to `f0600:AC3`), and verify `./zn trace R0354 --check` exits 0 (`ok: R0354`).
Lesson: zz-execute/final-lessons-ride-a-refinish
Erred: zz-execute
Upstream: none

## Round 1 answers checked
- **final-review-001 F1**: Accepted (fixed in `c146f6b56d1d`). `r.BudgetWhy != ""` is now guarded before open-rework returns in `raftReworkPick` (`workpick.go:178`), `forBacklogRaft` (`work.go:495`), and `raftAnswer` (`workwalk.go:348`), while `r.Where == "active"` still returns early before the guard so active rafts drain. `z-nile/go/internal/cmd/work/budget_test.go` (`TestBudgetBlockedBacklogRaftReworkSkippedWhileActiveDrains`) covers named backlog rework refusal, general `work next` / `work queue` skipping, and active-raft drain in the same tributary.
- **final-review-001 F2**: Accepted (fixed in `c146f6b56d1d`). Duplicate `agyTokenUsage` was removed from `z-nile/go/internal/modelstep/adapters.go` and both call sites (`agyStep`, `agyResult`) now call `snakeUsage`.
- **Verification**: `go test -count=1 ./internal/cmd/work ./internal/modelstep` passed; `./zn check f0600` passed 7/7; `z-nile/check.sh --affected` passed (`GATE PASSED (affected)` — `gofmt`, `go vet`, `sigguard`, affected Go tests, 5 un-suspended guard specs 21/21); sequestration diff unchanged since round 1.

## Judged criteria (final mode)
- (none — `f0600.md` declares no Judged criteria)

Verdict: changes
