# Trace: R0298

Commit: 75d0ae6021a9f6b13d52c451bb0461f5e0863ebf

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0606:P1: The promoted spec `z-nile/tests/acceptance/c0488/treehash.spec.luau` asserts the done gate's second run was exactly `--affected --base <forkBase>` (line 249), so defect d0535 (R0295), which re-gates the done tree with plain `--affected`, turns that assertion red and blocks its landing. | .trackers/z-nile/issues/active/c0606/c0606.md:20 | .trackers/z-nile/issues/active/c0606/check.sh:8 | none |
| c0606:S1: In that one assertion, the second gate run passes only if its command is exactly `--affected` or exactly `--affected --base <forkBase>`, and fails for any other command, while every other assertion in the spec stays unchanged. | .trackers/z-nile/issues/active/c0606/c0606.md:26 | .trackers/z-nile/issues/active/c0606/check.sh:8 | none |
| c0606:AC1: z-nile/tests/acceptance/c0488/treehash.spec.luau | .trackers/z-nile/issues/active/c0606/c0606.md:46 | .trackers/z-nile/issues/active/c0606/check.sh:8 | none |

## Source files

| file | claims |
|---|---|
