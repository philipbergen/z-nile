# Review NNN: R0414 (final mode)
Inputs: HEAD 1bfe6820a (implementation b49fd4b73, the round-1 fixes 2f30611f5 squashed into it) over origin/main 659ad644b (merge base 698018631); `git diff d8c8f66aa HEAD -- z-nile` (round 1's implementation against this one); `git diff origin/main...HEAD`; final-review-001.md, final-refute-001.md; d0587.md Verification log; trace skeleton from `./zn trace R0414`
Prep reference: 9406010313d2dd5464a39df7ec44bb53151c0881
Move commit: 2f880533d409e7d710d617452da028a87d40831c

This is round 2. It checks round 1's answers only. All four fixes are real and broke nothing they touched. I raise one new low finding, in a test the F1 fix added.

## Round 1 answers
- **final-review-001 F1 (accepted, fixed).** `singleSnapshotRefusal` (ready.go:617) and `raftSnapshotRefusal` (ready.go:626) are now named, and `build` (ready.go:246) and `recordRefusal` (ready.go:458) call them. The bodies are exactly the code round 1 reviewed, moved out unchanged. I ran mutants in a scratch copy under `.cache/.tmp` (since removed):
  - Turning off the `snap.Base` relisting (`if false && snap.Base != ""`) makes `TestSingleAndRaftSnapshotRefusalRelistSnapBase` fail. Point (a) holds.
  - Adding a disk `LintCheckItem` refusal on the reissue path makes `TestReadyReissueSkipsCheckPathsLint` fail. Point (c) holds.
  - Point (b)'s raft refusal is pinned. Its done-member half is not: see the new F1 below.
  - The Verification log now says AC3's sequestered spec covers the staged `status prepared` case, as round 1 offered.
  - One gap remains. Deleting the call at ready.go:246 or ready.go:458 still leaves every test green, because no fixture can move origin/main between the early check and the CAS. That is the limit round 1 itself named in its Consequences, where it asked for named helpers as the testable unit. I accept it and do not re-raise it.
- **final-review-001 F2 (accepted, fixed).** The disk lint after `ReadyFactsReason` is gone. The deviation from Design step 4 is recorded with its reason in the Verification log. Every non-reissue raft is still linted inside `MoveOnOrigin`'s CAS callback through `recordRefusal` (ready.go:430-461), and a prepared backlog raft is also linted early (ready.go:462-484). So the removal opens no path to publish. Removing it also dropped the second way of building `memberTargets` from `m.Dir`. `strings` is still used, and vet and gofmt are clean.
- **final-review-001 F3 (accepted, fixed).** `deliveryutil.CheckDesignLint` (checkpaths.go:2271) is the old `checkDesignCheckPaths` body with no change in behaviour:
  - An empty id gives `nil, nil`.
  - A tracker open or `Get` error gives `nil, nil`, as before.
  - A `StagedItem` error is returned, and `wave_a3.go:111` prints it under the same `tracker check-design:` prefix with exit 1.
  - `wave_a3.go:91-96` keeps the `rc`/`cpRC` order.
  - The new imports (`checkdesign`, `cli`, `frontmatter`) add no cycle. `readycheck.go` already imported `checkdesign`, and the package builds.
  - `TestCheckDesignLintRaftMemberUnion` puts c0010 only in `issues:` (its `raft:` is empty) and c0011 only in a `raft:` backlink. A mutant that drops either source loses one expected path and fails. Its done member's check.sh sits in its real `done/` folder, so that skip is tested for real.
- **final-review-001 F4 (accepted, fixed).** `cpTouchedText` (checkpaths.go:1114) is now byte-for-byte the old `cpTouched` body over a string. The three-dot diff shows only the split into `cpTouchedText` plus the `cpTouched` wrapper. The fixture got its leading `\n`.

### F1 [low] The new raft test's "done member is skipped" assertion passes without any done-member skip, because the done member's check.sh is in the wrong folder
Where: z-nile/go/internal/cmd/ready/ready_test.go:202 (fixture key `.trackers/z-nile/issues/c0011/check.sh`), ready_test.go:230 (the assertion), ready.go:629-631 (the skip it claims to prove); final-refute-001.md F1 ("proving ... done members are skipped")
Evidence:
- `doneMember` has `Dir: .trackers/z-nile/issues/done/c0011`, and `snap.Paths` lists `.trackers/z-nile/issues/done/c0011/c0011.md`, so `DocPath` resolves the member to `done/c0011`.
- The fixture's check.sh is at `.trackers/z-nile/issues/c0011/check.sh`. So `read("…/done/c0011/check.sh")` returns `ok=false`, and `LintCheckSnapshot`'s `lintOne` returns with no problems (checkpaths.go:2212-2214).
- `!strings.Contains(err.Error(), "missing-done")` therefore holds whatever the code does with done members. I ran it in a scratch copy: with both done skips removed (the `continue` at ready.go:629-631 and the `m.State != store.StateDone` test at checkpaths.go:2244), `TestSingleAndRaftSnapshotRefusalRelistSnapBase` still passes.
- `TestLintCheckSnapshot` fails on the second mutant, so the behaviour itself is still pinned in `deliveryutil`. The refute line's claim that this ready test proves it is not.
Critique: This is a negative case that can't fail: "not found" passes as "checked and skipped". It is low only because `TestLintCheckSnapshot` already guards the skip in `LintCheckSnapshot`. The tempting fix is to delete the done-member half of the assertion. That would leave the refute's claim standing, untested.
Consequences: Once the fixture key moves to `done/c0011/check.sh`, the case fails if `LintCheckSnapshot`'s skip goes. It still won't fail if only `raftSnapshotRefusal`'s own `continue` goes, because `LintCheckSnapshot` skips done members a second time. That `continue` changes only one thing: a done member's Touched modules no longer exempt paths in the raft's check.sh. That was round 1's behaviour as well. The author can pin it with a case, or leave it unpinned and say so.
Recommendation: In `TestSingleAndRaftSnapshotRefusalRelistSnapBase`, move the fixture key to `.trackers/z-nile/issues/done/c0011/check.sh` so the done member's check.sh is really read. Then check in a scratch copy that removing the skip at checkpaths.go:2244 turns the case red. Correct the refute's wording to what the test proves.
Lesson: zz-test/no-vacuous-pass
Erred: zz-execute
Upstream: none

## Code checks
- **Correctness**:
  - Round 1 judged the whole diff. This round reread every hunk that changed between d8c8f66aa and b49fd4b73, which are the five files above.
  - `go test -count=1 ./internal/cmd/{checkdesign,ready,status,deliveryutil}`: all ok. `go vet` on ready, deliveryutil and cmd/zn, and `gofmt -l`, printed nothing. Both ran through `./zn run`.
  - `./zn check d0587` gave `proof-cache: hit item-check d0587 (d4a0d308522d)`, which agrees with the Verification log's 4/4 at this tree.
  - I ran `z-nile/check.sh --affected` through `./zn run --time 1500`. Like round 1's run, it printed nothing and was stopped at its limit (`bounded: stopped at the wall-clock limit`, rc 124). So this review has no gate result of its own. The gate is the dispatcher's at merge.
  - trace-001.md still cites `ready.go:479` for AC2. After the F2 removal, that line is inside `recordRefusal`'s `snap.Read` closure, not the refusal. This round's trace cites ready.go:458, and `./zn trace R0414 --check` passes on it.
- **Sequestration**: the three-dot diff over `.trackers/**/check.sh` and `.trackers/**/acceptance/**` lists only `A …/d0587/acceptance/watch.txt`, the watch map `./zn finish` writes. check.sh and the acceptance specs are identical to the move commit 2f880533d4. No finding.
- **Weak tests**: F1. The other new cases each have a positive and a negative half that fail on their mutant (above).
- **Design adherence**: F2's removal is the one new deviation, and it is recorded with its reason. F3 moves code the Design placed in `wave_a3.go`, a refactor round 1 asked for, and the log records it.
- **Architecture rules**: standard library only, no new package edge that makes a cycle, and errors are returned. `cmd/zn` is back to dispatching.
- **Performance**: no change from round 1. The raft path makes one fewer disk lint per ready.
- **Judged criteria**: none.
- **Repository safety**:
  - The new tests build their git repositories under `t.TempDir()`, which is `.cache/.tmp` here. Their committer is `@example.invalid`, and `GIT_CONFIG_GLOBAL`/`SYSTEM` point at `/dev/null`.
  - The reissue case pushes only to a bare origin inside its own temp folder. Its `z-nile/lib/fence.sh` is a fixture stub inside that temp repository, not the real fence.
  - `git status` was clean after the runs. There are no signal or kill calls and no guard changes.
- **Everything in the first round**: the lines the fixes touched have been judged in full.
- **Lessons**: `./zn lessons` was searched for vacuous negative cases, fixture paths and refute evidence. F1 repeats zz-test/no-vacuous-pass.
- **ruling line**: none in the diff.
- **Bounded commands**: every probe and mutant run of mine went through `./zn run --time`. The diff starts no unbounded process.
- **Overrides**: `Overrides: none`, which still holds. No promoted spec changed.
- **Mutants**: `[gate] mutants = "suspended"` on origin/main, so there is no `mutants.md` to audit. I ran the mutants listed above by hand.
- **Avoid list**: no entry applies.
- **Taste**: the code is Go only and goes against no line.

## Design (normal ticket, no design review)
Round 1's judgement stands, and nothing in the fixes changes the design's scope. The ticket's `normal` level fits, so I write no Level line.

## Judged criteria (final mode)
- none: the ticket has no Judged criteria.

Verdict: approve
