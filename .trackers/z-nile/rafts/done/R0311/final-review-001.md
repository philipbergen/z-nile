# Review 001: R0311 (final mode)
Inputs: HEAD `9f761752c` (finish commit `a5c28cd8d`, `origin/main` `824dd0a5a` after `./zn sync --fetch`); `git diff origin/main...HEAD` (33 files, +3549/-407); `R0311.md`, `f0612.md`, its `check.sh`, `guesses.md`, `harvest.md`, the three design reviews and refutes; the five sequestered specs; `./zn capture f0612`; the zz-rules, zz-arch and zz-test skills. Reviewer model `claude-fable-5-2`; the builder's model is not in any spend row (`./zn model final-review --for R0311` reports it as a guess), so same-model is not reported.

What I ran (all on this stack unless a line says otherwise):
- `./zn check f0612`: 5/5 criteria passed.
- `bash z-nile/check.sh --affected`: `GATE PASSED (affected)`, 49 passed, 0 failed over 7 spec files, 462 of 469 spec files skipped as suspended.
- `./zn promote-check R0311`: `promote-check OK`.
- `./zn trace R0311 --check`: `ok: R0311`, no stale line.
- The Regression guard's specs by hand, since the gate skips them (`ZN_LUAU_SPECS=run lune run tests/run -- <24 files>`): 191 passed, 2 failed. The two failures are not this stack's (see Notes).
- The shipped `bindvet.vet` (Luau) and `trackerstate.VetBindCommit` (Go), unmodified, over real bind commits of `origin/main`, with git reading a throwaway clone under `.cache`: see F1.

### F1 [high] The bind verifier rejects valid `./zn done` binds of multi-issue rafts: it compares the bind subject with the raft's `issues:` line, which `done` never uses
Where: `z-nile/engine/bindvet.luau:600-618`; `z-nile/go/internal/trackerstate/bindvet.go:529-547`; Design Rule 2.2(3), `f0612.md:84`.
Evidence: `./zn done` writes the subject from `layergit.orderedMembers(raft)` (`z-nile/engine/cmd/done.luau:87`, `:240-243`): `store.members`, every issue whose own `raft:` names the raft, in the order of the raft's `## Order & dependencies` section (`z-nile/engine/layergit.luau:36-56`). The verifier instead requires the raft document's frontmatter `issues:` list in `P2` to equal the subject, same length and same order. I ran the shipped verifier over the 11 multi-issue binds on `origin/main`: 7 accepted, 4 rejected, in both ports with the same reasons.
- `8cb01ba70` `R0110: bind f0201, f0199`: the raft's `issues:` is `[f0199, f0201]` and its Order section says "f0201, then f0199". Rejected: `P2 raft issues order differs at 1`.
- `f1092e0bc` `R0068: bind c0122, c0136, c0138, c0156`: `issues: [c0136, c0138, c0156, c0122]`. Rejected, same reason.
- `18343fd39` `R0161: bind f0459, d0477`: `issues: [f0459]`; d0477 is an emergent member (`raft: R0161`, `emergent: true`) that the `issues:` line never lists. Rejected: `P2 raft issues list length differs from bind subject`.
- `c281e6561` `R0125: bind d0410, c0202, d0412`: `issues: [c0202]`, two emergent members. Rejected, same reason.
On a scratch copy with only those two rejections removed (`bindvet.luau:602-604` and `:607-609`), all four are accepted, so nothing else in the verifier objects to them. The 45 newest binds are all single-issue: 44 accepted, 1 rejected (`48249ea34`, the old R0203 outlier E2 already names).
Critique: AC3 says vetMain accepts valid sibling binds. For any raft whose layer order differs from its `issues:` line, or that gained an emergent member, it still trips with exit 5, which is Problem 2 unsolved for those rafts. The sequestered case "accepts a valid multi-issue Rxxxx bind merge commit" passes because its fixture was built from the design's own rule (`issues: [c0030, c0031]`, bound in that order, no emergent member), and E2 audited "the last 45" binds, none of which has two members. The tempting fix is to sort or compare as sets; that still rejects every emergent member.
Consequences: without the equality the `issues:` line is only a floor. What then defines a member is what `done` uses: the issue's own `raft:` line. A bind could name an issue that is active in `P2` under another raft unless that is checked. Order needs no separate rule: the walk of `P1..P2` already requires the finish commits in subject order (`bindvet.luau:673-733`), and an omitted member that has a layer fails there, because its finish commit is then a non-finish commit carrying source paths.
Recommendation: in both ports, drop the length and order comparison with `issues:`. Keep "every id in `P1`'s `issues:` is in the subject". Require, for every id in the subject, that its `P2` document's `raft:` equals the raft id; keep `emergent: true` for an id outside `P1`'s `issues:`. Update Rule 2.2(3) in `f0612.md` to say so. Add cases outside the sequestered spec (Go `bindvet_test.go` or `guard_test.go`, and a Luau case beside `models-dispatch.spec.luau`): a bind whose subject order differs from `issues:` (accept), a bind with an emergent member absent from `issues:`, once after and once before the listed member (accept), and a subject id whose document names another raft (reject). Then run the shipped verifier, not a re-statement of its rules, over every bind on `origin/main` (133 today, 11 multi-issue) and record accepted, rejected and why in E2, with each remaining reject listed as a known edge. If the author judges that the sequestered `bind-vet.spec.luau` itself must change, that is an escalation, not an edit.
Lesson: zz-test/measure-hand-written-readers-on-the-corpus
Erred: z-design
Upstream: zz-review

