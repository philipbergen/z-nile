# Trace: R0489

Commit: 8a82d9f4d90a6121bc913abc9c786752286b371b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0440:P1: The command hook refuses a cd chained with a semicolon | .trackers/z-nile/issues/active/c0440/c0440.md:38 | .trackers/z-nile/issues/active/c0440/check.sh:55 | z-nile/go/internal/boundcmd/boundcmd.go:437 |
| c0440:AC1: hook refuses `;`, newline, `//`, single `&`, and direct pipe after `cd` across shell forms on Claude and agy, advising `&&` or absolute path | .trackers/z-nile/issues/active/c0440/c0440.md:69 | .trackers/z-nile/issues/active/c0440/check.sh:55 | z-nile/go/internal/boundcmd/boundcmd.go:437, z-nile/go/internal/boundcmd/boundcmd.go:468, z-nile/go/internal/boundcmd/boundcmd.go:504, z-nile/go/internal/boundcmd/boundcmd.go:619, z-nile/go/internal/boundcmd/boundcmd.go:759, z-nile/go/internal/boundcmd/split.go:192, z-nile/go/internal/boundcmd/split.go:243, z-nile/go/internal/boundcmd/split.go:262 |
| c0440:AC2: hook allows unbroken `&&` chains after `cd`, pipes inside an `&&` step, pre-`cd` operators, redirections, comments, continuations, and trailing separators | .trackers/z-nile/issues/active/c0440/c0440.md:69 | .trackers/z-nile/issues/active/c0440/check.sh:56 | z-nile/go/internal/boundcmd/boundcmd.go:437, z-nile/go/internal/boundcmd/boundcmd.go:504, z-nile/go/internal/boundcmd/split.go:192, z-nile/go/internal/boundcmd/split.go:243, z-nile/go/internal/boundcmd/split.go:262 |
| c0440:AC3: hook ignores refused operators inside quotes, `cd`-free command substitutions, and non-shell heredoc bodies, while refusing commands after heredoc terminators | .trackers/z-nile/issues/active/c0440/c0440.md:39 | .trackers/z-nile/issues/active/c0440/check.sh:57 | z-nile/go/internal/boundcmd/boundcmd.go:437, z-nile/go/internal/boundcmd/boundcmd.go:504, z-nile/go/internal/boundcmd/boundcmd.go:759 |
| c0440:AC4: Go hygiene and `boundcmd`, `guardbash`, `hook`, and `modtest` suites pass (preserving existing guard rules) | .trackers/z-nile/issues/active/c0440/c0440.md:83 | .trackers/z-nile/issues/active/c0440/check.sh:58 | z-nile/go/internal/boundcmd/boundcmd.go:468, z-nile/go/internal/boundcmd/boundcmd.go:759, z-nile/go/internal/boundcmd/boundcmd_test.go:53, z-nile/go/internal/boundcmd/boundcmd_test.go:392, z-nile/go/internal/boundcmd/boundcmd_test.go:451, z-nile/go/internal/boundcmd/split.go:192, z-nile/go/internal/boundcmd/split.go:262 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/boundcmd/boundcmd.go | c0440:P1, c0440:AC1, c0440:AC2, c0440:AC3, c0440:AC4 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | c0440:AC1, c0440:AC2, c0440:AC3, c0440:AC4 |
| z-nile/go/internal/boundcmd/split.go | c0440:AC1, c0440:AC2, c0440:AC4 |
