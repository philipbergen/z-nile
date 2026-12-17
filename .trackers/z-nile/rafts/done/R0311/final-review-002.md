# Review 002: R0311 (final mode)
Inputs: HEAD `c5f09278f` (re-finished layer commit `7a115bd42`, `origin/main` `aa1430261` after `./zn sync --fetch`); `final-review-001.md`, `final-refute-001.md`, `trace.md`, `harvest.md`; `git diff 9f761752c HEAD` (what changed since the head round 1 reviewed: 23 files) and `git diff origin/main...HEAD`; `f0612.md`, `guesses.md`, its `check.sh` and the five sequestered specs. Reviewer model `claude-fable-5-2`; the builder's model is in no spend row (`./zn model final-review --for R0311` reports it as a guess), so same-model is not reported.

This is round 2. It checks the seven answers of `final-refute-001.md` and the lines they touched. It raises no new finding.

What I ran on this stack:
- `./zn check f0612`: 5/5 criteria passed.
- `bash z-nile/check.sh --affected`: `GATE PASSED (affected)`, stylua and selene clean, 50 passed, 0 failed over 7 spec files.
- `./zn promote-check R0311`: `promote-check OK`.
- `./zn trace R0311 --check`: `ok: R0311`, no stale line.
- `ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/models-dispatch.spec.luau`: 23 passed, 0 failed (the gate also runs this file).
- `go test -count=1 ./internal/cmd/dispatch/ ./internal/cmd/idea/ ./internal/trackerstate/ ./internal/cmd/guardutil/`: all four `ok`.
- The Regression guard's specs that the round 2 edits can reach and the gate skips as suspended (`c0117/docs`, `c0492/docs-wording`, `d0518/watch-passed-tripwire`, `d0537/pr-merged-fallback`, `tooling/models-pin`): 23 passed, 0 failed over 5 files.
- The shipped verifiers over every bind on `origin/main` `2a1890839`, and four mutants: see F1, F2 and F5 below. Every probe ran through `./zn run --time`; the mutants and the Go probe were build overlays under `.cache`, so nothing was written to the tree.

