# Trace: R0200

Commit: 60b70c3c4034fb78f7f297822e195a326a59a618

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0470:P1: Narrow the nine promoted specs that prepare fixture tickets (c0053 commands-claim, commands-prep, commands-start; c0116 claims, compact-record, issue-design, recombine; c0278 readers; f0399 land): each fixture ticket gets a plain Regression guard with Overrides: none and ACs matching its check.sh, so f0461's refusal at status prepared leaves them green |  |  |  |
| c0470:AC1: all nine promoted specs pass on the real engine. |  |  |  |
| c0470:AC2: all nine promoted specs pass against the `.cache/` stand-in enforcing `Overrides: none`, `(a)`, and no `## Test plan` list item or `E<n>` entry outside a comment. |  |  |  |
| c0470:AC3: all eight narrowed specs match their merge base with only the reviewed `c0470` hunks byte for byte, and `c0278/readers.spec.luau` stays untouched. |  |  |  |
| c0470:AC4: none |  |  |  |
| c0470:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
