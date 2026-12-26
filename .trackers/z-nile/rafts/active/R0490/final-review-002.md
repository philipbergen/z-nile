# Review 002: R0490 (final mode)
Inputs: commit `f1692e6ac4541b4e4f6569deee59dfa34a75fd2a` (layer finish commit `5cc740b2dc198dd1ea6a152b1513529b35969743`), `final-review-001.md`, `final-refute-001.md`, `harvest.md`, `trace.md`, `trace-001.md`, `git diff 5cc740b2dc..f1692e6ac4`, `git diff origin/main...HEAD`, `.trackers/z-nile/issues/active/c0316/c0316.md`, `guesses.md`, `acceptance/c0316_test.go`.

Round 1 answers verified:
- F1 (accepted): `noteUpkeepRe` (`^- note (.*):\s*upkeep:\s*([^:]*)$`) in `z-nile/go/internal/cmd/lessons/lessons.go:228,662-669` rejects lesson-like and prose `upkeep:` targets on `- note` entries while preserving notes mentioning `upkeep:` before `: <lesson-id>` or `: one-off:`; covered by unit tests in `z-nile/go/internal/cmd/lessons/lessons_test.go:244-262`.
- F2 (accepted): `stateutil.GuardOptions`'s `ValidateMovedDoc` (`z-nile/go/internal/cmd/stateutil/publish.go:285-287`) enforces `StateOfPath(change.From) == store.StateActive && StateOfPath(change.Path) == store.StateBacklog`, and `TestRaiseGuardStopFieldsAndDirection` (`z-nile/go/internal/cmd/stateutil/raiseguard_test.go:48-129`) covers valid stop 1/2 raise-stops plus all requested refusals.
- F3 (accepted): `harvestProblemForDirs` (`z-nile/go/internal/cmd/deliveryutil/harvest.go:77-81`) derives the hint via `strings.Cut(first, " ")`, and `TestHarvestProblemHints` (`z-nile/go/internal/cmd/deliveryutil/harvest_test.go:1-41`) verifies both finding and escape hints.
- F4 (accepted): `lessons.Load` (and `LoadTree` via `Load`, `z-nile/go/internal/cmd/lessons/lessons.go:1686-1709`) computes `PendingRedesignAt` for backlog items with `item.ApprovalCount > 0 && item.ApprovalErr == ""` before checking `if any` (tested via `c0060` in `lessons_test.go:315-339`), and unused `deliveryutil.PreparedIssueEscapeProblem` is deleted.

Checks run:
- `cd z-nile/go && gofmt -l . && go vet ./... && go run ./cmd/sigguard .`: clean
- `./zn skills --check`, `./zn watch-check`, `./zn reach-check`, `./zn promote-check R0490`: OK
- `ZN_LESSONS_HARVEST=on ./zn lessons --check`: zero problems for `R0490`, `c0316`, or `zz-rules/wait-before-shortening-check`
- `./zn trace R0490 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0490/zz-review-final-R0490-2/trace.md`: `ok: R0490`
- `./zn trace R0490` (skeleton mode): **FAILED** (`c0316 is not finished: zn finish c0316`, exit 1 — see F1 below)
- `ZN_PROOF_CACHE=off ./zn check c0316`: PASS 7/7 criteria (AC1–AC7)
- `./z-nile/check.sh --affected`: GATE PASSED (affected)

Acceptance audit: c0316 pass — acceptance/c0316_test.go: 1-line .gitignore addition (`.worktree/`, `.cache/`, `**/prompt.md`) in `newFixture` covered by build guess G1; preserves all AC1–AC6 assertions, invariants, and Overrides unchanged.

