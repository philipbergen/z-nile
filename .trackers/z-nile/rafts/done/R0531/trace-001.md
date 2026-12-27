# Trace: R0531

Commit: 481f653ac26f6eb9aaec2ac635fdf694f03ad177

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0795:P1: Five promoted Luau acceptance specs on `origin/main` drifted behind recently landed `c0300`, `c0316`, and `d0760`/`f0729` (while `luau_specs = "suspended"`), blocking `R0501` (`c0485`) at `OwnAcceptanceSpecs`: | .trackers/z-nile/issues/active/c0795/c0795.md:44 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:P2: `z-nile/tests/acceptance/c0248/docs.spec.luau:104` and | .trackers/z-nile/issues/active/c0795/c0795.md:45 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:P3: `z-nile/tests/acceptance/d0331/docs.spec.luau:41`: assert adjacent sentences in `z-nile/skills/zz-rules/SKILL.md:90` between which `c0300` inserted `"A restack keeps every commit of each layer, or refuses that layer and leaves it as it was. "`. | .trackers/z-nile/issues/active/c0795/c0795.md:45 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:P4: `z-nile/tests/acceptance/c0266/docs.spec.luau:155`: asserts `z-nile/skills/zz-stats/SKILL.md` says `The target is **under 20%** on all three.`, which `c0316` updated to `The 20% target is history`. | .trackers/z-nile/issues/active/c0795/c0795.md:45 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:P5: `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau:342`: asserts exact stdout of `zn stop R0002`, where `c0316` added the escape notice line (`stop 1 of R0002 is an escape: ...`). | .trackers/z-nile/issues/active/c0795/c0795.md:45 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:P6: `z-nile/tests/acceptance/c0611/go-and-docs.spec.luau:341`: asserts `gostatus_test.go` contains `n != 99`, whereas `origin/main` now checks `n != 101` (added `gocache` and `rebalance-tributaries`). | .trackers/z-nile/issues/active/c0795/c0795.md:45 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:S1: Update only those five drifted assertions in `c0248/docs.spec.luau`, `d0331/docs.spec.luau`, `c0266/docs.spec.luau`, `c0523/ready-stop-start.spec.luau`, and `c0611/go-and-docs.spec.luau` (matching `done/c0784` precedent; note `c0611` can match `if n != %d+` or `n != 101`) so all five pass under `env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0248/docs.spec.luau tests/acceptance/d0331/docs.spec.luau tests/acceptance/c0266/docs.spec.luau tests/acceptance/c0523/ready-stop-start.spec.luau tests/acceptance/c0611/go-and-docs.spec.luau`. | .trackers/z-nile/issues/active/c0795/c0795.md:45 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |
| c0795:AC1: `tests/acceptance/c0248/docs.spec.luau` (and the other four drifted specs listed in `Files:`) pass under `env ZN_LUAU_SPECS=run lune run tests/run`. | .trackers/z-nile/issues/active/c0795/c0795.md:75 | .trackers/z-nile/issues/active/c0795/check.sh:13 | none |

## Source files

| file | claims |
|---|---|
