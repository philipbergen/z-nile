# Review 001: R0162 (final mode)
Inputs: top layer `R0162/1/d0478` at finish commit `f2b79aeae9b9b0c94360f57720883f83af3241b7` ("d0478: Idea prose reads agy result"), with `abdd31c15` ("R0162: addressed during execution", tracker files only) and `5ae5704cd` ("R0162: trace skeleton") above it; `git diff origin/main...HEAD` (merge base `889a019a6`, 8 files); `R0162.md`, `R0162/check.sh`, `d0478.md`, `d0478/check.sh`, `d0478/guesses.md` (G1), `d0478/idea-review-001.md`, `d0478/idea-refute-001.md`, `d0478/results.txt`, and `./zn capture d0478` (commit `e9b1e7cf4`); `z-nile/engine/idea.luau`, `z-nile/tests/tooling/idea.spec.luau`, `z-nile/engine/adapters.luau`, `z-nile/engine/main.luau` (`cmd.idea`), `z-nile/engine/modelstep.luau`, and `z-nile/tests/acceptance/f0459/agy-adapter.spec.luau`; the `zz-review`, `zz-rules`, `zz-arch`, `zz-test`, and `z-design` skills. `trace.md` is filled in the worktree. Reviewed on Gemini 4 Neon (High); `./zn model final-review --for R0162` reports the builder's model is a guess (no spend row names it), so same-model is not reported.

## What I ran
- `./zn sync --fetch`: `origin/main` is `889a019a6`, matching the stack's merge base.
- `./zn check d0478`: `PASS AC1: idea.prose returns result.response for agy SUCCESS and empty for other status` (1/1 criteria passed).
- `z-nile/check.sh --affected`: `GATE PASSED (affected)` — format, lint (0 errors, 0 warnings), luau-lsp types, skills (28 skills), go build, and 11 affected spec files (91 passed, 0 failed; `tests/tooling/idea.spec.luau` is in `z-nile/tests/slow.tsv` so `--affected` skips it, while `./zn check d0478` runs it directly).
- `./zn promote-check R0162`: `promote-check OK` (0 acceptance specs to copy, type check + meta 2 passed, 0 failed).
- Sequestration diff (`git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'`): empty.
- `./zn trace R0162 --check`: `ok: R0162` (no stale line).
- `./zn lessons --check-review /Users/philipbergen/code/pickman/.cache/dispatch/R0162/zz-review-final-R0162-1/review.md`.

## Findings

### F1 [high] The non-SUCCESS test case omits `response`, so dropping the `status == "SUCCESS"` check still passes AC1
Where: `z-nile/tests/tooling/idea.spec.luau:392-399`; `z-nile/engine/idea.luau:379-387`.
Evidence: Lines 396-398 of `z-nile/tests/tooling/idea.spec.luau` test the non-SUCCESS branch with:
```lua
local errorJson =
	[[{"event":"result","result":{"conversation_id":"c-1","status":"ERROR","error":"something went wrong"}}]]
t.expect(idea.prose(errorJson)).toBe("")
```
Because `errorJson` has no `"response"` key at all (`j.result.response == nil`), the `type(j.result.response) == "string"` guard on `z-nile/engine/idea.luau:383` already rejects `errorJson`. If `and j.result.status == "SUCCESS"` on line 382 is deleted completely, `idea.prose(successJson)` still returns `"The board hides a finished card."`, `idea.prose(errorJson)` still returns `""` (`type(nil) == "string"` is false), and `./zn check d0478` (AC1) still passes 1/1. Likewise, no input carries a non-`"result"` event with a `result` table or a multi-line agy stream (`init`, `step_update` with `text_delta`, `result`), so deleting `j.event == "result"` or accidentally keeping `step_update` deltas is untested (the two lines in `idea.spec.luau:395,398` are the only calls to `idea.prose` with agy JSON in `z-nile/tests/`).
Critique: Half of `d0478`'s Solution (`S1`) and AC1's label is that `idea.prose` returns nothing from an agy result with any status other than `"SUCCESS"`. A non-SUCCESS agy result that carries partial text in `result.response` would leak into `parseDraft` or `parseReview` if the status check regressed, and AC1 would stay green. Under `zz-review`, an acceptance criterion that can be passed by a wrong implementation is **high**. The tempting fix is to add `"response":"partial text"` to `errorJson` alone, which kills the dropped-status mutant but still leaves `j.event == "result"` and multi-line agy streams (`init` + `step_update` with `text_delta` + `result`) uncovered.
Consequences: Strengthening the case in `z-nile/tests/tooling/idea.spec.luau` requires no production code changes, no new rules, and no user decisions. `z-nile/tests/tooling/idea.spec.luau` is a tooling spec (not sequestered; `d0478` took the easy path and owns this spec), so the author can edit it directly without escalating. Because `idea.spec.luau` is listed in `z-nile/tests/slow.tsv`, `z-nile/check.sh --affected` skips it and the updated case must be verified via `./zn check d0478` (or direct `lune run tests/run -- tests/tooling/idea.spec.luau`).
Recommendation: In `z-nile/tests/tooling/idea.spec.luau`, update the agy `idea.prose` case so that:
1. The non-SUCCESS input (`status: "ERROR"`, and optionally another non-SUCCESS status such as `"CANCELLED"`) includes a non-empty `"response":"should not leak"` string and asserts `idea.prose(...)` is `""`, killing the mutant that deletes `j.result.status == "SUCCESS"`.
2. The SUCCESS input is a multi-line agy stream containing `{"event":"init",...}`, `{"event":"step_update","step_update":{"step_type":"agent_response","text_delta":"chunk"}}`, and the `{"event":"result","result":{"status":"SUCCESS","response":"..."}}` line (including multi-line markdown), asserting `idea.prose` returns only `result.response` (proving `init` and `step_update` lines are ignored and not duplicated).
3. A non-`result` event carrying a `result` table with `status: "SUCCESS"` and a string `response` (e.g. `{"event":"step_update","result":{"status":"SUCCESS","response":"wrong"}}`) yields `""`, killing the mutant that drops `j.event == "result"`.
Re-run `./zn check d0478` and `z-nile/check.sh --affected` after the edit.
Lesson: zz-test/guard-needs-its-own-case
Erred: zz-test
Upstream: none

