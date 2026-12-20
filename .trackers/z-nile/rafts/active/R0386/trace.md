# Trace: R0386

Commit: beb5695399fe2d465b2c10cfbb0b3720927cf82b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0721:P1: Invoke compiled zn without ZN_LAUNCHER_TOP in c0585/monitor.spec.luau and update c0599/c0585-narrow.spec.luau pin | .trackers/z-nile/issues/active/c0721/c0721.md:41-108 | .trackers/z-nile/issues/active/c0721/check.sh:18, .trackers/z-nile/issues/active/c0721/check.sh:20 | none |
| c0721:AC1: `runWait` invokes compiled `zn` directly without `ZN_LAUNCHER_TOP` in an in-repo fixture (passing all six `c0585/monitor.spec.luau` post-`f0598` cases with `.trackers/next` seeded and clean `git status --short`). | .trackers/z-nile/issues/active/c0721/c0721.md:43-104 | .trackers/z-nile/issues/active/c0721/check.sh:18 | none |
| c0721:AC2: `c0599/c0585-narrow.spec.luau` `MON_HUNKS` reconstructs `c0585/monitor.spec.luau` byte-for-byte from the pre-`c0599` base commit (`6b6d577573eadcc58d77525e22f81c0394927f07`). | .trackers/z-nile/issues/active/c0721/c0721.md:106-108 | .trackers/z-nile/issues/active/c0721/check.sh:20 | none |
| c0721:AC3: Only `c0585/monitor.spec.luau` and `c0599/c0585-narrow.spec.luau` change; `zn`, `z-nile/go/`, `AGENTS.md`, `z-nile/skills/`, and all other promoted acceptance specs stay untouched. | .trackers/z-nile/issues/active/c0721/c0721.md:21-22,111-112 | .trackers/z-nile/issues/active/c0721/check.sh:22 | none |
| c0721:AC4: Live `tests/acceptance/c0585/monitor.spec.luau`, `tests/acceptance/c0599/c0585-narrow.spec.luau`, `tests/acceptance/c0599/scope.spec.luau`, and `tests/acceptance/c0524/overrides-guard.spec.luau` pass under `ZN_LUAU_SPECS=run lune run tests/run`. | .trackers/z-nile/issues/active/c0721/c0721.md:162-168 | .trackers/z-nile/issues/active/c0721/check.sh:24 | none |
| c0721:AC5: none | .trackers/z-nile/issues/active/c0721/c0721.md:185-186 (vacuous: empty Judged criteria list, not a criterion) | .trackers/z-nile/issues/active/c0721/check.sh:26 (vacuous: no Judged criterion to test) | none |
| c0721:AC6: none | .trackers/z-nile/issues/active/c0721/c0721.md:188-189 (vacuous: empty Observed criteria list, not a criterion) | .trackers/z-nile/issues/active/c0721/check.sh:26 (vacuous: no Observed criterion to test) | none |

## Source files

| file | claims |
|---|---|
