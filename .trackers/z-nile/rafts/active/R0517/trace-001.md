# Trace: R0517

Commit: 35eae5d1f32d5b741380b3ca4321d6c831cdbc82

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0139:P1: c0115's rename-lesson-ids (and every script that rewrites tracked files) refuses a file with merge-conflict markers instead of rewriting it | .trackers/z-nile/issues/active/c0139/c0139.md:22 (owner Scope decision drops retired c0115 Luau scripts; Design at lines 44, 99, 118) | .trackers/z-nile/issues/active/c0139/check.sh:74 | z-nile/go/internal/cmd/conflicts/conflicts.go:173, z-nile/go/cmd/zn/conflicts.go:84 |
| c0139:AC1: a whole merge conflict (an opener and a later closer at line starts) is recognised, and nothing else is. | .trackers/z-nile/issues/active/c0139/c0139.md:90 | .trackers/z-nile/issues/active/c0139/check.sh:73 | z-nile/go/internal/cmd/conflicts/conflicts.go:31 |
| c0139:AC2: a writing `./zn` command refuses over unmerged paths, a whole conflict in a working file under a root or a skills folder, an unreadable registry, a broken or redirected checkout, or a failed git read, naming each path (and line) and the recovery, and writes nothing; the conflict-OK commands still run and plain non-git directories skip the guard. | .trackers/z-nile/issues/active/c0139/c0139.md:99 | .trackers/z-nile/issues/active/c0139/check.sh:74 | z-nile/go/internal/cmd/conflicts/conflicts.go:173, z-nile/go/cmd/zn/conflicts.go:57, z-nile/go/cmd/zn/main.go:527 |
| c0139:AC3: `./zn audit` reports a whole conflict in a file under a root or a skills folder as an error conflict-markers naming the path, line and recovery, and skips non-git directories. | .trackers/z-nile/issues/active/c0139/c0139.md:118 | .trackers/z-nile/issues/active/c0139/check.sh:75 | z-nile/go/internal/cmd/audit/conflicts.go:11, z-nile/go/internal/cmd/audit/audit.go:1032 |
| c0139:AC4: None. | .trackers/z-nile/issues/active/c0139/c0139.md:191 (vacuous: empty Judged section) | .trackers/z-nile/issues/active/c0139/check.sh:77 (vacuous: no Judged criteria) | z-nile/go/internal/cmd/conflicts/conflicts.go:1 (vacuous: no Judged criteria) |
| c0139:AC5: None. | .trackers/z-nile/issues/active/c0139/c0139.md:194 (vacuous: empty Observed section) | .trackers/z-nile/issues/active/c0139/check.sh:77 (vacuous: no Observed criteria) | z-nile/go/internal/cmd/conflicts/conflicts.go:1 (vacuous: no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/conflicts.go | c0139:P1, c0139:AC2 |
| z-nile/go/cmd/zn/conflicts_test.go | c0139:AC2 |
| z-nile/go/cmd/zn/main.go | c0139:P1, c0139:AC2 |
| z-nile/go/cmd/zn/wave_a3.go | c0139:P1, c0139:AC2 |
| z-nile/go/cmd/zn/wave_b.go | c0139:P1, c0139:AC2 |
| z-nile/go/cmd/zn/wave_b2.go | c0139:P1, c0139:AC2 |
| z-nile/go/cmd/zn/wave_c.go | c0139:P1, c0139:AC2 |
| z-nile/go/cmd/zn/wave_d1.go | c0139:P1, c0139:AC2 |
| z-nile/go/internal/cmd/audit/audit.go | c0139:AC3 |
| z-nile/go/internal/cmd/audit/conflicts.go | c0139:AC3 |
| z-nile/go/internal/cmd/audit/conflicts_test.go | c0139:AC3 |
| z-nile/go/internal/cmd/conflicts/conflicts.go | c0139:P1, c0139:AC1, c0139:AC2, c0139:AC3 |
| z-nile/go/internal/cmd/conflicts/conflicts_test.go | c0139:AC1, c0139:AC2, c0139:AC3 |
