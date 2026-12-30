# Trace: R0596

Commit: 874c7f49f69276208a6c63941ce9c71beb2adeee

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0856:P1: Add sanctioned ruling path for status preparing vs publish --prep and narrow idea-review first-incident rule |  |  |  |
| d0856:AC1: trackerfmt.ApplyOpenRule and trackerfmt.ValidateOpenRuleEdit insert and strictly validate a single Ruled (user, YYYY-MM-DD): line inside an existing unruled bullet under ## Open to the human |  |  |  |
| d0856:AC2: publish.GuardOptions.ValidateOpenRule fails closed when nil, authorizes open backlog issue edits when handled, and refuses active/done/retired and closed issue paths |  |  |  |
| d0856:AC3: zn rule is registered, sorted, dispatched, conflict-refused, documented in usage, blocked by boundcmd outside --help, and refuses ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, and non-TTY stdin |  |  |  |
| d0856:AC4: human-terminal zn rule publishes a single Ruled line onto origin/main without requiring prepared-* or editing status:/design:, leaves origin/main untouched on refusals, and unblocks zn status preparing |  |  |  |
| d0856:AC5: none |  |  |  |
| d0856:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/conflicts_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_b.go |  |
| z-nile/go/internal/boundcmd/boundcmd.go |  |
| z-nile/go/internal/boundcmd/boundcmd_test.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/rule/rule.go |  |
| z-nile/go/internal/cmd/rule/rule_test.go |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/publish/publish_test.go |  |
| z-nile/go/internal/trackerfmt/openrule.go |  |
| z-nile/go/internal/trackerfmt/openrule_test.go |  |
