# Trace: R0147

Commit: 6445a5ff82f0ec58a88b0ad5c21cb0bec4f1b35c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0182:P1: Narrow the promoted touch specs that pin swipes, the drag look, the snap control and JUMP, which d0149's circles replace | .trackers/pickman/issues/active/c0182/c0182.md:49 | .trackers/pickman/issues/active/c0182/check.sh:12 | none |
| c0182:AC1: the four touch specs with no surviving rule are removed (and dropped from their owners' `check.sh`), and all 18 narrowed touch specs are exactly the narrowed files pinned whole by digest with their owners' `check.sh` still running them. | .trackers/pickman/issues/active/c0182/c0182.md:52 | .trackers/pickman/issues/active/c0182/check.sh:12 | none |
| c0182:AC2: all 18 narrowed specs pass on the code as it is (with `F0158_EXACT=1`). | .trackers/pickman/issues/active/c0182/c0182.md:64 | .trackers/pickman/issues/active/c0182/check.sh:13 | none |
| c0182:AC3: all eight owners' acceptance checks (`f0027`, `f0028`, `f0029`, `f0110`, `f0126`, `f0143`, `f0158`, `c0155`) pass. | .trackers/pickman/issues/active/c0182/c0182.md:90 | .trackers/pickman/issues/active/c0182/check.sh:14 | none |
| c0182:AC4: None. | .trackers/pickman/issues/active/c0182/c0182.md:200 | .trackers/pickman/issues/active/c0182/check.sh:12 | none |
| c0182:AC5: None: no runtime change. | .trackers/pickman/issues/active/c0182/c0182.md:47 | .trackers/pickman/issues/active/c0182/check.sh:12 | none |

## Source files

| file | claims |
|---|---|
