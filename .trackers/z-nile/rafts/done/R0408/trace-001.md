# Trace: R0408

Commit: b1d7b2d811b0d849f9abfe20b3d939ca13d83c1e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0324:P1: Two gaps in the idea step found by c0306's capture (2026-11-13). (1) ./zn idea on an issue that already had a Problem (c0306, carried from the retired c0261) drafted a new Problem and dropped its four 'Decided with the user' lines and its carried-from note; the decisions survived only as Solution bullets and in ./zn capture, and the prep restored them by hand. The idea run should keep every Decided and Scope decision line and the carried text of the document it starts from. (2) z-ticket steps 4 and 6 say to land the idea's files with ./zn land, but land refuses them ('not a capture change: ... changes idea:'), and after the idea's PR it also refuses the spend-only capture record ('a capture's spend record belongs to an issue document this land changes'); the idea goes by PR and the spend rides with the prep (lesson z-ticket/land-a-challenged-idea). Land should accept the idea's files and the capture spend, or z-ticket should say the PR path. | .trackers/z-nile/issues/active/c0324/c0324.md:37 | .trackers/z-nile/issues/active/c0324/check.sh:35, .trackers/z-nile/issues/active/c0324/check.sh:36 | z-nile/go/internal/cmd/idea/idea.go:60, z-nile/go/internal/cmd/idea/cmd.go:410, z-nile/go/internal/cmd/land/land_test.go:188 |
| c0324:AC1: `zn idea` passes existing Decided, Scope decision, and carried-from lines to the author, preserves them verbatim in `## Problem` (ignoring fenced blocks), and fails without writing files if any is missing from `## Problem` even if present elsewhere or dropped in a revision. | .trackers/z-nile/issues/active/c0324/c0324.md:48 | .trackers/z-nile/issues/active/c0324/check.sh:35 (`TestC0324AC1_IdeaPreservesProblemLines`) | z-nile/go/internal/cmd/idea/idea.go:60, z-nile/go/internal/cmd/idea/cmd.go:410 |
| c0324:AC2: worktree `zn land` accepts a challenged idea's files and records capture spend off `main` while refusing spend-only changes without an issue document. | .trackers/z-nile/issues/active/c0324/c0324.md:39 | .trackers/z-nile/issues/active/c0324/check.sh:36 (`TestC0324AC2_LandAcceptsChallengedIdeaAndSpend`) | z-nile/go/internal/cmd/land/land_test.go:188 |
| c0324:AC3: touched Go packages pass `gofmt`, `go vet`, `sigguard`, and package tests. | .trackers/z-nile/issues/active/c0324/c0324.md:151 | .trackers/z-nile/issues/active/c0324/check.sh:37 (`hygiene`) | z-nile/go/internal/cmd/idea/idea_test.go:566, z-nile/go/internal/cmd/land/land_test.go:188 |
| c0324:AC4: none | .trackers/z-nile/issues/active/c0324/c0324.md:164 (no judged criteria: section reads `none`) | .trackers/z-nile/issues/active/c0324/check.sh:37 (no judged criteria; section reads `none`) | z-nile/go/internal/cmd/idea/idea.go:60 (no judged criteria; section reads `none`) |
| c0324:AC5: none | .trackers/z-nile/issues/active/c0324/c0324.md:167 (no observed criteria: section reads `none`) | .trackers/z-nile/issues/active/c0324/check.sh:37 (no observed criteria; section reads `none`) | z-nile/go/internal/cmd/idea/idea.go:60 (no observed criteria; section reads `none`) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/idea/cmd.go | c0324:P1, c0324:AC1, c0324:AC3 |
| z-nile/go/internal/cmd/idea/idea.go | c0324:P1, c0324:AC1, c0324:AC3 |
| z-nile/go/internal/cmd/idea/idea_test.go | c0324:P1, c0324:AC1, c0324:AC3 |
| z-nile/go/internal/cmd/land/land_test.go | c0324:P1, c0324:AC2, c0324:AC3 |
