# Trace: R0505

Commit: 724edc19b79a8a3cd93cda66680c706bcc9aed0b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0784:P1: Update eight pre-existing drifted Luau acceptance specs on main (c0116, c0117, c0172, c0458, c0523, c0547, c0611, f0464) and c0581 plan check to match current origin/main behavior | .trackers/z-nile/issues/active/c0784/c0784.md:39 | .trackers/z-nile/issues/active/c0784/check.sh:29 | none |
| c0784:AC1: all eight drifted promoted Luau acceptance specs plus c0581/docs.spec.luau and c0049/spec-isolation.spec.luau pass under ZN_LUAU_SPECS=run | .trackers/z-nile/issues/active/c0784/c0784.md:39 | .trackers/z-nile/issues/active/c0784/check.sh:29 | none |
| c0784:AC2: the eight overridden specs keep their pinned contracts, c0172 digests match live files, c0611 matches gostatus_test.go's live command count, and wrapper-spec anchors stay intact | .trackers/z-nile/issues/active/c0784/c0784.md:39 | .trackers/z-nile/issues/active/c0784/check.sh:42 | none |
| c0784:AC3: None. | .trackers/z-nile/issues/active/c0784/c0784.md:154 | .trackers/z-nile/issues/active/c0784/check.sh:29 | none |
| c0784:AC4: None. | .trackers/z-nile/issues/active/c0784/c0784.md:157 | .trackers/z-nile/issues/active/c0784/check.sh:29 | none |

## Source files

| file | claims |
|---|---|