### F2 [high] AC3's "keeping `z-nile/bin/git` closed" can be passed by an implementation that opens the wrapper to binds: the case never pushes a bind
Where: `.trackers/z-nile/issues/active/f0612/acceptance/bind-vet.spec.luau:742-773`; Rule 2.1, `f0612.md:80`.
Evidence: the case "dispatched git wrapper still refuses agent push of a bind commit and bindvet.luau is light-protected" pushes one 1-parent commit with the subject `c0040: Forged member change` and a source file. That is not a bind: no second parent, no `Rxxxx: bind` message, no moves to `done/`. A wrapper or broker widened to accept whatever `bindvet.vet` accepts would refuse this commit too, so the case passes with the boundary open. No case anywhere sends a verifier-valid bind through `z-nile/bin/git` or the publish broker (Go `TestVetMainBindCommit` calls `vetMain` only; `TestBroker` has no bind).
Critique: Rule 2.1 is the ticket's own safety boundary and its second Non-goal. The shipped code is right today: `wrap.luau`, `broker.luau` and `trackerstate.luau` are not in the diff, and `bindvet` is required only by `dispatcher.luau` and called only in `vetMain` (`gitguard.go:201-207` in Go). What is missing is the proof, so a later change that reuses the verifier in the wrapper turns nothing red.
Consequences: the new case needs a bind the verifier accepts, built in a fixture as the sequestered spec's `validBindShell` builds one; it adds no rule.
Recommendation: outside the sequestered spec, add (a) a Go case in `guard_test.go` that builds the valid bind of `TestVetMainBindCommit` and asks the broker to push it, expecting the refusal, and (b) a Luau case that pushes the same shape with the wrapper's `git push origin HEAD:main` inside a dispatched step and expects `not tracker state` and an unchanged `main`. Do not edit the sequestered case.
Erred: zz-test
Upstream: z-design

