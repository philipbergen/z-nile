# Review 001: R0288 (final mode)
Inputs: dce0f8a99 (`git diff origin/main...HEAD`; the code commit is 1f903779b), c0596.md, both `check.sh`, guesses.md, the capture, trace.md (filled; `./zn trace R0288 --check` prints `ok: R0288`)

Run here: `./zn check c0596` 1/1 (its mutant groups included), `./zn check f0578` 13/13, `z-nile/check.sh --affected` GATE PASSED (15 of 17 z-nile spec files SKIP, c0581), `./zn promote-check R0288` OK. The five files of `experiments/spec-edits.patch` are identical to what the branch holds.

### F1 [high] The rewritten cases still pin which surfaces are mock, so the next ticket that turns one live breaks them again
Where: z-nile/tests/acceptance/f0578/live-table.test.mjs:116-117 (AC3), :163-182 (AC4), :262 (AC7); z-nile/tests/acceptance/f0578/surfaces.test.mjs:242-373 (AC11); f0579's and f0580's promoted specs; c0596.md:26, :38
Evidence: In a temporary copy of the app I made one surface live at a time (its `data-mock` block dropped, a stub renderer registered in live.js) and ran the cases.
- `approvals.filter`: AC3 fails "a top part is left to register" (the only candidate), AC4 and AC11 fail too.
- `approvals.actions` (owner f0482): AC4, AC7 ("from file:// Approvals still shows its mock actions, marked") and AC11 fail.
- `approvals.chat`, `workers.queue` (f0566): AC4 and AC11 fail.
- `stats` (f0446): AC11 clicks `[data-mock-of="stats"] [data-act="sim-toggle"]` unconditionally (surfaces.test.mjs:249) and fails.
- `tickets` (f0565), `worker`, `guess`, `talk` (f0432), `terminal`: AC11 fails.
- Only `board`, `queue`, `stat` and `event` passed everything.
- f0579/f0580: making `ideas`, `flow`, `designs`, `raftlist`, `reader`, `terminal` or `approvals.guesses` live fails their cases too (AC1 to AC17, varying by surface).

The stub renderer is crude, so some AC11 cross-block messages could differ with a real one. The missing-candidate assert, the mark asserts on a named surface and the clicks on a named mock block do not depend on the renderer.
Critique: The captured Solution asks to "accept a surface that a later ticket made live" and to loosen such pins in f0579's and f0580's specs. c0596.md:38 says a ticket that turns a surface live "changes none of the eight cases". Both are false for most mock surfaces, several owned by open tickets, so the failure this chore exists to remove returns with the next of them. G4 left f0579 and f0580 alone on the ground that they pin no 22 or 41, which does not test this. The tempting fix is to add a second candidate to `free(base, "approvals.filter")` alone, which leaves AC4, AC7 and AC11.
Consequences: Making each hard-coded step conditional on liveness means a live surface's steps are skipped. The skip must be decided by live.js's table, never by "the element is not there", or a block that lost its control passes. Cross-block checks (Pause on Stats pauses the others, a takeover returns to the Workers queue, ask adds to the chat, Talk opens the terminal) need both ends still mock, or another driving control. Editing the specs moves f0578's digests again, and editing f0579's or f0580's moves whatever their done `check.sh` pins and puts them on the Overrides line. The skipped paths are unreachable today (all 14 of f0578's mock surfaces are mock), so a green run does not prove them.
Recommendation: In AC3, AC4, AC7 and AC11, and in f0579's and f0580's cases, run each step that names a mock surface only when every surface it needs is not in the live table. Where AC3 needs some surface of a kind (top part, body part, list, detail), pick any unlive one from the registry, and skip that sub-step only when the table holds them all. Prove it by repeating the run above: for each mock surface, one copy with its block dropped and a renderer registered, all of f0578's, f0579's and f0580's cases green; record the output in the Verification log. Then rerun `./zn check c0596` (the mutants must still be killed) and `./zn check f0578`, update the digests, and name every newly edited file on the Overrides line.
Erred: z-design
Upstream: none

### F2 [low] The gate-resident guard stops running once this lands, while the Luau specs are suspended
Where: z-nile/tests/tooling/f0578-counts.spec.luau; c0596.md:32
Evidence: The gate reports unchanged suite specs under `z-nile/tests/` as SKIP (c0581), and this spec is not in `suspend.GUARDS`. It ran here only because the branch adds it. After the merge a ticket that changes app/index.html or live.js selects it and gets SKIP.
Critique: "A surface a later ticket adds cannot break them again unseen" holds only through watch-net, which runs after landing, until the owner lifts the suspension.
Consequences: Adding it to GUARDS or to the "app page (node)" stage would change the owner's suspension or the captured Non-goal.
Recommendation: Keep the spec and correct the sentence in the short note: until the suspension ends, watch-net is what runs it.
Erred: z-design
Upstream: none

### F3 [low] AC3 no longer checks which surface the badge names
Where: z-nile/tests/acceptance/f0578/live-table.test.mjs, AC3 (`assert.ok(/: live/.test(badge(p)), ...)`)
Evidence: The old line required `Stats: live`. The new one accepts any name, so a badge that reads another surface's name after `register` passes this step.
Critique: A case got weaker than the loosening required. The pure `R.badge` asserts above it do not cover the page's choice of name.
Consequences: The expected name must come from the registered surface, not from a literal.
Recommendation: Read the badge text before registering (`<name>: simulated`) and assert the same `<name>` followed by `: live` afterwards.
Erred: z-design
Upstream: none

## Code checks
- Correctness: F1. The eight cases pass today and all 14 of f0578's mock surfaces and 20 of its 20 `KEEPS` keys are still exercised, so no rewritten case is vacuous now.
- Sequestration: the listing shows `M` on `.trackers/z-nile/issues/done/f0578/check.sh` and `A` on c0596's `acceptance/watch.txt`. The first changes only the three digests, is named on the Overrides line, and f0578 passes 13/13. The second is the watch map `./zn finish` writes. Neither weakens a check, so neither is a finding.
- Weak tests: F1, F3. The new spec passes without node, as the other node specs do.
- Design adherence: the diff is the prototype patch, the spec and its watch file, as the Design says.
- Architecture rules and Performance: no engine, app or gate code changes.
- Judged criteria: none.
- Repository safety: `mutants.mjs` writes only under the system temporary directory; its links into the repository are read, and `app-surfaces.node.js` writes nothing. The new spec only runs node tests.
- Everything in the first round: this is the whole diff; the easy level allows one round.
- Lessons: none added; no lesson found that F1 repeats.
- Ruling line: the diff adds none.
- Bounded commands: the diff starts no detached process; my probes ran through `./zn run`.
- Overrides: every changed promoted spec is named. F1's fix adds more.
- Mutants: `risk: easy`, so no `mutants.md`; `check.sh` runs `acceptance/mutants.mjs`, all killed.
- Comprehension goldfish: the Solution's "accept a surface that a later ticket made live" is the requirement the build dropped (F1).
- Evidence verification: the Verification log's three results reproduce. G4's conclusion does not hold (F1).
- Code simplification: nothing to flag.
- The unreviewed design (easy short note): the Change and Files match the diff; its test does not show the later-live rule, and its Risk line names only slack cases, not pins that remain (F1, F2). No level change.

## Judged criteria (final mode)
None: c0596 has no Judged criterion.

Verdict: changes