## Answers to final-review-001
- F1 (high, the verifier rejected valid multi-issue binds): accepted, the fix is real. `bindvet.luau:564-601` and `bindvet.go:519-555` no longer compare the subject with `issues:`; the list of `P1` is a floor, every subject id's `P2` document must name the raft, and an id outside the floor must be `emergent: true`. I re-ran both shipped ports myself over the 133 binds (the list equals `git log 2a1890839`'s, and no bind landed on `main` since), git reading the bare clone under `.cache/corpus-check`: Luau 131 accepted and 2 rejected, Go 131 accepted and 2 rejected, the same verdict on every commit. All 11 multi-issue binds are accepted, the four round 1 named among them (`8cb01ba70`, `f1092e0bc`, `18343fd39`, `c281e6561`). The two rejects are the edges E2 now lists, with the reasons it gives (`48249ea34` promoted blob under a nested `acceptance/`; `4ec2b73b6` raft root not registered in `P1`). The new rule has a failing case: with the `raft:` comparison disabled in a Go overlay, `TestVetMainBindMultiOrderAndEmergent` fails at `guard_test.go:431` ("member naming another raft: "", want "is not tracker state""); the Luau case asserts the reason text "does not name raft R0095", which only that check produces. Rule 2.2(3) at `f0612.md:84` says what the code does.
- F2 (high, no case pushed a bind through the closed boundary): accepted. Both new cases first prove the commit is verifier-valid and then push it. Go `TestBrokerRefusesValidBindCommit` fails when the broker is opened to binds (overlay passing `VetBindCommit` as the broker's `pass`: "brokerPush accepted a valid bind commit: pushed"), so it guards the boundary. The Luau case's step 5 asserts that `HEAD` is the bind before the wrapper's `git push origin HEAD:main`, then expects the refusal, the words `not tracker state` and an unchanged fixture `main`. `wrap.luau` and `broker.luau` are still not in the diff.
- F3 (medium, agent's light model and same-model reviews): accepted as answered. The value stays as the sequestered `check.sh:14` pins it, and guess G7 puts the fact and the two other choices before the owner: `./zn approve f0612 --check` says the ticket has no approval yet, and `./zn guesses f0612` lists G7, so the choice of round 1's options stays the owner's and is made at the approval. I resolved both tables by hand: on `origin/main` agent's `code` and `final-review` are both `grok-4.7` at easy and differ at normal; on this stack they differ at easy and are both `gemini-4-neon` at normal, and `raft` with `raft-review` is the same. One thing G7's "one same-model level" leaves out, which this stack does not change: agent's `design` and `design-review` at normal are both `heavy`, `gemini-4-neon`, on `origin/main` and here alike.
- F4 (medium, duplicated readers): accepted. `bindvet.luau` has no reader of its own left (`store.frontOf` and `store.idList` at `:564` and `:595`, `trackerstate.plain` at `:44`); Go `bindPlainPath` calls `trackerstate.NotPlain` and keeps only the configuration names. An empty path is still refused in both ports (one empty component). The corpus run above was made on these readers.
- F5 (medium, two titles claimed more than the cases covered): accepted. `TestDispatchQuotaFallback` now drives `stalled` and `stopped` primaries; with a step that treats them as quota (overlay) it fails ("stalled triggered fallback: tried=[agy claude], want [agy]"). `TestIdeaChallengeFallbackPrefersNonSameModel` fails with the partition in `FallbackSpecs` disabled, as the refute says. The sequestered specs are unchanged.
- F6 (low, Known limits): accepted. The sentence is in the tripwire paragraph of `z-nile/skills/zz-rules/SKILL.md`.
- F7 (low, comments and a title said no other CLI is tried): accepted. The five comments and the spec title are reworded and the repeated sentence is gone; no promoted spec pins that sentence, and `c0117/docs` and `c0492/docs-wording` pass. `git diff -w` of `models-dispatch.spec.luau` shows the title, the header comment, line wraps and the new case only.

No refutation was made, so none is re-raised.

## Checks applied (to the round 2 changes)
- **Correctness**: the changed lines do what the answers say, in both ports. Not raised, because no bind `./zn done` can write reaches it and Go is the stricter side: Go still refuses a bind whose `P1` or `P2` raft document has no readable frontmatter, where Luau now only asks that the `P2` document exists and reads a `P1` document without frontmatter as an empty floor. Both ports gave the same verdict on all 133 real binds.
- **Sequestration**: the three-dot diff lists one line, `A .trackers/z-nile/issues/active/f0612/acceptance/watch.txt`, the watch map `./zn finish` writes (two lines longer than in round 1, for the two files the fixes added). No `check.sh` and no acceptance spec changed.
- **Weak tests**: the new cases can fail: four mutants, four failures (F1, F2 and two for F5 above).
- **Design adherence**: Rule 2.2(3), the invariants line at `f0612.md:111` and E2 were updated with the code; nothing the Problem asks for is dropped.
- **Architecture rules**: one reader per format now holds for `bindvet` (F4). `trackerstate.plain` and `NotPlain` are exports of the existing rule, not copies.
- **Performance**: the verifier reads one document less than before. No finding.
- **Repository safety**: the new Luau case and the new Go tests build their repositories in fixtures and push only to fixture origins; no guard file is in the diff and no signal or kill call is added.
- **Everything in the first round**: nothing is held back; this round found no defect in the changes.
- **Lessons**: `harvest.md` covers F1 to F7, F1 with the lesson round 1 named and the rest as one-off; it adds no lesson to judge. The harvest checks are suspended by `origin/main:z-nile/settings.toml`.
- **Ruling line**: the diff adds no `shipped:` and no `Ruled (user, …)` line.
- **Bounded commands**: E2's re-run is recorded as run under `./zn run --time 600`, and the Go probe as an overlay with nothing written to the tree; the tree is clean.
- **Overrides**: the round 2 changes touch no promoted acceptance spec.
- **Mutants**: still suspended by `origin/main:z-nile/settings.toml`; no `mutants.md` is owed.
- **Comprehension goldfish**: the fixes weaken nothing round 1 accepted: the walk of the finish commits, the delta rules and the light protection of `bindvet.luau` are unchanged.
- **Evidence verification**: every result the refute cites reproduced (5/5, the gate's 50 passed over 7 files, 23 passed, the Go packages, the trace check, 131 and 2 in each port, the partition mutant). Its line cites are right (`bindvet.luau:597`, `bindvet.go:551`, `trackerstate.luau:138`, `trackerstate.go:140`, `f0612.md:84`, `:111`, `:197`). I did not re-run `./zn finish`; its log under `.cache/corpus-check` ends "53 passed, 0 failed, 8 spec files".
- **Code simplification**: the fixes removed code (two readers in Luau, a path helper in Go) and added none beyond tests.

## Trace
`trace.md` names `7a115bd42` and `./zn trace R0311 --check` passes with no stale line. The author repointed the rows after the re-finish; I checked 55 cited lines against the files at this commit (the first line of every source cite in the table, six `check.sh` lines, seven of the nine spec lines cited by line, the design lines the fixes changed, and the new case at `models-dispatch.spec.luau:768`) and each holds what its row says; the checker itself confirms the case title on every spec line cited by line. AC3's row now also cites the cases that close F1 and F2. I did not change the file.

## Judged criteria (final mode)
None: the ticket has no Judged criterion.

## The design (no passing design review)
Unchanged from round 1's judgement, and the three points it left are answered: Rule 2.2(3) and E2 (F1), G3's missing fact through G7 (F3), and the Known limit (F6). The ticket is already `risky`, so no level is raised.

Verdict: approve