## Code checks
- Correctness: `z-nile/engine/idea.luau:379-387` correctly extracts `j.result.response` when `j.event == "result"`, `type(j.result) == "table"`, `j.result.status == "SUCCESS"`, and `type(j.result.response) == "string"`, preserving newlines through `keep`, dropping whitespace-only responses, ignoring non-SUCCESS statuses, ignoring `init`/`step_update` events, and leaving plain lines and Claude `result`/`assistant` events unchanged. Checked against real recorded agy 1.5.7 / 1.5.19 stream lines in `z-nile/tests/acceptance/f0459/agy-adapter.spec.luau` and `cmd.idea` (`z-nile/engine/main.luau:8158,8207`) + `modelstep.drive`. `./zn check d0478`, `z-nile/check.sh --affected`, and `./zn promote-check R0162` all pass.
- Sequestration: passes. No `check.sh` or `acceptance/**` file changed relative to `origin/main`.
- Weak tests: fails on F1 above (`errorJson` omits `"response"`, so deleting `j.result.status == "SUCCESS"` still passes AC1). No wall-clock or randomness dependency, no assertion on internals.
- Design adherence: code matches `d0478.md`'s Short note and Implementation steps 1-3 with no unrecorded deviations. The Verification log entries accurately reflect the runs (`idea.spec.luau` red before fix, `./zn check d0478` 1/1, `z-nile/check.sh --affected` 91 passed).
- Architecture rules: passes `zz-arch`. `--!strict` is line 1; Luau on Lune; requires unchanged; `idea.prose` stays pure string-to-string; `adapters.luau` stays untouched per Non-goals; `j.result.status == "SUCCESS"` fails closed; no new `while`/`repeat` loop added.
- Performance: one `elseif j.event == "result"` check on JSON lines that did not match Claude's `type`, O(1) per line with no extra allocations.
- Judged criteria: none (below).
- Repository safety: checked line by line against `zz-test`'s "Caught only by review" list. The added spec case is purely in-process over string literals, writes nothing to disk, runs no subprocesses, starts no model CLI, sets no `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` variable, and touches no guard (`fence.luau`, `fence.sh`, `git-hooks/`, `ac.sh`, `repo-fence.spec.luau`). `check.sh` files are untouched.
- Everything in the first round: reviewed the entire 8-file diff, `R0162` and `d0478` documents, `trace.md`, `results.txt`, `spend.md`, `idea.luau`, `idea.spec.luau`, `adapters.luau`, `modelstep.luau`, and `main.luau`'s `cmd.idea`.
- Lessons: F1 repeats `zz-test/guard-needs-its-own-case`. No lesson file or `harvest.md` was added in this stack.
- Ruling line: the diff adds no `shipped:` key and no `Ruled (user, ...), shipped: no` line.
- Bounded commands: no script, probe, loop, or background command was added in the diff; the Verification log ran only standard checks and the gate.
- Overrides: `Overrides: none` holds. The diff changes no promoted spec under `tests/acceptance/`. `lune run z-nile/affected -- z-nile/engine/idea.luau z-nile/tests/tooling/idea.spec.luau` and `grep -rlF` in `z-nile/tests/acceptance` list only `d0383`'s four `watch-net-*` specs (indirectly through `watch.txt`), all of which passed in `z-nile/check.sh --affected`, along with `rounds-idea.spec.luau` and `models-dispatch.spec.luau`.

## Designs nobody reviewed
`d0478` is the raft's one ticket, at `risk: easy`, using the easy path (`### Short note`, no `design-review-NNN.md`). Judged with Design mode's checks:
- Scope fidelity: `./zn capture d0478` (`e9b1e7cf4`, confirmed capture with no warning markers) matches `d0478.md`'s title, Problem, Non-goals, and Solution word for word. Every captured outcome is covered by the Short note and AC1.
- Short note and easy-path eligibility: all five required lines (`Problem:`, `Change:`, `Files:`, `Test:`, `Risk:`) are present and accurate. The diff touches only the two named files (`z-nile/engine/idea.luau`, `z-nile/tests/tooling/idea.spec.luau`) and touches no guard, gate, or data move. `d0478/check.sh` runs the note's `Test:` (`tests/tooling/idea.spec.luau`) as AC1, and `Overrides: none` holds.
- Guesses: `d0478/guesses.md` records G1 (`risk of d0478 Chose: easy`, evidenced by the small pure JSON branch + unit case), and no unrecorded judgement call appears in the diff.
- Unknowns, architecture, repository safety, bounded commands: no unproven runtime assumption (the exact agy stream-json `result` shape was already recorded in `f0459` E1/E5 and `agy-adapter.spec.luau`), architecture stays pure, repository safety holds, no unbounded commands.
- Test sufficiency: the Short note's Test path (`tests/tooling/idea.spec.luau`) is the right place for the test, and the weakness in the implemented case is captured as F1 above.
- No `Level:` line: `d0478` is genuinely an easy ticket (8 lines in a pure function plus one unit test case, easily reverted) and does not need to be raised to `normal` or `risky`.

## Judged criteria (final mode)
None: `d0478` lists no Judged criterion (`### Judged` is `None.`).

Verdict: changes
