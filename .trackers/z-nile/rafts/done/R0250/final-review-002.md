# Review 002: R0250 (final mode)
Inputs: `git diff origin/main...HEAD` at 4d69ededc (layer commit 320d115c8, f0526), after `./zn sync --fetch`; final-review-001.md, final-refute-001.md, and the fix itself as `git diff 9e844126f b0518103b`. Round 2: it checks the answers to round 1 and the lines they touched.

## Answers to round 1
- **F1 (medium): fixed.** I applied the five mutants F1 named, and the three the F5 fix added to `mutants.md`, to a scratch copy of `z-nile/go`. Each one now fails on an assertion in `TestFormatTermModes`, `TestSessionJoin` or `TestTermInputReadsThePendingApproval`. The claim-holder case puts the holder second by id, as asked, and the rule is in the Verification log's deviations.
- **F2 (low): fixed.** `rig.env` in `z-nile/go/cmd/znlive/znlive_test.go:80` clears `ANTIGRAVITY_CONVERSATION_ID`.
- **F3 (low): fixed.** In `repo-fence.spec.luau` the f0526 entries sit above the guard-hooks comment, which is again directly over `EXEMPT_DIRS`. The entries themselves are unchanged, so no guard moved.
- **F4 (low): fixed.** `TermInput.Model` and its read are gone, nothing else used the field, and the deviation is recorded.
- **F5 (low): fixed.** `term` reads `tool_confirmation_pending` as a boolean and shows "waiting", with and without progress, and leaves "blocked" and "done" alone. What agy sends at a real prompt stays open until OC1, and the answer says so.

No finding was refuted, so there is nothing to accept or re-raise.

### F1 [low] The pending-approval rule is not tested for progress with no steps left to count
Where: z-nile/go/internal/livecmd/term.go:76, z-nile/go/internal/livecmd/term_test.go:53-76
Evidence: the mutant `case (in.ToolConfirmationPending || in.AgentState == "idle") && unfinished:` passes every test selected by `Progress|Session|Term|FormatTerm|Antigravity` in `internal/live` and `internal/livecmd`. The recorded rule is "waiting" while an approval is queued, unless the progress says blocked or done. With `znlive progress --session s --status working` and no total, the mutant shows "working" during a pending approval. The only case with both a pending approval and "working" progress has 1 of 2 steps counted.
Critique: the shipped code is right. The hook cannot produce this state, because its "working" always has a step in progress, so only a hand-typed `progress` call reaches it.
Consequences: none; it is one more table row.
Recommendation: if the layer is reopened for another reason, add a `TestFormatTermModes` case with a pending approval, status "working" and no total (expects "waiting"), and its row in `mutants.md`. It is not worth a re-finish by itself.
Erred: zz-execute
Upstream: none

## Code checks
- **Correctness**: `ZN_LUAU_SPECS=run ./zn check f0526` is 4/4, and `z-nile/check.sh --project z-nile --affected` passed. The gate skips most z-nile Luau specs while `origin/main` suspends them, so I also ran `agy-progress.spec.luau` and `repo-fence.spec.luau` by name: 14 passed, both answered from the spec cache. `TestShutdownCancelsWaits`, the flake round 1 saw, did not recur.
- **Sequestration**: the only change is still the added `acceptance/watch.txt`, which `./zn finish` generates. Since round 1 it gained one line, `znlive_test.go`, the file the F2 fix touched. No `check.sh` or acceptance spec changed.
- **Weak tests**: the new cases assert on the rendered line or the returned worker and claim, not on internals. F1 above is the one gap.
- **Design adherence**: the three deviations from round 1's fixes are recorded with reasons, and none drops an outcome.
- **Architecture rules**: `FormatTerm` is still pure; the new field is read at the edge, in `termInput`.
- **Performance**: the fixes add one map read per `term` call.
- **Judged criteria**: none to rule on, see below.
- **Repository safety**: the fixes add no command, process or path. The `repo-fence` change is order only.
- **Everything in the first round**: F1 is in lines the F5 fix added, so round 1 could not have seen it.
- **Lessons**: the harvest has one entry for each of round 1's five findings and the note for the lesson F2 repeated. The raft adds no lesson. The `fixed` answers cite b0518103b, which the re-finish squashed away, but each also names what it changed, as zz-execute/fixed-answers-name-what-they-added asks.
- **Ruling line**: none added.
- **Bounded commands**: the fixes start no process. My mutant run went through `./zn run`.
- **Overrides**: `Overrides: none` still holds; no promoted acceptance spec changed.
- **Mutants**: 61 rows, all recorded killed. I re-ran the 8 new ones and did not re-run the other 53.
- **Comprehension goldfish**: comparing the reviewed state with the re-finished layer, the squash changed only watch files and tracker bookkeeping, so nothing from round 1 was lost.
- **Evidence**: the kills the answers claim are the ones I observed.
- **Code simplification**: nothing further.

## Design check (f0526, normal, no design review)
Round 1 judged the design, and the fixes do not change its scope. No level change is needed.

## Trace
`trace.md` names 320d115c8, the finished layer, and `./zn trace R0250 --check` answers ok. It was already filled at this commit, so I left it as it is; the line references I spot-checked in the Go files, `cachepaths.luau` and `.agents/hooks.json` land on what they cite.

## Judged criteria (final mode)
None: f0526 has no Judged criterion. OC1 is Observed, a person's step after the merge, and has not been run.

Verdict: approve
