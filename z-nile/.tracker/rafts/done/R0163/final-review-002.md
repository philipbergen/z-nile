# Review 002: R0163 (final mode)
Inputs: commit `9978814271eea99815d9062774451b3a5abdb2c6` (top layer finish `c6db9ff55b04143c78cc626e0e75102a269a282e`, branch `R0163/1/c0479`), `git diff origin/main...HEAD`, `z-nile/.tracker/rafts/active/R0163/{R0163.md,check.sh,trace.md,spend.md,final-review-001.md,final-refute-001.md,harvest.md}`, `z-nile/.tracker/issues/active/c0479/{c0479.md,check.sh,guesses.md,idea-review-001.md,results.txt}`, `./zn capture c0479` (`0a044731946024c5975147311442db708c72925d`), `z-nile/engine/{main.luau,modelguard.luau,modelcmd.luau,sessionread.luau}`, `AGENTS.md`, `z-nile/skills/zz-rules/SKILL.md`, `z-nile/tests/tooling/modelguard.spec.luau`, `z-nile/tests/acceptance/f0459/{delegation-docs,guard-commands,modelguard}.spec.luau`.

## Round 1 verification (`final-review-001.md` / `final-refute-001.md`)
- **F1 (Closed)**: `z-nile/tests/tooling/modelguard.spec.luau:108-169` now runs `./zn done` in a `trackerfix.new("c0479-done-exempt", ...)` fixture under a plain terminal (`plain.stderr` verified to reach downstream `done` validation `"run the final review first"`), an interactive agy session on another model (`gemini-3.8-flash-high`), an interactive agy session with a missing `transcript.jsonl`, an interactive agy session with `ANTIGRAVITY_APP_DATA_DIR` unset, and an interactive agy session with clashing `CLAUDE_CODE_SESSION_ID` + `ANTIGRAVITY_CONVERSATION_ID`, asserting that every agy invocation matches `plain.stderr` and prints none of `"this agy session runs"`, `"model guard"`, `"transcript.jsonl"`, `"not a guarded command"`, or `"are both set"`. `z-nile/tests/acceptance/f0459/guard-commands.spec.luau:559-569` likewise compares `./zn done` under `agy(r.f, EASY)`, `agy(r.f, WRITER)`, and `agy(r.f, nil)` against `plain.stderr` (`"has 1 layer(s) for 2 issue(s)"`). Restoring `modelcmd.guard("done", raft.id)` in `cmd.done` fails both specs.
- **F2 (Closed)**: `z-nile/tests/tooling/modelguard.spec.luau:91-106` reads `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md` from `git rev-parse --show-toplevel`, asserts both contain the exact updated four-command guard clauses (`status <id> preparing`, `status <id> prepared`, `commit` and `finish`) and neither contains the old five-command clause `` `commit`, `finish` and `done` ``, and is cited for `c0479:P2` and `c0479:S2` in `trace.md:10,12`.
- **F3 (Closed)**: `R0163/1/c0479` was restacked onto `origin/main` (`532c0a6b2`), `./zn finish c0479` was re-run (`c6db9ff55b04143c78cc626e0e75102a269a282e`), and `trace.md` was updated to the new finish commit and spec cases. `./zn trace R0163 --check` passes (`ok: R0163`).

No new findings.

## Code mode checks
- **Correctness**: Pass. `z-nile/engine/main.luau:5461-5469` removes `require("./modelcmd").guard("done", raft.id)` from `cmd.done`, `z-nile/engine/modelguard.luau:1-38` removes `done` from `ACTIVITY` and `LABEL` and updates the header comment, and `AGENTS.md:7` and `z-nile/skills/zz-rules/SKILL.md:186` exclude `done` from the guarded interactive agy command list while keeping `status <id> preparing`, `status <id> prepared`, `commit`, and `finish` guarded. Verified by running `./zn check c0479` (PASS: 1/1 criteria passed), `./zn trace R0163 --check` (`ok: R0163`), and `z-nile/check.sh --affected` (PASS: 1730 passed, 0 failed across 235 spec files, 167.0s).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` is empty.
- **Weak tests**: Pass. Round-1 F1 and F2 are resolved; both unit/table checks and end-to-end `cmd.done` fixture checks cover model mismatch, missing transcript, unset app data dir, clashing session variables, and the documentation clauses.
- **Design adherence**: Pass. Matches `c0479.md`'s design and implementation steps, with every changed file listed in Touched modules.
- **Architecture rules (`zz-arch`)**: Pass. `--!strict` is on line 1 of every touched Luau file, requires in specs use aliases (`@znile`, `@tests`), and the pure/edge split between `modelguard.luau` and `main.luau` is preserved.
- **Performance**: Pass. Removing the guard call from `cmd.done` removes work on the landing path, and the new `trackerfix.new("c0479-done-exempt", ...)` spec case uses the cloned fixture template.
- **Repository safety**: Pass. No guard files (`fence.luau`, `fence.sh`, `git-hooks/`, `ac.sh`, `repo-fence.spec.luau`) were touched; `z-nile/tests/tooling/modelguard.spec.luau` uses a unique `.cache/c0479-done-exempt` fixture through `trackerfix.new` / `fixture.git` / `trackerfix.tr` with `origin` removed and read-only `git rev-parse --show-toplevel` for documentation assertions.
- **Everything in the first round**: Pass. All round-1 findings were verified and closed, and the round-1 changes introduced no new defects.
- **Lessons**: Pass. `z-nile/.tracker/rafts/active/R0163/harvest.md` covers F1 (`zz-test/pin-fail-safes-where-they-act`), F2 (`z-design/spec-design-correspondence`), and F3 (`one-off: ...`); `./zn lessons --check` and `./zn lessons --uncovered R0163` pass (`harvest: every finding is covered`).
- **Ruling line in the diff**: Pass. No `shipped:` or `Ruled (user, ...)` lines were added in the diff.
- **Bounded commands**: Pass. No unbounded commands, background jobs, or bare `lune run` probes were added in the diff.
- **Regressions and Overrides**: Pass. The three edited promoted specs (`z-nile/tests/acceptance/f0459/{delegation-docs,guard-commands,modelguard}.spec.luau`) are all named on `c0479.md:53`'s `Overrides:` line, and `c0479` is `type: chore`.

## Unreviewed design audit (`c0479`)
- **Guesses**: `c0479/guesses.md` records `G1` (design risk) and `G2` (round-1 fixes); no unrecorded judgement calls appear in the diff.
- **Scope fidelity**: `c0479.md`'s title, Problem, Non-goals, and Solution match `./zn capture c0479` verbatim, and every captured outcome (`P1`, `P2`, `S1`, `S2`, `AC1`) is proved by `z-nile/tests/tooling/modelguard.spec.luau` and traced in `trace.md`.
- **Risk and escalation assessment**: `c0479`'s design and tests are complete and self-consistent (`c0479`'s `risk:` was set to `normal` in `51a5e9b79` per owner request to run this round-2 final review after round 1). No risk escalation is needed.

## Judged criteria (final mode)
- None (c0479 has no Judged criteria).

Verdict: approve
