# Trace: R0299

Commit: a17fdcf90e35c80653e5ae4204f80114f4244124

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0608:P1: The c0545 concurrency spec pins the outermost self-wrap line of `z-nile/check.sh` to a fixed flag set that does not include `--own-status`. | .trackers/z-nile/issues/active/c0608/c0608.md:21 | .trackers/z-nile/issues/active/c0608/check.sh:8 | none |
| c0608:S1: The c0545 concurrency pin admits `--own-status` on that one self-wrap line, and `z-nile/check.sh`'s bounded self-wrap passes `--own-status`. | .trackers/z-nile/issues/active/c0608/c0608.md:28 | .trackers/z-nile/issues/active/c0608/check.sh:8 | none |
| c0608:AC1: z-nile/tests/acceptance/c0545/concurrency.spec.luau | .trackers/z-nile/issues/active/c0608/c0608.md:55 | .trackers/z-nile/issues/active/c0608/check.sh:8 | none |

## Source files

| file | claims |
|---|---|
