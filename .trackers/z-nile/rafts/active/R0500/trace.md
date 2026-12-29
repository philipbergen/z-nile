# Trace: R0500

Commit: 483b742f84fd0dc70b0495e6d9b8d8c0b4efa804

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0372:P1: Nomenclature (user, 2026-11-15): "along the way there are many merges and the final one that actually merges an implementation we will use meta's 'land' terminology. Please update all the right places". Today z-nile says 'land' for any merge to main: a capture (./zn land, 'tracker: new'), a prep PR, a rafting PR, 'Landing a change' in zz-rules, and the raft's implementation PR alike. What should happen: 'land' (lands, landed, landing) names only the final merge of a raft's implementation into main (what ./zn done completes); every other merge to main (capture, idea, prep, rafting, scope and tracker-state PRs) is called a merge. The skills (13 files use the word today), z-nile/README.md, AGENTS.md, the templates, the command usage and messages of ./zn, and the board say it that way, with one short definition of both words in zz-rules. Open for the idea: whether the ./zn land command, which publishes a capture, is renamed (a guess to put to the user: yes, with the old name kept as an alias that prints the new one), and whether the 111 lesson files that use the word are rewritten or left as history. |  |  |  |
| c0372:AC1: zz-rules defines land and merge and renames Landing a change to Merging a change |  |  |  |
| c0372:AC2: AGENTS.md, SETUP.md, README, check.sh, templates, live.js, and z-nile skills use ./zn publish and reserve land for implementation merges |  |  |  |
| c0372:AC3: ./zn publish is registered and documented while ./zn land stays a compatibility alias naming publish |  |  |  |
| c0372:AC4: capture publish and legacy land alias succeed with merged wording and missing stage says publish |  |  |  |
| c0372:AC5: the 10 c0372-owned porttest and c0594 golden files match byte-for-byte with updated publish and merged wording |  |  |  |
| c0372:AC6: none |  |  |  |
| c0372:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js |  |
| z-nile/check.sh |  |
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/conflicts_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_b3.go |  |
| z-nile/go/cmd/zn/wave_b3_test.go |  |
| z-nile/go/cmd/zn/wave_ported_test.go |  |
| z-nile/go/internal/cmd/approve/plumbing.go |  |
| z-nile/go/internal/cmd/closecmd/closecmd.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/dispatch/broker.go |  |
| z-nile/go/internal/cmd/dispatch/brokerland.go |  |
| z-nile/go/internal/cmd/dispatch/gitguard.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/guess/guess.go |  |
| z-nile/go/internal/cmd/idea/cmd.go |  |
| z-nile/go/internal/cmd/land/land.go |  |
| z-nile/go/internal/cmd/land/land_test.go |  |
| z-nile/go/internal/cmd/land/scope.go |  |
| z-nile/go/internal/cmd/land/staged.go |  |
| z-nile/go/internal/cmd/land/staged_test.go |  |
| z-nile/go/internal/cmd/stage/stage.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/cmd/status/status.go |  |
| z-nile/go/internal/cmd/work/fanout.go |  |
| z-nile/go/internal/cmd/work/fanout_run.go |  |
| z-nile/go/internal/cmd/work/fanout_test.go |  |
| z-nile/go/internal/cmd/work/testdata/decisions.jsonl |  |
| z-nile/go/internal/cmd/work/workpick.go |  |
| z-nile/go/internal/dispatch/chain.go |  |
| z-nile/go/internal/dispatch/prompt.go |  |
| z-nile/go/internal/porttest/port_cases_run_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-land__a-design.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-land__behind.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-land__capture.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-land__message.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-land__red-gate.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-land__refused.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt |  |
| z-nile/tests/acceptance/c0594/golden-land__a-design.txt |  |
| z-nile/tests/acceptance/c0594/golden-land__behind.txt |  |
| z-nile/tests/acceptance/c0594/golden-land__capture.txt |  |
| z-nile/tests/acceptance/c0594/golden-land__message.txt |  |
| z-nile/tests/acceptance/c0594/golden-land__red-gate.txt |  |
| z-nile/tests/acceptance/c0594/golden-land__refused.txt |  |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go |  |
| z-nile/tests/acceptance/f0618/ac3_approve_test.go |  |
| z-nile/tests/acceptance/f0618/ac6_dispatch_test.go |  |
| z-nile/tests/acceptance/f0618/ac7_hygiene_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
