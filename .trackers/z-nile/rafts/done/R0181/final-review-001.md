# Review 001: R0181 (final mode)
Inputs: commit `cc1b05c2c` (top layer finish `d0a6ad7350c768d697f3c9c42023e0295d8f147c`, branch `R0181/1/c0460`, stack base `37189862df83a193d338e34d1d4f2aa3fe1ce417`); `./zn sync --fetch`; `git diff origin/main...HEAD`; `z-nile/.tracker/rafts/active/R0181/{R0181.md,check.sh,trace.md,spend.md}`; `z-nile/.tracker/issues/active/c0460/{c0460.md,check.sh,guesses.md,design-review-001.md,design-review-002.md,design-review-003.md,harvest.md,results.txt}`; `z-nile/.tracker/issues/active/c0460/acceptance/{finish-mutants,skills-text,requires}.spec.luau`; `./zn capture c0460` (`72e115a8289a1219485ff0e50fa3cfc20aeca9af`); `z-nile/engine/{mutants,main,work}.luau`; `z-nile/templates/issue/doc.md`; `z-nile/skills/{z-design,zz-execute,zz-review}/SKILL.md`; `z-nile/tests/lib/engine.luau`; `z-nile/tests/tooling/{mutants,mutants-fixtures}.spec.luau`; `z-nile/tests/acceptance/c0043/{table,ticket-prep}.spec.luau`; `pickman/tests/lib/fakeengine.luau`; the 24 updated lesson files under `z-nile/skills/{z-design,zz-test}/lessons/` and `pickman/skills/pickman-arch/lessons/`.

## Traceability (`trace.md`)
- Filled `z-nile/.tracker/rafts/active/R0181/trace.md` from the committed skeleton at finish commit `d0a6ad7350c768d697f3c9c42023e0295d8f147c` for `c0460:P1`–`c0460:P3`, `c0460:S1`–`c0460:S9`, `c0460:AC1`–`c0460:AC5`, and all 5 changed source files (`pickman/tests/lib/fakeengine.luau`, `z-nile/engine/main.luau`, `z-nile/engine/mutants.luau`, `z-nile/engine/work.luau`, `z-nile/tests/lib/engine.luau`).
- Every claim row and source row passes mechanical verification in `./zn trace R0181 --check` against `d0a6ad7350c768d697f3c9c42023e0295d8f147c` (during the review run `origin/main` advanced past `37189862d` when `R0164` merged at `de58c7050`, so `./zn work next R0181` will run `./zn restack R0181` and repoint `trace.md`'s `Commit:` header before `./zn done R0181`, per `zz-review/not-stacked-is-main-moving`).
- `c0460:AC4: none` and `c0460:AC5: none` (derived from `### Judged: none` and `### Observed: none`) are explicitly marked vacuous in every cell (`zz-review/trace-cells-say-when-vacuous`).
- Multi-line or comma-containing spec case titles that `trace.luau`'s `::` parser splits on commas (`zz-review/trace-cells-cite-their-own-proof`) are named in prose in their test cells alongside single-line green cases from `results.txt`, and the two narrowed promoted specs (`z-nile/tests/acceptance/c0043/{table,ticket-prep}.spec.luau`, which `trace.luau` excludes from `## Source files` as test files and from `c0460` test cells as `c0043`'s acceptance specs) are documented below `## Source files`.

## Design review status and Level check
- `c0460` (`risk: normal`) has a passing 3-round design review (`z-nile/.tracker/issues/active/c0460/design-review-003.md`, `Verdict: approve`), and both low findings from round 3 (`design-review-003.md` F1 and F2) were incorporated into `c0460.md:59-60` and the delivered `z-nile/skills/{z-design,zz-execute}/SKILL.md`.
- Scope fidelity against `./zn capture c0460` (`72e115a8289a1219485ff0e50fa3cfc20aeca9af`): `c0460.md`'s title, `## Problem`, `## Non-goals`, and `## Solution` match the capture verbatim with zero dropped or narrowed outcomes.
- No `Level:` raise is warranted.

