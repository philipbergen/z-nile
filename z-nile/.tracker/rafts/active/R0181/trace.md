# Trace: R0181

Commit: d0a6ad7350c768d697f3c9c42023e0295d8f147c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0460:P1: z-design step 3 has the designer write a `### Rules and mutants` table inside the hashed `## Test plan`, and step 4's mutation check runs that table on a prep prototype before any real code exists (`z-nile/skills/z-design/SKILL.md:39`, `:56`). |  |  |  |
| c0460:P2: After prep, no step records whether a mutant was killed against the built code: `zz-execute` never mentions mutants, `zz-review` audits the prep table only in design mode's item 0 (`z-nile/skills/zz-review/SKILL.md:92`, under `## Design mode` at `:88`), and code mode (`:115`–`:129`) has no mutant step at all. |  |  |  |
| c0460:P3: z-design's acceptance-spec rule says only "Require only through aliases" (`z-nile/skills/z-design/SKILL.md:51`), so z-nile's sequestered specs pin internal engine modules: at `c530e048b`, `git grep -n 'require("@znile/engine/' c530e048b -- 'z-nile/.tracker/issues/**/acceptance/**' / wc -l` prints 274. |  |  |  |
| c0460:S1: z-design step 4 says that an acceptance spec under `z-nile/.tracker/issues/<id>/acceptance/` may require only `@tests/lib/*` and `@lune/*`, and reaches z-nile's behaviour only through `./zn` or `lune run` commands and the files they read and write; in any such spec written after this lands, a `grep 'require("@'` finds no other alias. |  |  |  |
| c0460:S2: z-design drops the Rules and mutants step and the mutation check, and the issue template's `## Test plan` ends with the line `Mutants: mutants.md` instead of a `### Rules and mutants` subsection; z-design step 3 tells the designer of a ticket captured earlier to replace its `### Rules and mutants` subsection, which has no rows, with that line, so every ticket designed after this lands carries `Mutants: mutants.md` and no `### Rules and mutants` heading. |  |  |  |
| c0460:S3: `zz-execute` Phase 2 gains a step for a layer whose ticket carries `Mutants: mutants.md`, run once the layer's specs are green: apply each behavioural rule's mutant to the built code, run a spec case that must fail on an assertion, and write one row per rule (`rule / spec :: case / mutant / result`) to `<issue-dir>/mutants.md`, with `result` set to `killed` or `survived`. |  |  |  |
| c0460:S4: When a mutant survives the acceptance case, the executor writes a case in the layer's own specs under the project's `tests/` (never in the sequestered `acceptance/` folder) that kills it, and names that case in the row; a row ends `killed` or the layer does not finish. |  |  |  |
| c0460:S5: `mutants.md` sits outside the five sections `contract.luau` hashes (`Problem`, `Solution`, `Design`, `Acceptance criteria`, `Test plan`), so writing it leaves the ticket's approval hash unchanged, and a spec pins that. |  |  |  |
| c0460:S6: `./zn finish <issue>` refuses a layer only when its ticket's `## Test plan` carries `Mutants: mutants.md`, its `risk:` is not `easy`, the layer's commits change at least one file other than `.md` and `*.spec.luau` files, and `mutants.md` is missing, has no row, or has a row whose result is not `killed`; any other ticket is never refused for `mutants.md`, and a spec pins each of those cases. |  |  |  |
| c0460:S7: `zz-review` design mode's item 0 audits a `### Rules and mutants` table only when it has at least one row. For a ticket carrying `Mutants: mutants.md`, it checks only that the Design names its behavioural rules. |  |  |  |
| c0460:S8: `zz-review` code mode gains a step that audits the layer's `mutants.md` when the ticket carries `Mutants: mutants.md`; a missing row, a spec case that can't fail, or a plausible mutant nobody listed is a finding. The step's text names `mutants.md` and never "Rules and mutants", so `z-nile/tests/acceptance/c0043/review-skill.spec.luau:47` stays green. |  |  |  |
| c0460:S9: The ticket's `Overrides:` line names the two promoted cases this turns red, `z-nile/tests/acceptance/c0043/ticket-prep.spec.luau:28` (step 3 asks for the table) and `z-nile/tests/acceptance/c0043/table.spec.luau:11` (the template has `### Rules and mutants` after Test plan), and z-design's override rule handles them: a chore narrows them first, so that the template case asserts that `## Test plan` ends with `Mutants: mutants.md`, and the step 3 case asserts that step 3 asks for that line. |  |  |  |
| c0460:AC1: `./zn finish` refuses a layer whose ticket's Test plan carries `Mutants: mutants.md` (the line `./zn new issue` renders), whose risk is not easy and that changes a file other than `.md`, `*.spec.luau` and `.tracker/` ones, when `mutants.md` is missing, has no row or has a row not `killed`, and refuses a misformatted `Mutants:` line; it never refuses an easy ticket, a docs-only layer or a ticket without the line, and writing `mutants.md` leaves the approval hash unchanged. |  |  |  |
| c0460:AC2: the issue template ends `## Test plan` with `Mutants: mutants.md` and has no `### Rules and mutants`; z-design asks for the line and the acceptance-require rule and drops the mutation check; zz-execute Phase 2 has the `mutants.md` step with `killed` and `survived`; zz-review audits the table only with rows and audits `mutants.md` in code checks. |  |  |  |
| c0460:AC3: no acceptance file of c0460, or of any z-nile ticket whose Test plan carries `Mutants: mutants.md`, requires an alias other than `@tests/lib/*` or `@lune/*`, in any spelling of `require`. |  |  |  |
| c0460:AC4: none |  |  |  |
| c0460:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| pickman/tests/lib/fakeengine.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/mutants.luau |  |
| z-nile/engine/work.luau |  |
| z-nile/tests/lib/engine.luau |  |
