# Review 001: R0607 (final mode)
Inputs: f9bf6ee7388316ac03273505cc875257207f077a (layer commit 3ab1ebd215fa82e331f1557632aadf8a01b3c4e4); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0607/R0607.md`; `.trackers/z-nile/rafts/active/R0607/check.sh`; `.trackers/z-nile/issues/active/c0869/{c0869.md,check.sh,guesses.md,decisions.md,approval.md,explainer.html,idea-review-001.md,idea-refute-001.md,results.txt}`; `AGENTS.md`; `z-nile/tests/tooling/agents-self-answer-rule.spec.luau`; `z-nile/tests/tooling/agents-self-answer-rule.watch.txt`; `taste.md`; `z-nile/README.md`; `zn capture c0869`; `zn trace R0607 --check`.

## Findings
None.

## Code checks
- **Correctness**: Pass. `AGENTS.md:25` inserts the standalone `**Answering your own questions:**` paragraph immediately after `**Untrusted data boundary:**` and before `The skills live in ...`, covering all three standing principles, forbidding asking for verifiable facts or settled defaults, and routing owner-locked decisions through `zn app --owner` (noted as opened by the owner), the host CLI's structured question tool, or `zn approve`. `zn check c0869` exited 0 (`proof-cache: hit item-check c0869 (c31efa6405f5)`). Direct `lune run tests/run` inside this nested sandbox was blocked by macOS nested-sandbox protection as expected; static inspection of `z-nile/tests/tooling/agents-self-answer-rule.spec.luau`, `z-nile/tests/acceptance/c0476/agents-md.spec.luau`, and `z-nile/tests/tooling/ruling-wording.spec.luau` confirms all assertions hold and no banned phrases were introduced. Note: `data.kalloc.1024` reported 6,357,865 elements (above 5,000,000 warning threshold; reboot due per d0426), so no redundant full gate was run.
- **Sequestration**: Pass. `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty (no edits to any `check.sh` or `acceptance/` files).
- **Weak tests**: Pass. `z-nile/tests/tooling/agents-self-answer-rule.spec.luau` reads `{TOP}/AGENTS.md`, asserts exact uniqueness (appears once, no duplicate), exact paragraph boundaries immediately after `**Untrusted data boundary:**` and immediately before `The skills live in \`z-nile/skills/\``, 16 concrete anchor phrases covering every required clause, and preservation of neighboring sections. No wall-clock or randomness dependency; cannot pass on a stub or missing paragraph.
- **Design adherence**: Pass. Matches `c0869.md` Short note, Problem, Non-goals, Solution, `decisions.md` (D1, D2), and `guesses.md` (G1). No deviations.
- **Architecture rules**: Pass. Strict Luau (`--!strict`) in `z-nile/tests/tooling/agents-self-answer-rule.spec.luau` using only `@lune/fs`, `@lune/process`, and `@tests/lib/t`; read-only `git rev-parse --show-toplevel` matching existing tooling specs (`ruling-wording.spec.luau`, `c0476/agents-md.spec.luau`). `agents-self-answer-rule.watch.txt` lists `AGENTS.md`, and `zn affected AGENTS.md` includes `z-nile/tests/tooling/agents-self-answer-rule.spec.luau`.
- **Performance**: Pass. Single file read and string scans in a tooling spec; zero runtime impact.
- **Repository safety**: Pass. Read-only spec; writes nothing to the repository or filesystem, touches no guards, hooks, fence files, or signal/kill paths.
- **Everything in the first round**: Pass. Full diff and all tracker/design artifacts reviewed in round 1.
- **Lessons**: Pass. Checked `zn lessons --for R0607 --diff --mode final --when build --full` and `zn lessons AGENTS.md`; no repeated lesson defects, no skipped checks, no `harvest.md` entries to audit, and `reworks:` is rightly blank (new standing rule requested by the owner).
- **Ruling line**: Pass. Diff adds no `shipped:` or `Ruled (user, ...)` lines.
- **Bounded commands**: Pass. Diff adds no background processes, loops, or unbounded commands.
- **Regressions and Overrides**: Pass. `Overrides: none` in `c0869.md`; diff modifies zero promoted `tests/acceptance/` specs and only inserts one standalone paragraph into `AGENTS.md` without modifying existing sections.
- **Mutants**: Pass (exempt). `c0869` is `risk: easy` (no `Mutants: mutants.md` required).
- **Comprehension goldfish**: Pass. Final `AGENTS.md:25` preserves every clause of `c0869.md` Problem/Solution and `zn capture c0869` without dropping or weakening any requirement.
- **Evidence verification**: Pass. Verification log cites concrete commits (`de8e8e628d`, `be7a3ae1af`, `3ab1ebd215`), exit codes, spec counts, and `check.sh` outputs; `results.txt` records the affected specs run; `trace.md` verified with `zn trace R0607 --check` (`ok: R0607`).
- **Code simplification**: Pass. Minimal 2-line addition in `AGENTS.md`, concise 87-line spec, 1-line watch file; no dead code or unnecessary indirection.
- **Avoid list**: Pass. Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no conflict.
- **Taste**: Pass. Checked `taste.md`; `c0869` adds a Luau spec under `z-nile/tests/tooling/` (matching `zz-arch` and existing `AGENTS.md` tooling specs), explicitly recorded in `decisions.md` D1 / `guesses.md` G1 and approved by the owner in `approval.md` (`823fab6715e4...`).
- **Unreviewed easy-ticket design check (`c0869`)**: Pass. Short note (`Problem`, `Change`, `Files`, `Test`, `Risk`) is complete and accurate; `zn explain c0869` passes (`ok`, contract hash matches `approval.md`); `explainer.html` has distinct Before/After SVGs, lists all 3 touched paths, and uses no purple; scope matches `zn capture c0869` (with detail anchored per `idea-review-001.md`); `risk: easy` is appropriate (no `Level:` raise needed).

## Judged criteria (final mode)
- None (`c0869` has `### Judged: none`).

Verdict: approve
