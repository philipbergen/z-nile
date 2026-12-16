# Trace: R0314

Commit: 8cf1591d619d9bdeaf635902dacab368dd79b4d2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0636:P1: Narrow promoted acceptance specs (c0053/commands-claim, c0053/commands-prep, c0116/claims, c0116/docs, c0116/issue-design, c0116/plan-cli, c0116/recombine, c0522/new-status-close, c0552/record-spend) so status-stamp, claim, unblocked, and spend assertions accept either legacy origin/main + spend.d storage or f0617 refs/zn/state/* storage while keeping behavioral contracts pinned. |  |  |  |
| c0636:AC1: All nine promoted status/claim/spend specs match their whole-file narrowed pins with zero undeclared promoted-spec or runtime edits. |  |  |  |
| c0636:AC2: The nine narrowed promoted status/claim/spend specs pass on today's tooling. |  |  |  |
| c0636:AC3: none |  |  |  |
| c0636:AC4: none |  |  |  |

## Source files

| file | claims |
|---|---|