### F1 [high] Post-finish harvest commits (`<raftDir>/harvest.md` and late lesson files) break `guardutil.IsPostFinishPath` and `trackerstate.IsPostFinishPath`, causing `zn trace`, `zn done`, `zn work next`, and `VetBind` to reject the finished layer
Where: `z-nile/go/internal/cmd/guardutil/layergit.go:457-476`, `z-nile/go/internal/trackerstate/bindvet.go:108-145`, and `z-nile/go/internal/cmd/trace/trace.go:121,455-491`
Evidence: Round 1 could not observe this live because `.trackers/z-nile/rafts/active/R0490/harvest.md` was first committed after the finish commit in `f1692e6ac4` (`R0490: address final-review-001 and harvest`) between Round 1 and Round 2. Running `./zn trace R0490` on `HEAD` (`f1692e6ac4`) now exits 1 with `c0316 is not finished: zn finish c0316`. `c0316` updated `trace.isTrackerFileOf` and `trace.isAllowedAfterTrace` (`trace.go:455-491`) to allow `<raftDir>/harvest.md` and `skills/<skill>/lessons/<slug>.md` after `trace.md` is sealed (AC4), but did not update the two sibling post-finish allowlists:
1. `guardutil.IsPostFinishPath` (`layergit.go:465`) omits both `name == "harvest.md"` under `/rafts/active/<raftID>/` and skill lesson files. Because `guardutil.LayerFinishSHA` (`layergit.go:590,616`) checks every post-finish commit path through `IsPostFinishPath`, committing `<raftDir>/harvest.md` or a late-harvest lesson file makes `LayerFinishSHA` and `LayerFinished` return `false`. That breaks `./zn trace <R>` (`trace.go:1449`), `./zn done <R>` (`done.go:648` -> `guardutil.CompleteReason` -> `FinishStamp` -> `LayerFinishSHA`, which refuses with `c0316 is not finished: zn finish c0316` before reaching `trace --check`), `./zn work next` (`workread.go:457`), `./zn approve <R> --land` (`approve/land.go:314`), `stack`, `restack`, `salvage`, and `ready --on`.
2. `trackerstate.IsPostFinishPath` (`bindvet.go:119`) already allows `rel == "harvest.md"` under `/rafts/active/<raftID>/`, but omits skill lesson files (`skills/<skill>/lessons/<slug>.md`), so `VetBind` (`bindvet.go:619,643`) refuses any raft landing whose post-finish harvest commit added a lesson file (`post-finish commit <sha> touches disallowed path <p>`).
Critique: Adding only `name == "harvest.md"` to `guardutil.IsPostFinishPath` would leave late-harvest lesson files broken in both `guardutil.LayerFinishSHA` and `trackerstate.VetBind` (violating AC4's requirement to allow harvesting a final-review finding and its lesson after `trace.md` is sealed). Conversely, copying `trace.go`'s unanchored `(?:^|/)skills/[^/]+/lessons/[^/]+\.md$` into `guardutil` and `bindvet` would unnecessarily allow dot-directories (such as `.claude/skills/...`) or `..` segments in security-sensitive post-finish path checks.
Consequences: Using a strict non-dot relative lesson matcher `^(?:[A-Za-z0-9_-]+/)?skills/[A-Za-z0-9-]+/lessons/[a-z0-9-]+\.md$` across `guardutil.IsPostFinishPath`, `trackerstate.IsPostFinishPath` (after `bindPlainPath`), and `trace.go`'s `lessonFileRe`, together with allowing `name == "harvest.md"` in `guardutil.IsPostFinishPath`'s `/rafts/active/<raftID>/` check, keeps all three post-finish allowlists consistent while still rejecting `.claude/skills/...`, path traversal, `SKILL.md`, `graduated.tsv`, subdirectories under `lessons/`, and non-`.md` files. In `VetBind`, a post-finish lesson file already exists identically in `merge(P1, P2)` and the bind commit, so `JudgeBindDelta` stays unchanged and `done`'s affected gate still runs on the final tree. For `R0490`'s own landing (while `main` still runs pre-`c0316` `zn`), harvesting `final-review-002 F1` before re-running `./zn finish c0316` folds `harvest.md` into the finish commit cleanly, after which `R0490` lands and every future raft gets the fixed post-finish allowlists.
Recommendation:
1. In `z-nile/go/internal/cmd/guardutil/layergit.go`: allow `name == "harvest.md"` in `IsPostFinishPath`'s `/rafts/active/<raftID>/` branch and allow `postLessonRe.MatchString(path)` where `postLessonRe = regexp.MustCompile("^(?:[A-Za-z0-9_-]+/)?skills/[A-Za-z0-9-]+/lessons/[a-z0-9-]+\\.md$")`.
2. In `z-nile/go/internal/trackerstate/bindvet.go`: allow the same `postLessonRe.MatchString(path)` in `IsPostFinishPath` (after `bindPlainPath(path) != ""`).
3. In `z-nile/go/internal/cmd/trace/trace.go`: tighten `lessonFileRe` to the same regex for parity across all three post-finish allowlists.
4. Add unit tests in `z-nile/go/internal/cmd/guardutil/guardutil_test.go` and `z-nile/go/internal/trackerstate/bindvet_test.go` covering accepted `<raftDir>/harvest.md` and `z-nile/skills/<skill>/lessons/<slug>.md` plus rejected wrong-raft `harvest.md`, `.claude/skills/...`, `SKILL.md`, `graduated.tsv`, and nested `lessons/sub/foo.md`, and verify `guardutil.LayerFinishSHA` / `./zn trace` stays green after a post-finish commit touching `<raftDir>/harvest.md` and a lesson file.
Erred: z-design
Upstream: zz-review

## Judged criteria (final mode)
None.

Verdict: changes
