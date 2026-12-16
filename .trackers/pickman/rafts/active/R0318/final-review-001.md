# Review 001: R0318 (final mode)
Inputs: 05b34daab6b72761d1946745f776a380ac69f697; `git diff origin/main...HEAD`; R0318.md; c0642.md, its check.sh, guesses.md and capture 28062b9e; `pickman/tests/acceptance/c0164/walls.spec.luau`; `pickman/tests/place/main-walls.spec.luau` and its change in 94bff2fde

### F1 [low] The issue's Problem names a spec path that does not exist
Where: `.trackers/pickman/issues/active/c0642/c0642.md:20`
Evidence: The Problem says the failing case is in `pickman/tests/place/walls.spec.luau`. The spec that holds `WALLS_SHA` is `pickman/tests/acceptance/c0164/walls.spec.luau:16`; `tests/place/` holds `main-walls.spec.luau`, the file being hashed.
Critique: A reader following the Problem looks for the pin in the wrong directory. Nothing built from it is wrong: the Short note, Touched modules, Overrides, AC1 and the diff all name the correct file.
Consequences: none. It is prose only; no spec, check or selector reads this line.
Recommendation: Change the path in that sentence to `pickman/tests/acceptance/c0164/walls.spec.luau`, or leave it. It does not block.
Erred: z-design
Upstream: none

## Checks
- Correctness: the only code change is `WALLS_SHA` at `walls.spec.luau:16`, `07aa01f0…` to `62c230cc…`. `git show 94bff2fde` shows c0557 changed exactly one line of `main-walls.spec.luau` (the graph require, `@znile/lib/graph` to `@znile/tests/lib/graph`), and no later commit touches that file, so the new pin blesses that change and nothing else. I ran `lune run tests/run -- tests/acceptance/c0164/walls.spec.luau` uncached: `3 passed, 0 failed, 1 spec files`. `./zn check c0642` and `z-nile/check.sh --affected` pass (both proof-cache hits; the gate printed `GATE PASSED (affected)`).
- Sequestration: the three-dot command over the tracker check.sh and acceptance paths listed nothing.
- Weak tests: the existing case hashes the whole file (ids masked, LF) and fails on any other text. No clock or randomness. No assertion was loosened.
- Design adherence: the diff matches the Short note's Change exactly, "change no other line" included. The other changes are tracker bookkeeping (verification log, `results.txt`, a spend file).
- Architecture rules: no production code, require or dependency changed.
- Performance: not applicable, one test constant.
- Judged criteria: none declared.
- Repository safety: no spec body, script, command or guard changed. The check.sh runs one read-only spec through `tests/run`.
- Everything in the first round: the whole diff was judged in this round.
- Lessons: searched `digest pin promoted`; no lesson's defect is repeated. No lessons were added by the author.
- Ruling line: the diff adds no `shipped:` or `Ruled (user, …)` line.
- Bounded commands: the diff starts no process.
- Overrides: the one promoted spec the diff changes, `tests/acceptance/c0164/walls.spec.luau`, is named on c0642's `Overrides:` line, and it is red without the change (the old pin does not match the unchanged `main-walls.spec.luau`).
- Mutants: not required (`risk: easy`; the layer changed only a `*.spec.luau` and tracker bookkeeping).
- Comprehension goldfish: one build commit; it drops or contradicts nothing from the capture or the Non-goals.
- Evidence verification: the Verification log's claim (`./zn check c0642` 1/1 PASS) is reproduced above.
- Code simplification: nothing to simplify.
- Design with no design review (c0642, easy short note): the change is as small as the note says, AC1's existing spec is enough to prove it, and the Risk line misses nothing material. Scope matches the capture (update the SHA so the pin matches). The guess G1 has evidence and drops no outcome. The ticket needs no higher level.
- Trace: the dispatch brief said the skeleton was committed as `trace.md`, but the raft folder had no such file at 05b34daab. I generated it with `./zn trace R0318` and filled it; `./zn trace R0318 --check` prints `ok: R0318`. The stack changed no source file, so the code cells are `none` and Source files is empty.

## Judged criteria (final mode)
None declared.

Verdict: approve
