# Review 001: R0289 (final mode)
Inputs: commit 72bddc24af5ffa0ca35b1d31b59f000fe123b36e (code commit 9666f9a6e911c3d9dc1e506e9a3ed60208485e8e); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0289/R0289.md`, `check.sh`, `trace.md`; `.trackers/z-nile/issues/active/c0528/c0528.md`, `check.sh`, `guesses.md`, `approval.md`; `./zn capture c0528`; `z-nile/engine/dispatch.luau`; `z-nile/skills/{zz-execute,z-work,zz-rules}/SKILL.md`; `z-nile/tests/tooling/three-alternatives.spec.luau`.

### F1 [medium] `assertImmediateStopsPreserved` has a vacuous `"red"` check and never asserts `"stop immediately"`
Where: `z-nile/tests/tooling/three-alternatives.spec.luau:38-42` (and `z-nile/tests/tooling/three-alternatives.spec.luau:53-57`)
Evidence: `assertImmediateStopsPreserved` checks:
```lua
has(text, "REPOSITORY CHANGED", where)
has(string.lower(text), "credential", where)
has(string.lower(text), "red", where)
```
Because `"red"` is a literal substring of `"credential"` (`c-red-ential`), `has(string.lower(text), "red", where)` is strictly implied by `has(string.lower(text), "credential", where)` and can never fail independently. In addition, `assertImmediateStopsPreserved` never checks `"stop immediately"`. Deleting `and red \`main\`` and `"stop immediately"` from `z-nile/skills/z-work/SKILL.md:14`, `z-nile/skills/zz-rules/SKILL.md:249`, and `z-nile/engine/dispatch.luau:283` (and deleting `"stop immediately"` from `z-nile/skills/zz-execute/SKILL.md:117`) still passes all 4 cases in `three-alternatives.spec.luau` and `AC1`. Separately, the `z-work` case (`:53-57`) searches the entire `z-work/SKILL.md` file rather than step 5's blocking rule.
Critique: `c0528:AC1` explicitly requires verifying "while preserving credential, tripwire (`REPOSITORY CHANGED`), and red-main immediate-stop rules." A tempting minimal fix is changing `"red"` to `"red "` (with a trailing space), which still matches unrelated words ending in `red` (e.g., `"required "`, `"recorded "`) and still omits `"stop immediately"`.
Consequences: Tightening `assertImmediateStopsPreserved` to require `"red \`main\`"` and `"stop immediately"` (and scoping the `z-work` case to step 5's line) pins the exact immediate-stop clause already written in all four files (`Missing credentials, \`REPOSITORY CHANGED\` tripwires, and red \`main\` stop immediately.`). No production or skill file needs to change, and no other spec is affected; only `z-nile/tests/tooling/three-alternatives.spec.luau` changes.
Recommendation: In `z-nile/tests/tooling/three-alternatives.spec.luau`, replace `has(string.lower(text), "red", where)` in `assertImmediateStopsPreserved` with `has(string.lower(text), "red `main`", where)` and `has(string.lower(text), "stop immediately", where)`, and scope the `z-work` case to step 5 (e.g., matching `\n5%. [^\n]+` in `z-work/SKILL.md`). Confirm that temporarily deleting `and red \`main\`` or `stop immediately` from any of the four target files fails its case.
Erred: zz-test
Upstream: none

## Code mode checks
- **Correctness**: All four target files (`z-nile/engine/dispatch.luau:283`, `z-nile/skills/zz-execute/SKILL.md:117,123`, `z-nile/skills/z-work/SKILL.md:14`, `z-nile/skills/zz-rules/SKILL.md:249`) implement the required wording clearly and without syntax errors. `z-nile/check.sh --affected` passes (`26 passed, 0 failed, 6 spec files`, `GATE PASSED (affected)`), `./zn check c0528` passes (`1/1 criteria passed`), and `./zn trace R0289 --check` passes (`ok: R0289`).
- **Sequestration**: Pass (`git diff --find-renames=100% --name-status origin/main...HEAD` on all sequestered `check.sh` and `acceptance/**` paths is empty).
- **Weak tests**: Fail (see F1).
- **Design adherence**: Pass. Matches `c0528.md` Short note and captured Problem/Non-goals/Solution; leaves immediate-stop rules intact and adds no runtime LLM-prose linting.
- **Architecture rules**: Pass (`--!strict` first line, alias-only requires in `three-alternatives.spec.luau`, `dispatch.prompt` remains pure over `PromptInput`).
- **Performance**: Pass (single prompt string edit).
- **Repository safety**: Pass (`three-alternatives.spec.luau` is read-only over the checkout, writes nothing, touches no guards, and spawns no processes other than `git rev-parse --show-toplevel`).
- **Everything in the first round**: Full diff, trace, design, and tests reviewed.
- **Lessons**: `./zn lessons dispatch skill spec review easy trace` returned `(none)`; no repeated lesson defects.
- **Ruling line**: Pass (none added in diff).
- **Bounded commands**: Pass (no unbounded probes, loops, or background commands in diff).
- **Regressions and Overrides**: Pass (`Overrides: none`; no promoted acceptance specs modified).
- **Mutants**: Exempt (`c0528` is `risk: easy`).
- **Comprehension goldfish**: Pass (all captured outcomes and non-goals satisfied end to end).
- **Evidence verification**: Pass (Verification log matches observed runs and `spend.d`).
- **Code simplification**: Pass (minimal, direct edits with no unnecessary abstraction).

## Unreviewed easy design check (`c0528`)
- `c0528` (`risk: easy`, approved in `approval.md`) matches its capture (`./zn capture c0528`) verbatim in Problem, Non-goals, and Solution, and edits only the five files listed in `### Short note` with no guard, gate, or data-move changes. No `Level:` raise is needed.

## Judged criteria (final mode)
none

Verdict: changes
