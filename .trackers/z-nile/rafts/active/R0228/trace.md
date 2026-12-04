# Trace: R0228

Commit: a7becccf59ab2beec8b3f87ca21f800a3d0d59af

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0457:P1: The 26 registered skills in `z-nile/skills/` and `<project>/skills/` that are not aliases (all except `z-run` and `z-ticket`) each hold their own copy of the `## Lessons` text, and the 4 dispatch-step skills `z-idea`, `z-design`, `z-raft` and `z-code` each hold their own copy of the `## Headless (under `./zn dispatch`)` section, so changing either rule means making the same edit in up to 26 files. |  |  |  |
| c0457:P2: Four promoted specs require those copies word for word: `z-nile/tests/acceptance/c0111/skill-docs.spec.luau` (the Lessons paragraph in each non-alias skill), `z-nile/tests/acceptance/c0115/docs.spec.luau` test "every skill's lessons paragraph names the real folder" (three phrases inside each skill's `## Lessons`), `z-nile/tests/acceptance/c0136/docs.spec.luau` test "every skill's Lessons section has the same paragraph naming the step" (the "A lesson goes to the step that erred" line, the same in each non-alias skill and at least 14 of them), and `z-nile/tests/acceptance/c0117/docs.spec.luau` (the same Headless section, before Lessons, in each of the 4 dispatch-step skills). |  |  |  |
| c0457:S1: `z-nile/skills/zz-rules/SKILL.md` keeps the only full copy of the `## Lessons` text, including the "A lesson goes to the step that erred" paragraph and the three phrases c0115 checks for, and gains the only full copy of the `## Headless (under `./zn dispatch`)` section, placed before its `## Lessons` heading. |  |  |  |
| c0457:S2: Each of the other 25 non-alias skills keeps its `## Lessons` heading, and the only thing under it is one line telling the reader to read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. |  |  |  |
| c0457:S3: `z-idea`, `z-design`, `z-raft` and `z-code` keep their `## Headless (under `./zn dispatch`)` heading in the same place (after `## Guess mode` where that section exists, before `## Lessons`), and the only thing under it is one line telling a step run under `./zn dispatch` to read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before it does anything else in that step. |  |  |  |
| c0457:S4: The dispatcher's step prompt ("Read `<skillPath>` and follow it for <id>", `z-nile/engine/dispatch.luau:277`) stays as it is, so a dispatched step reaches the unattended rules (never guess a ruling, write `questions.md` and stop, never push to `main`) through the Headless pointer line in the skill it is told to read. |  |  |  |
| c0457:S5: No other skill gets any Headless text, the alias skills stay one line that hands over, and `./zn skills --check` does not change. |  |  |  |
| c0457:S6: `c0111/skill-docs.spec.luau`, the named test in `c0115/docs.spec.luau`, the named test in `c0136/docs.spec.luau` and `c0117/docs.spec.luau` are changed under explicit `Overrides:` lines, and no digest is added or changed for any of them. |  |  |  |
| c0457:S7: After the change, c0111, c0115 and c0136 each check that zz-rules' `## Lessons` holds the full text they check for now, and that each of the other 25 non-alias skills has a `## Lessons` heading whose only content is the pointer line naming `z-nile/skills/zz-rules/SKILL.md` and `## Lessons`. |  |  |  |
| c0457:S8: After the change, c0117 checks that zz-rules holds the full Headless section before its `## Lessons` heading, and that each of the 4 dispatch-step skills has the Headless heading before its Lessons heading, with the pointer line naming `z-nile/skills/zz-rules/SKILL.md` and `## Headless (under `./zn dispatch`)` as its only content. |  |  |  |
| c0457:S9: All four changed specs keep skipping the aliases as they do now, and `z-nile/tests/acceptance/f0399/docs.spec.luau` passes without any change because the Headless and Guess mode headings stay where they are. |  |  |  |
| c0457:AC1: `zz-rules`' `## Lessons` holds the full text (search sentence, "A lesson goes to the step that erred" paragraph, `(erred <skill>[, upstream <skill>])`, subagent bullet, real-folder rule, >1500 bytes). |  |  |  |
| c0457:AC2: each of the 25 other non-alias skills has a `## Lessons` heading whose only content is the exact Lessons pointer line. |  |  |  |
| c0457:AC3: `zz-rules` holds the one full `## Headless (under `./zn dispatch`)` section before its `## Lessons`, with `--mode <design/raft/final>`, the two self-references updated (`as the skill of your step says`, `(the Dispatch section above)`), and neither old self-reference nor retired `--mode <design/raft/code/stream>` left behind. |  |  |  |
| c0457:AC4: `z-idea`, `z-design`, `z-raft`, and `z-code` keep the `## Headless (under `./zn dispatch`)` heading before `## Lessons` (and after `## Guess mode` where present), and its only content is the exact Headless pointer line. |  |  |  |
| c0457:AC5: no non-alias skill other than `zz-rules` keeps the unattended rule, the review timeout sentence, or the "A lesson goes to the step that erred" paragraph under any heading; no skill outside the four dispatch steps and `zz-rules` has a `## Headless` heading; and the alias skills (`z-run`, `z-ticket`) stay one thin line with no `## ` section. |  |  |  |
| c0457:AC6: the five changed promoted specs (`c0111/skill-docs`, `c0115/docs`, `c0117/docs`, `c0136/docs`, `f0399/docs`), `c0191/docs`, `c0455/docs`, `c0458/docs`, and `c0460/requires` pass. |  |  |  |
| c0457:AC7: `./zn skills --check` passes. |  |  |  |
| c0457:AC8: none |  |  |  |
| c0457:AC9: none |  |  |  |

## Source files

| file | claims |
|---|---|
