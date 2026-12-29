# Trace: R0500

Commit: 483b742f84fd0dc70b0495e6d9b8d8c0b4efa804

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0372:P1: Nomenclature (user, 2026-11-15): "along the way there are many merges and the final one that actually merges an implementation we will use meta's 'land' terminology. Please update all the right places". Today z-nile says 'land' for any merge to main: a capture (./zn land, 'tracker: new'), a prep PR, a rafting PR, 'Landing a change' in zz-rules, and the raft's implementation PR alike. What should happen: 'land' (lands, landed, landing) names only the final merge of a raft's implementation into main (what ./zn done completes); every other merge to main (capture, idea, prep, rafting, scope and tracker-state PRs) is called a merge. The skills (13 files use the word today), z-nile/README.md, AGENTS.md, the templates, the command usage and messages of ./zn, and the board say it that way, with one short definition of both words in zz-rules. Open for the idea: whether the ./zn land command, which publishes a capture, is renamed (a guess to put to the user: yes, with the old name kept as an alias that prints the new one), and whether the 111 lesson files that use the word are rewritten or left as history. | .trackers/z-nile/issues/active/c0372/c0372.md:51-57 | .trackers/z-nile/issues/active/c0372/check.sh:73-77 | z-nile/go/cmd/zn/commands.go:57, z-nile/go/cmd/zn/main.go:70, z-nile/go/cmd/zn/wave_b3.go:31, z-nile/go/internal/cmd/land/land.go:106, z-nile/app/live.js:735, z-nile/check.sh:10 (docs and skills updated in AGENTS.md, SETUP.md, z-nile/README.md, z-nile/templates/issue/doc.md, and z-nile/skills; see final review F1-F3 for remaining gaps) |
| c0372:AC1: zz-rules defines land and merge and renames Landing a change to Merging a change | .trackers/z-nile/issues/active/c0372/c0372.md:52-53 | .trackers/z-nile/issues/active/c0372/check.sh:73 | z-nile/tests/acceptance/f0618/ac7_hygiene_test.go:114 (primary text edits in z-nile/skills/zz-rules/SKILL.md under `## Merging a change`, excluded from Source files) |
| c0372:AC2: AGENTS.md, SETUP.md, README, check.sh, templates, live.js, and z-nile skills use ./zn publish and reserve land for implementation merges | .trackers/z-nile/issues/active/c0372/c0372.md:54, .trackers/z-nile/issues/active/c0372/c0372.md:88-96 | .trackers/z-nile/issues/active/c0372/check.sh:74 | z-nile/check.sh:10, z-nile/app/live.js:735 (doc and skill edits in AGENTS.md, SETUP.md, z-nile/README.md, z-nile/templates/issue/doc.md, and z-nile/skills; see final review F3 for missed non-done land phrases) |
| c0372:AC3: ./zn publish is registered and documented while ./zn land stays a compatibility alias naming publish | .trackers/z-nile/issues/active/c0372/c0372.md:55-56, .trackers/z-nile/issues/active/c0372/c0372.md:60-68 | .trackers/z-nile/issues/active/c0372/check.sh:75 | z-nile/go/cmd/zn/commands.go:57, z-nile/go/cmd/zn/main.go:70, z-nile/go/cmd/zn/wave_b3.go:31, z-nile/go/internal/cmd/land/land.go:106 |
| c0372:AC4: capture publish and legacy land alias succeed with merged wording and missing stage says publish | .trackers/z-nile/issues/active/c0372/c0372.md:68-71 | .trackers/z-nile/issues/active/c0372/check.sh:76 | z-nile/go/internal/cmd/land/land.go:106, z-nile/go/internal/cmd/land/land.go:545, z-nile/go/internal/cmd/land/staged.go:47, z-nile/go/internal/cmd/land/staged.go:273 |
| c0372:AC5: the 10 c0372-owned porttest and c0594 golden files match byte-for-byte with updated publish and merged wording | .trackers/z-nile/issues/active/c0372/c0372.md:85-86 | .trackers/z-nile/issues/active/c0372/check.sh:77 | z-nile/go/internal/porttest/testdata/port/golden-land__capture.txt:6, z-nile/tests/acceptance/c0594/golden-land__capture.txt:6, z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt:17, z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt:17 |
| c0372:AC6: none | .trackers/z-nile/issues/active/c0372/c0372.md:247-248 (vacuous: empty Judged criteria list "none"; not a criterion, derived mechanically by zn trace) | .trackers/z-nile/issues/active/c0372/check.sh:79 (vacuous: no Judged criterion to test; finish ends Checked criteria) | z-nile/go/cmd/zn/commands.go:57 (vacuous: no Judged criterion to implement) |
| c0372:AC7: none | .trackers/z-nile/issues/active/c0372/c0372.md:250-251 (vacuous: empty Observed criteria list "none"; not a criterion, derived mechanically by zn trace) | .trackers/z-nile/issues/active/c0372/check.sh:79 (vacuous: no Observed criterion to test; finish ends Checked criteria) | z-nile/go/cmd/zn/commands.go:57 (vacuous: no Observed criterion to implement) |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js | c0372:P1, c0372:AC2 |
| z-nile/check.sh | c0372:P1, c0372:AC2 |
| z-nile/go/cmd/zn/commands.go | c0372:P1, c0372:AC3 |
| z-nile/go/cmd/zn/conflicts_test.go | c0372:AC3 (classifies publish in TestEveryNativeCommandClassified) |
| z-nile/go/internal/cmd/stateutil/render.go | c0372:AC3 (UsageText publish/merge wording) |
| z-nile/go/internal/cmd/work/fanout.go | c0372:AC3 (zn publish -m wording) |
| z-nile/go/internal/cmd/work/fanout_run.go | c0372:AC3 (zn publish --capture invocation) |
| z-nile/go/internal/cmd/work/fanout_test.go | c0372:AC3 (expects zn publish --capture) |
| z-nile/go/cmd/zn/commands_test.go | c0372:AC3 |
| z-nile/go/cmd/zn/main.go | c0372:P1, c0372:AC3 |
| z-nile/go/cmd/zn/wave_b3.go | c0372:P1, c0372:AC3 |
| z-nile/go/cmd/zn/wave_b3_test.go | c0372:AC3 |
| z-nile/go/cmd/zn/wave_ported_test.go | c0372:AC3 |
| z-nile/go/internal/cmd/approve/plumbing.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/closecmd/closecmd.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/dispatch/broker.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/dispatch/brokerland.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0372:AC3 |
| z-nile/go/internal/cmd/guess/guess.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/idea/cmd.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/land/land.go | c0372:P1, c0372:AC3, c0372:AC4 |
| z-nile/go/internal/cmd/land/land_test.go | c0372:AC3, c0372:AC4 |
| z-nile/go/internal/cmd/land/scope.go | c0372:P1, c0372:AC4 |
| z-nile/go/internal/cmd/land/staged.go | c0372:P1, c0372:AC4 |
| z-nile/go/internal/cmd/land/staged_test.go | c0372:AC4 |
| z-nile/go/internal/cmd/stage/stage.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | c0372:P1, c0372:AC4 |
| z-nile/go/internal/cmd/status/status.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/work/testdata/decisions.jsonl | c0372:P1, c0372:AC3 |
| z-nile/go/internal/cmd/work/workpick.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/dispatch/chain.go | c0372:P1, c0372:AC3 |
| z-nile/go/internal/dispatch/prompt.go | c0372:P1, c0372:AC3, c0372:AC5 |
| z-nile/go/internal/porttest/port_cases_run_test.go | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__a-design.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__behind.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__capture.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__message.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__red-gate.txt | c0372:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__refused.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-land__a-design.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-land__behind.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-land__capture.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-land__message.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-land__red-gate.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/golden-land__refused.txt | c0372:AC5 |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go | c0372:AC5 |
| z-nile/tests/acceptance/f0618/ac3_approve_test.go | c0372:P1, c0372:AC3 |
| z-nile/tests/acceptance/f0618/ac6_dispatch_test.go | c0372:P1, c0372:AC3, c0372:AC5 |
| z-nile/tests/acceptance/f0618/ac7_hygiene_test.go | c0372:AC1, c0372:AC2 |
| z-nile/tests/lib/cachepaths.luau | c0372:AC3 |