### F3 [medium] `[clis.agent].light = gemini-4-neon` makes the writer and the final reviewer the same model on agent at `normal`, and no measurement in the ticket is about agent
Where: `.models.toml:128-129`; Design `f0612.md:109-111`; guess G3; `check.sh:14`.
Evidence: resolving both tables with `models.resolveActivity` and `models.resolveReview`: on `origin/main`, agent runs `code/normal` on `grok-4.7` and `final-review/normal` on `gemini-4-neon` (same-model no). On this stack both are `gemini-4-neon` (same-model yes); `raft/normal` and `raft-review/normal` become the same pair too. agy and claude keep different models at every level. E1 measures agy and claude only: it has no completion, lead-time or settle figure for agent on either model. G3's "preserves same-model=no" is true for agy, which is all the spec checks.
Critique: Solution 3 asks for defaults "based on 31-day empirical … data". The agent line has none, and its side effect is that every normal ticket built and reviewed on agent now gets its one adversarial review from the model that wrote it. That is allowed, but the owner's rule is that another model is preferred, and the guess he will be shown does not mention it.
Consequences: the value is pinned by AC4's wording and by the sequestered `check.sh:14`, so the author cannot change it alone. Any option below is a product choice about which model reviews.
Recommendation: escalate to the user: (a) keep it as built and add the same-model fact to G3 so the approval sees it; cost: same-model final and raft reviews at `normal` on agent. (b) Keep `[clis.agent].light = "grok-4.7"` until agent has data; cost: AC4 and `check.sh:14` change, which only the user can allow. (c) Keep the new light and give agent a `review` sub-table on another model; cost: a review model choice with no data either, and the `[clis.agent]` comment changes. In each case record the ruling in `f0612.md`.
Erred: z-design
Upstream: zz-review

### F4 [medium] `bindvet.luau` carries a second frontmatter reader and a second plain-path rule, against zz-arch rule 5 and the Design's own "zero duplicated parsers"
Where: `z-nile/engine/bindvet.luau:42-88`; `z-nile/go/internal/trackerstate/bindvet.go:97-116`; `f0612.md:122`.
Evidence: `store.frontOf` is documented as "the one reader, over a document's text (pure)" (`z-nile/engine/store.luau:167-173`) and `store.idList` reads an id list (`store.luau:230`). `bindvet.luau` defines its own `parseFront` (which also normalises CRLF and uses another key pattern) and `parseIdList` (which also removes duplicates). `plainPath` repeats `trackerstate.luau:126-137`'s `plain` and adds a configuration-name list. The Go port uses the shared `frontmatter` package for the documents but has its own `bindPlainPath`.
Critique: `./zn done` reads a member's `title:` through `store`, and the verifier derives the finish subject from its own reader; two readers of one format can disagree on the same document, and here the two ports already read it by different code. zz-arch rule 5 is "Each file format has one reader, and every command uses it".
Consequences: `store.frontOf` does not normalise CRLF, so a CRLF document would then fail to parse and the bind is refused, which is the fail-closed direction. `store.idList` keeps duplicates; after F1 the `issues:` list is only a floor, so that changes nothing.
Recommendation: use `store.frontOf` and `store.idList` in `bindvet.luau`; export the plain-path rule from `trackerstate` (Luau and Go) and call it, keeping only the configuration-name list in `bindvet`. Re-run the corpus run of F1 afterwards: it is the test that the shared readers accept every real bind.
Erred: zz-arch
Upstream: none

### F5 [medium] Two sequestered case titles claim coverage the cases do not have
Where: `acceptance/quota-fallback.spec.luau:439-471`; `acceptance/idea-fallback.spec.luau:255-268`.
Evidence: "non-quota failures (fail, cap, stall, missing primary, undeliverable, tripwire) never trigger fallback" loops over `fail`, `cap` and `tripwire`, then a missing and an undeliverable primary. No attempt ends `stalled` or `stopped`, though Rule 1.3 names both. "idea-challenge quota falls back to next CLI delivering light preferring non-same-model" has no same-model candidate: the author is agy's `gemini-4-hydrogen-medium` and no sibling's `light` is that model, so an implementation without Rule 1.2's partition passes. The partition itself is proven once, for dispatch (`quota-fallback.spec.luau:356`, agy chosen before agent); the Go tests cover the happy path and exhaustion only.
Critique: a change that treated a stall as quota, or dropped the partition on the idea path's arguments (the `author` read at `idea.luau:158`), would turn nothing red.
Consequences: a real stall waits for `stall_seconds`, which a suite spec must not do; a Go test sets the outcome through the injected `drive`, so it costs nothing.
Recommendation: in Go, extend `TestDispatchQuotaFallback` with `stalled` and `stopped` primaries (no second CLI tried), and `TestIdeaQuotaFallback` with a challenge whose first sibling in CLI order runs the author's model (the other sibling is tried first). Leave the sequestered specs as they are.
Erred: zz-test
Upstream: z-design

