# Trace: R0218

Commit: fd4839388ab0f1381f2ddfc7b88f9e4159b754e1

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0488:P1: When origin/main advances with tracker-only or unrelated-project commits while ./zn done runs, the retry loop re-executes the full verification gate despite the raft's project blast radius being unchanged, exhausting retries and failing to land. |  |  |  |
| c0488:P2: ./zn done runs the multi-minute verification gate before checking whether the raft conflicts with origin/main, and stacked review checks for origin/main merge conflicts during intermediate layer reviews rather than waiting until all layers are finished. |  |  |  |
| c0488:S1: When origin/main advances during ./zn done and the git Merkle tree surface hash covering the raft's project blast radius is unchanged, ./zn done skips re-running the gate, rebuilds the merge commit on origin/main carrying over discarded spend rows, and completes landing. |  |  |  |
| c0488:S2: When origin/main advances with changes inside the raft's project blast radius without conflict, ./zn done runs check.sh --affected against the fork base before landing. |  |  |  |
| c0488:S3: ./zn done executes a read-only git merge conflict check before running the verification gate, and stacked review checks for origin/main merge conflicts only when all layers in the stack are finished. |  |  |  |
| c0488:AC1: `treehash` is invariant to tracker-state metadata (`<root>/issues/`, `<root>/rafts/`, `<root>/tributaries.toml`, `<root>/model-consent.md`, `z-nile/next`, `z-nile/watch-passed`) and invalidates on `architecture.md`, `game-design.md`, `z-nile/compaction.txt`, and symlinks under `.tracker/`. |  |  |  |
| c0488:AC2: `treehash` scopes single games (own home + `arcade` + `pickman/tests/meta/architecture.spec.luau` + `z-nile` + root shared pins), `arcade` (all downstream game/portal homes discovered from `projects.at(rev)`), `z-nile`/unknown/unowned-root-file rafts (`wholeRepo`), fails closed (`nil`) on git/parse/empty error, and uses no `while`/`repeat` loops. |  |  |  |
| c0488:AC3: When `origin/main` advances with tracker-only or unrelated-project commits before or during `./zn done`, `done` runs plain `--affected` when unchanged since `forkBase`, skips re-running the gate on retries (including consecutive skips through Attempt 3), carries Attempt 1's spend row into the single binding commit, and lands with 1 gate run. |  |  |  |
| c0488:AC4: When `origin/main` advances with in-blast-radius code changes (same project, `arcade` downstream dependent, or shared pin), `./zn done` re-runs `z-nile/check.sh --affected --base <forkBase>` and rolls back if it fails; when `origin/main` did not move on push failure, `done` stops on attempt 1. |  |  |  |
| c0488:AC5: When `origin/main` conflicts with the raft's top layer, `./zn done` fails fast with `stack.doneConflict` before invoking `runCheck(raft)` (leaving the raft's `check.sh` unexecuted), while a raft readied `--on` an unlanded base raft still refuses with `"is built on <D>, which has not landed"`. |  |  |  |
| c0488:AC6: `workread.stacked` flags an `origin/main` merge conflict (`./zn work next` asks for `restack`) only once all layers of a main-based raft are finished, while an unfinished stack or `--on` raft still reports its own action and `./zn trace <R> --check` stays green on a conflicting `origin/main`. |  |  |  |
| c0488:AC7: `z-nile/skills/zz-execute/SKILL.md` documents the blast-radius skip and pre-`check.sh` conflict refusal while keeping all prior Phase 5 pinned text intact. |  |  |  |
| c0488:AC8: none |  |  |  |
| c0488:AC9: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/layergit.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/stack.luau |  |
| z-nile/engine/treehash.luau |  |
| z-nile/engine/workread.luau |  |
