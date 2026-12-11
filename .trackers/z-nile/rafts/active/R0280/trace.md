# Trace: R0280

Commit: b7d6de2f37960f1186ff5019221a2ff254bce6e1

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0586:P1: origin/main's gate fails 2 cases of `z-nile/tests/acceptance/c0115/absence.spec.luau` because the Go skills and busy commands ported in c0547 (commit e3815d7ae) carry old skill names and a `.claude/skills` path outside the spec's exempt block. | .trackers/z-nile/issues/active/d0586/d0586.md:21 | .trackers/z-nile/issues/active/d0586/check.sh:13 | z-nile/go/internal/cmd/busy/busy.go:22 |
| d0586:S1: The absence spec passes on main, the Go skills command's error output names no old skill, and the Go busy command keeps keying its c0115 freeze on the same skills path it keys today. | .trackers/z-nile/issues/active/d0586/d0586.md:27 | .trackers/z-nile/issues/active/d0586/check.sh:13 | z-nile/go/internal/cmd/busy/busy.go:22 |
| d0586:AC1: tests/acceptance/c0115/absence.spec.luau | .trackers/z-nile/issues/active/d0586/d0586.md:81 | .trackers/z-nile/issues/active/d0586/check.sh:13 | z-nile/go/internal/cmd/busy/busy.go:22 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/busy/busy.go | d0586:P1, d0586:S1, d0586:AC1 |