### F6 [low] The tripwire's Known limits do not say that a bind-shaped merge pushed with the user's credential now passes
Where: `z-nile/skills/zz-rules/SKILL.md:205`.
Evidence: the verifier checks shape: two parents, the message, the raft and members active, the finish subjects, a `trace.md` naming the finish commit, a `final-review-NNN.md` whose verdict equals the trailer, and the `done/` delta. All of it is content of the pushed commits. `./zn done`'s own conditions (the approval, the gate on the done tree, an open rework) are not among it. The paragraph calls the commit "verified" and its Known limits still list only the pull-request merge.
Critique: this is the same accepted limit as a merge made with the user's credential, and the captured Solution asks for exactly these structural checks, so it is not a defect in the code. The limits are the user's by rule, and a new one should be written where he reads them.
Consequences: none.
Recommendation: add one sentence to Known limits: a merge shaped as a bind and pushed with the user's credential passes, as a pull request's merge does; the verifier proves the shape of a landing, not its approval.
Erred: z-design
Upstream: zz-review

### F7 [low] Comments and one spec title still state that no other CLI is ever tried
Where: `z-nile/engine/dispatcher.luau:1049-1050` and `:1202-1203`; `z-nile/engine/models.luau:1966-1967`; `z-nile/go/internal/cmd/dispatch/step.go:34-35` and `:244`; `z-nile/tests/tooling/models-dispatch.spec.luau:143`; `z-nile/skills/zz-rules/SKILL.md:204`.
Evidence: for example `dispatcher.luau:1202`: "a failure, a missing CLI or quota ends the step, and no other CLI is started", directly above the function that now starts one. The spec is still titled "one CLI per activity, and no fallback to another" and holds the fallback case. In the skill paragraph the sentence "A stall, a cap or a stop ends the step." now follows a sentence that already says it.
Critique: the next reader of the step function is told the opposite of what it does.
Consequences: none.
Recommendation: reword the five comments and the title to "on verified quota only, the delivering siblings are tried in order", and drop the repeated sentence.
Erred: zz-execute
Upstream: none