## Code mode checks (`git diff origin/main...HEAD`)
1. **Correctness**:
   - `z-nile/engine/mutants.luau` implements `LINE = "Mutants: mutants.md"`, `carries`, `rows`, `owed`, and `refusal` as a pure module over texts and data:
     - `carries` normalizes CRLF/CR, ignores ` ``` ` and `~~~` fenced blocks, accepts `Mutants: mutants.md` with an optional `- ` list marker, and returns `(false, "write exactly \`Mutants: mutants.md\`")` on near-miss `Mutants:` lines after stripping list markers, backticks, and `*`.
     - `rows` splits pipe-delimited rows while unescaping `\|` to `|`, skips separator rows (`^:?%-+:?$`) and headers (rows before the first separator, or row 1 when `rule`..`result` has no separator), and flags rows with `cells ~= 4` by setting `result = ""`.
     - `owed` returns `true` when at least one non-empty path is neither `.md`, `*.spec.luau`, nor under a `/.tracker/` path segment.
     - `refusal` exempts `rounds.level(risk) == "easy"` (treating invalid/unknown `risk` values as non-easy and therefore owed) and non-owed path lists (applying the same exemptions to near-miss `Mutants:` lines), and otherwise refuses near-miss lines, missing `mutants.md`, empty tables, rows with `cells ~= 4`, and rows with `result ~= "killed"`.
   - `z-nile/engine/main.luau:4320-4335` calls `mutants.refusal` in `cmd.finish` right after the `merge-base --is-ancestor` and `approval.refusal` checks and before `runCheck(issue)`.
   - `z-nile/engine/work.luau:353` adds `"Mutants"` to `work.CODE_CHECKS`.
   - Verified by running:
     - `./zn check c0460`: `3/3 criteria passed` (`AC1`, `AC2`, `AC3`).
     - `./zn promote-check R0181`: `2 passed, 0 failed, 1 spec files`, `promote-check OK`.
     - `./zn lessons --check`: `656 lessons, 4663 harvest entries, ok`.
     - `z-nile/check.sh --affected`: `GATE PASSED (affected)` — `stylua --check`, `selene` (`0 errors, 0 warnings`), `luau-lsp` (Roblox and Lune definitions), `rojo build`, `./zn skills --check`, `znlive`, `pickman` (`1467 passed, 0 failed, 218 spec files`), and `z-nile` (`1771 passed, 0 failed, 242 spec files`), wall time `217.2s`.
2. **Sequestration**:
   - `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` lists:
     - `A z-nile/.tracker/issues/active/c0460/acceptance/watch.txt`: generated by `./zn finish` from the layer's 4 changed `z-nile` Luau source files (`zz-review/finish-watch-is-generated`).
     - `M z-nile/.tracker/issues/active/c0460/acceptance/finish-mutants.spec.luau`: the 3-line fixture helper fix at lines 72–76 (inserting `risk: {c.risk}` after `design: ready` when `z-nile/templates/issue/doc.md` has no `risk:` line), which the executor stopped and escalated via `questions.md` Q1 and applied per the ruling in `answered-1.md` (Q1 Option A, recorded in `c0460.md:187`), and which `./zn approve c0460` will seal before `./zn done R0181`.
3. **Weak tests**:
   - `finish-mutants.spec.luau` drives `./zn` end-to-end across 15 fixture cases (real template arming, refusal before `check.sh`, header-only table, survived row among killed rows, unescaped pipe in cell, all-killed on an approved ticket leaving the approval hash intact, ticket without the line, 3 near-miss spellings, `risk: easy`, docs/specs/`.tracker` bookkeeping exemptions, and mixed code+doc / code+spec layers).
   - `skills-text.spec.luau`, `requires.spec.luau`, `mutants.spec.luau`, and `mutants-fixtures.spec.luau` test both positive and negative cases with no wall-clock or random dependencies and no internal `@znile/*` requires in `c0460/acceptance/`.
4. **Design adherence**:
   - Matches `c0460.md`'s Design (`:44-106`) and `R0181.md`'s Whole-raft design (`:27-45`). Applying `stripMutants` in `engine.empty` (`z-nile/tests/lib/engine.luau:147`) as well as `engine.copy` (`:90`) follows E4's documented fallback for clone-based fixture overlays (`c0460.md:112`, `R0181.md:51`), and the `finish-mutants.spec.luau` fixture helper fix is recorded in `c0460.md:187`.
5. **Architecture rules**:
   - `--!strict` is line 1 of every new and modified Luau file; `z-nile/engine/mutants.luau` is pure with reads at the edge in `z-nile/engine/main.luau`; `mutants.rows` is the single reader for `mutants.md`; `c0460/acceptance/*.spec.luau` require only `@tests/lib/*` and `@lune/*`; and all loops are bounded `for` loops.
6. **Performance**:
   - `mutants.refusal` does one in-memory pass over `## Test plan`, the layer's changed path list, and `mutants.md` once per `./zn finish`, spawning zero subprocesses.
7. **Judged criteria**:
   - None (`c0460.md:172-173` has `### Judged: none`).
8. **Repository safety**:
   - Checked against `zz-test` "Specs never touch the real repository" and its "Caught only by review" list: all fixture mutations run inside `trackerfix.new` or `{here}/.cache/c0460-mutants-fixtures` under `z-nile/.cache/`, `origin` is removed in `finish-mutants.spec.luau` fixtures, checkout reads from `TOP` are strictly read-only, and no guard (`fence.luau`, `fence.sh`, `z-nile/lib/git-hooks/`, `ac.sh`, `repo-fence.spec.luau`, `cachepaths.luau`) was touched.
9. **Everything in the first round**:
   - Audited all 47 changed files in `git diff origin/main...HEAD`; no findings remain.
10. **Lessons**:
    - Applied `zz-review` lessons (`finish-watch-is-generated`, `not-stacked-is-main-moving`, `trace-cells-cite-their-own-proof`, `trace-cells-say-when-vacuous`, `run-the-evidence-you-cite`). All 24 updated lesson files across `z-nile/skills/` and `pickman/skills/` pass `./zn lessons --check`.
11a. **A ruling line in the diff**:
    - No `shipped:` or `Ruled (user, ...)` line was added in `git diff origin/main...HEAD`.
11. **Bounded commands**:
    - No script, spec, `check.sh`, or skill instruction in the diff starts an unbounded process; `zz-execute/SKILL.md:39` explicitly specifies running spec cases via `lune run tests/run -- <spec>` and any other command through `./zn run --time`.
12. **Regressions and the Overrides check**:
    - The only promoted acceptance specs modified in `git diff origin/main...HEAD` are `z-nile/tests/acceptance/c0043/table.spec.luau` and `z-nile/tests/acceptance/c0043/ticket-prep.spec.luau`, both of which are named on `c0460.md:119`'s `Overrides:` line (`c0460` is `type: chore`). `z-nile/tests/acceptance/c0043/review-skill.spec.luau` and `z-nile/tests/acceptance/c0458/{docs,walk}.spec.luau` pass unchanged.
13. **Mutants**:
    - `c0460` was designed under the pre-`c0460` rules with a 30-row `### Rules and mutants` table (`c0460.md:129-163`) and does not carry `Mutants: mutants.md` (`c0460.md:130`), so it owes no `mutants.md`. All 30 rules and mutants in `c0460.md:132-163` are covered by the passing cases in `finish-mutants.spec.luau`, `skills-text.spec.luau`, `requires.spec.luau`, `mutants.spec.luau`, and `mutants-fixtures.spec.luau`.

## Judged criteria (final mode)
none

Verdict: approve
