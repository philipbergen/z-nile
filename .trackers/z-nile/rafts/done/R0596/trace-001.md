# Trace: R0596

Commit: b0394620b12aa4137cde4678ab1ac111f1be170f

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0856:P1: Add sanctioned ruling path for status preparing vs publish --prep and narrow idea-review first-incident rule | .trackers/z-nile/issues/active/d0856/d0856.md:26 | .trackers/z-nile/issues/active/d0856/check.sh:54 | z-nile/go/internal/cmd/rule/rule.go:79 |
| d0856:AC1: trackerfmt.ApplyOpenRule and trackerfmt.ValidateOpenRuleEdit insert and strictly validate a single Ruled (user, YYYY-MM-DD): line inside an existing unruled bullet under ## Open to the human | .trackers/z-nile/issues/active/d0856/d0856.md:60 | .trackers/z-nile/issues/active/d0856/check.sh:48 | z-nile/go/internal/trackerfmt/openrule.go:46 |
| d0856:AC2: publish.GuardOptions.ValidateOpenRule fails closed when nil, authorizes open backlog issue edits when handled, and refuses active/done/retired and closed issue paths | .trackers/z-nile/issues/active/d0856/d0856.md:69 | .trackers/z-nile/issues/active/d0856/check.sh:50 | z-nile/go/internal/publish/guard.go:965 |
| d0856:AC3: zn rule is registered, sorted, dispatched, conflict-refused, documented in usage, blocked by boundcmd outside --help, and refuses ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, and non-TTY stdin | .trackers/z-nile/issues/active/d0856/d0856.md:82 | .trackers/z-nile/issues/active/d0856/check.sh:52 | z-nile/go/cmd/zn/commands.go:78 |
| d0856:AC4: human-terminal zn rule publishes a single Ruled line onto origin/main without requiring prepared-* or editing status:/design:, leaves origin/main untouched on refusals, and unblocks zn status preparing | .trackers/z-nile/issues/active/d0856/d0856.md:73 | .trackers/z-nile/issues/active/d0856/check.sh:54 | z-nile/go/internal/cmd/rule/rule.go:79 |
| d0856:AC5: none | .trackers/z-nile/issues/active/d0856/d0856.md:163 | .trackers/z-nile/issues/active/d0856/check.sh:54 | z-nile/go/internal/cmd/rule/rule.go:79 |
| d0856:AC6: none | .trackers/z-nile/issues/active/d0856/d0856.md:166 | .trackers/z-nile/issues/active/d0856/check.sh:54 | z-nile/go/internal/cmd/rule/rule.go:79 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | d0856:AC3 |
| z-nile/go/cmd/zn/commands_test.go | d0856:AC3 |
| z-nile/go/cmd/zn/conflicts_test.go | d0856:AC3 |
| z-nile/go/cmd/zn/main.go | d0856:AC3 |
| z-nile/go/cmd/zn/wave_b.go | d0856:AC3 |
| z-nile/go/internal/boundcmd/boundcmd.go | d0856:AC3 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | d0856:AC3 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | d0856:AC3 |
| z-nile/go/internal/cmd/rule/rule.go | d0856:P1, d0856:AC3, d0856:AC4 |
| z-nile/go/internal/cmd/rule/rule_test.go | d0856:AC3, d0856:AC4 |
| z-nile/go/internal/publish/guard.go | d0856:AC2 |
| z-nile/go/internal/publish/publish_test.go | d0856:AC2 |
| z-nile/go/internal/trackerfmt/openrule.go | d0856:AC1 |
| z-nile/go/internal/trackerfmt/openrule_test.go | d0856:AC1 |