## Checks applied
- **Correctness**: F1. Otherwise the fallback loop matches Rules 1.3 to 1.6 in both ports as read and as run: a non-quota outcome, a missing or undeliverable primary, a pre-step or post-step tripwire and a check-run cache refusal all stop without a sibling; a missing or preflight-refused sibling is skipped; exhaustion ends `quota`, exit 1, with the primary's detail and message. The code-review rows fold correctly: `modelguard.recordedModel` takes the last matching row, and the rows are appended so that the last is the winning model's.
- **Sequestration**: the three-dot diff lists one line, `A .trackers/z-nile/issues/active/f0612/acceptance/watch.txt`, which `./zn finish` writes by rule (zz-test, the watch map). No `check.sh` and no acceptance spec changed.
- **Weak tests**: F2, F5. Not raised, as "no spec covers X" with no incident behind it (zz-review/withdrawn-findings-stay-withdrawn): several reject branches of `judgeDelta` have no failing case in either language (a `done/` document changed beyond `status:`, a `check.sh` beyond `paths.rewrite`, a provenance file without the delivered row, a non-appended member spend file, a file left under `active/`).
- **Design adherence**: the code follows the Design; the deviations are F4 (duplicated readers) and, in Go, the same-model note now needs a known writer (`step.go:768`), which matches Luau. F1 and F3 are the Design's own.
- **Architecture rules**: F4. `bindvet` reads git only through the injected function, has no `while` or `repeat`, is on both light-protection lists and has its scanner case.
- **Performance**: nothing on the non-quota path; a 1-parent commit costs the verifier one `rev-list`. No finding.
- **Judged criteria**: none in the ticket.
- **Repository safety**: the new specs write only fixtures under `.cache`, commit as `@example.invalid`, push only to fixture origins, and start only fake CLIs from the fixture's `bin`. `go-parity.spec.luau` copies `z-nile/go` under `.cache` and tests the copy. No guard file is in the diff; no signal or kill call is added. `check.sh` runs only `tests/run` and `grep`. No finding.
- **Everything in the first round**: this is all I found; nothing is held back.
- **Lessons**: F1 repeats zz-test/measure-hand-written-readers-on-the-corpus. `harvest.md` adds no lesson (eight entries, all `one-off`), so there is none to judge.
- **Ruling line**: the diff adds no `shipped:` and no `Ruled (user, …)` line.
- **Bounded commands**: E1 to E3 are recorded as run through `./zn run --time`; nothing in the diff starts an unbounded process. My own probes ran through `./zn run --time`.
- **Overrides**: the diff changes no promoted acceptance spec. The two named on the `Overrides:` line were narrowed by c0635, which landed (`dd0d2ab20`), and both pass on this stack (`c0117/dispatch-cli` 24 of 24, `c0282/dispatch` 4 of 4).
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`, so no `mutants.md` is owed or audited.
- **Comprehension goldfish**: the two post-finish commits touch only `f0612.md`, `R0311.md`, `spend.md` and `trace.md`; nothing earlier is weakened.
- **Evidence verification**: the Verification log's three results reproduce (5/5, gate, promote-check). It shows no run of the Regression guard's specs, which the gate skips; see Notes.
- **Code simplification**: F4.

## Trace
Filled and `./zn trace R0311 --check` passes. The checker accepts a spec case only when its `it("…")` title is whole on the cited line. Fourteen cases open `it(` on a line of their own, most with commas in the name, so they cannot be cited by line; their rows cite the ticket's own `check "ACn:` line and name the case and its line in words. The Go tests are named without a path for the same reason (the checker takes only the ticket's own specs). AC6 and AC7 are the empty Judged and Observed sections and are marked vacuous. Substance: every row's design, test and code cells answer the claim, except that AC3's proof holds for single-issue binds and for multi-issue binds in `issues:` order only (F1) and does not prove the wrapper clause (F2).

## The design (no passing design review)
`design-review-003` ended `Verdict: changes` at the maximum round with one medium finding (G6), so no design review passed. Judged with design mode's checks: that finding is closed in fact (c0635 landed with the narrowing and `c0117/dispatch-cli` passes on this stack). The capture's Problem, Non-goals and Solution are unchanged in the document. What the design still gets wrong is F1 (Rule 2.2(3), and E2's sample), F3 (G3's evidence) and F6. The ticket is already `risky`, so no Level line is written.

## Notes (not findings of this raft)
- `tests/acceptance/c0492/agy-model-cli.spec.luau` (case "AC2: ./zn model preserves configured agy and non-agy resolutions…", line 183) fails, and `c0500/promoted-specs.spec.luau` fails with it because it runs that spec. Both fail the same way on `origin/main` `824dd0a5a`, which I ran in a throwaway clone: `./zn model design --risk normal --cli agent` exits 2 with "agent runs more than one model … GROK_SESSION_ID is not set". The gate does not see it while Luau specs are suspended. `f0612.md:111` and `:202` say c0492 and c0500 "remain green"; they were red before this stack and are red after it, for a reason outside it.
- The other 22 files of the Regression guard pass on this stack (189 cases).

Verdict: changes
