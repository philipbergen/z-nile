# Trace: R0217

Commit: 7bc15e5f699f86f71b65367745c5b41192d9a71a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0495:P1: The f0420 walk assertion at `z-nile/tests/acceptance/f0399/on.spec.luau` line 322 expects only the pre-d0331 wording, `R0010 layer `, so it fails once d0331 makes `ready R0020 --on R0010` leave R0010 finished with `R0010: trace`. | z-nile/.tracker/issues/active/c0495/c0495.md:31 | z-nile/.tracker/issues/active/c0495/check.sh:12 | none |
| c0495:S1: Change line 322 so it passes only when the `work next R0020` output starts with either the exact text `R0010 layer ` (pre-d0331) or the exact text `R0010: trace` (d0331, where R0010 stays finished), and fails for any other text, including text that merely contains "R0010 stays finished". | z-nile/.tracker/issues/active/c0495/c0495.md:32 | z-nile/.tracker/issues/active/c0495/check.sh:12 | none |
| c0495:AC1: tests/acceptance/f0399/on.spec.luau | z-nile/.tracker/issues/active/c0495/c0495.md:46 | z-nile/.tracker/issues/active/c0495/check.sh:12 | none |

## Source files

| file | claims |
|---|---|
