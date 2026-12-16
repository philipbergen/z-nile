# Review 001: R0317 (final mode)
Inputs: 27dabae6d (top; code at fc3090cd8af5049879d610a571a8537f13035278), `git diff origin/main...HEAD`: `.models.toml`, `z-nile/tests/tooling/grok-xlight.spec.luau` and its watch file, `z-nile/tests/acceptance/c0474/pin-scope.spec.luau`, `z-nile/tests/acceptance/c0474/activities-caps.spec.luau`, c0640's document, `check.sh`, `guesses.md`, `results.txt`, capture c9961d0c

### F1 [low] The new spec pins the literal `grok-4.7` on top of the equality the ticket asks for
Where: z-nile/tests/tooling/grok-xlight.spec.luau:24
Evidence: the captured outcome is "set to the same model as `[clis.agent].xlight`", which line 23 asserts. Line 24 adds `t.expect(agent.model).toBe("grok-4.7")`, so a later edit that moves both `[clis.agent].xlight` and `[clis.grok].xlight` to the same new id keeps the outcome true and turns this spec red. `.models.toml:112` calls the table "an editable list, not a rule", and the c0474 assertions this diff edits compare to agent's model without a literal.
Critique: an ordinary model bump would need a spec edit for no gain. The tempting fix is to drop the comment assertion on line 27 too, but that line is the only check of the captured comment outcome and must stay.
Consequences: without line 24, both entries could move together to any non-empty id and stay green, which is what the captured wording allows. Nothing else changes.
Recommendation: delete line 24 (and the `(grok-4.7)` in the spec's header comment), keep lines 21-23 and 27. Not blocking.
Erred: zz-execute
Upstream: none

## Code checks
- Correctness: `.models.toml:120` adds `xlight = { model = "grok-4.7" }`, the same model as `[clis.agent].xlight`. It has no `effort`, as agent's has none, and the grok adapter omits `--reasoning-effort` when effort is nil (`z-nile/engine/adapters.luau:655-658,708`). The three named specs: 5 passed, 0 failed (spec-cache: 3 cached, 0 executed). `./zn check c0640`: `proof-cache: hit item-check c0640 (a112ad68c966)`. `z-nile/check.sh --affected`: `proof-cache: hit gate-affected (1fd22061f9da)`, `GATE PASSED (affected)`. These are receipts for this clean tree, not fresh executions.
- Before the merge, `./zn model <idea|design|code> --for c0640 --cli grok` still answers "grok does not define xlight": the command does not yet resolve with the branch's pin. The live-root resolution of this diff is what activities-caps.spec.luau:49 proves (idea deliverers include grok).
- Sequestration: the three-dot rename check over tracker `check.sh` and acceptance paths listed nothing.
- Weak tests: the equality has a nil guard and fails without the entry. activities-caps and pin-scope keep the negative cases (grok has no heavy, no ultra). One low note (F1). No clock or randomness.
- Design adherence: the diff is the short note's four files plus the watch file and tracker bookkeeping. The frozen fixtures and the invented "grok only light" seed texts are unchanged, as the note says. No captured outcome is dropped.
- Architecture rules: no engine, adapter or Go change, as the Non-goals require.
- Performance: not affected. Config and tests only.
- Judged criteria: none declared.
- Repository safety: the new spec only reads `.models.toml` and runs `git rev-parse --show-toplevel`. No guard, fence or signal code is touched.
- Everything in the first round: the whole diff was judged.
- Lessons: searched. No lesson's defect is repeated.
- ruling line: the diff adds no `shipped:` line. The document's `Ruled (user, 2026-12-16)` text is already on origin/main; this diff does not add it.
- Bounded commands: the diff starts no process beyond the spec's `git rev-parse`. My spec run went through `./zn run`.
- Overrides: both changed promoted specs (c0474 pin-scope, c0474 activities-caps) are named on the ticket's `Overrides:` line, and each would be red with the new entry and the old assertion. No other promoted spec is changed.
- Mutants: not applicable. c0640 is `risk: easy` and its Test plan carries no `Mutants: mutants.md` line.
- Comprehension, evidence and simplification: no later hunk contradicts the ask, the verification claims agree with the observed receipts above, and there is no added indirection.

## Design (no design review was run for c0640)
The short note is adequate. The change is as small as it says, and the test plus the two overridden specs prove both the entry and its effect on deliverers. The Risk line names the real effect (grok becomes a deliverer of the xlight activities). `easy` is the right level: no guard, gate or data move is touched.

## Trace
`trace.md` is filled and `./zn trace R0317 --check` prints `ok: R0317`. The AC2 and AC3 rows are claims the tool derives from "none" under Judged and Observed, and their cells are marked vacuous.

## Judged criteria (final mode)
none

Verdict: approve
