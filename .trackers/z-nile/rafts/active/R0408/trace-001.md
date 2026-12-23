# Trace: R0408

Commit: b1d7b2d811b0d849f9abfe20b3d939ca13d83c1e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0324:P1: Two gaps in the idea step found by c0306's capture (2026-11-13). (1) ./zn idea on an issue that already had a Problem (c0306, carried from the retired c0261) drafted a new Problem and dropped its four 'Decided with the user' lines and its carried-from note; the decisions survived only as Solution bullets and in ./zn capture, and the prep restored them by hand. The idea run should keep every Decided and Scope decision line and the carried text of the document it starts from. (2) z-ticket steps 4 and 6 say to land the idea's files with ./zn land, but land refuses them ('not a capture change: ... changes idea:'), and after the idea's PR it also refuses the spend-only capture record ('a capture's spend record belongs to an issue document this land changes'); the idea goes by PR and the spend rides with the prep (lesson z-ticket/land-a-challenged-idea). Land should accept the idea's files and the capture spend, or z-ticket should say the PR path. |  |  |  |
| c0324:AC1: `zn idea` passes existing Decided, Scope decision, and carried-from lines to the author, preserves them verbatim in `## Problem` (ignoring fenced blocks), and fails without writing files if any is missing from `## Problem` even if present elsewhere or dropped in a revision. |  |  |  |
| c0324:AC2: worktree `zn land` accepts a challenged idea's files and records capture spend off `main` while refusing spend-only changes without an issue document. |  |  |  |
| c0324:AC3: touched Go packages pass `gofmt`, `go vet`, `sigguard`, and package tests. |  |  |  |
| c0324:AC4: none |  |  |  |
| c0324:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/idea/cmd.go |  |
| z-nile/go/internal/cmd/idea/idea.go |  |
| z-nile/go/internal/cmd/idea/idea_test.go |  |
| z-nile/go/internal/cmd/land/land_test.go |  |
