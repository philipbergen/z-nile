# Trace: R0233

Commit: c4969def4334b5ad7cd4a3e84b5767129dcebc49

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0502:P1: Four promoted acceptance specs (`z-nile/tests/acceptance/f0399/land.spec.luau`, `z-nile/tests/acceptance/f0399/docs.spec.luau`, `z-nile/tests/acceptance/f0464/single.spec.luau`, and `z-nile/tests/acceptance/f0472/guards.spec.luau`) pin `ready` accepting unapproved or guess-changed normal/risky tickets outside dispatch. | .trackers/z-nile/issues/active/c0502/c0502.md:32-56 | .trackers/z-nile/issues/active/c0502/check.sh:14, .trackers/z-nile/issues/active/c0502/check.sh:18 and .trackers/z-nile/issues/active/c0502/check.sh:22 (pins and runs the narrowed cases in f0399/docs, f0399/land, f0464/single and f0472/guards) | none |
| c0502:S1: Update those four spec files to remove assertions that `ready` accepts unapproved or guess-changed normal/risky tickets outside dispatch and to use approved or `easy` fixtures where `ready` is exercised, keeping all four specs passing on the current codebase. | .trackers/z-nile/issues/active/c0502/c0502.md:37-56 and .trackers/z-nile/issues/active/c0502/c0502.md:125-129 | .trackers/z-nile/issues/active/c0502/check.sh:14, .trackers/z-nile/issues/active/c0502/check.sh:18 and .trackers/z-nile/issues/active/c0502/check.sh:22 (pins hunks 1a, 2a-2c, 3a-3e, 4a and runs all 33 cases across the four narrowed specs) | none |
| c0502:AC1: the four narrowed promoted acceptance specs equal their merge base with origin's main plus exactly the reviewed c0502 hunks, byte for byte, and a partial or drifted base is refused. | .trackers/z-nile/issues/active/c0502/c0502.md:37-56 and .trackers/z-nile/issues/active/c0502/c0502.md:140 | .trackers/z-nile/issues/active/c0502/check.sh:14 (AC1 check running acceptance/narrow.py with ID-masked SHA-256 pin) | none |
| c0502:AC2: no promoted acceptance spec is deleted and no engine, Go wrapper, skill (outside lessons/), README, AGENTS.md, or unrelated promoted spec is modified against the merge base with origin's main. | .trackers/z-nile/issues/active/c0502/c0502.md:61, .trackers/z-nile/issues/active/c0502/c0502.md:65 and .trackers/z-nile/issues/active/c0502/c0502.md:141 | .trackers/z-nile/issues/active/c0502/check.sh:18 (AC2 check running acceptance/narrow.py --scope with ID-masked SHA-256 pin) | none |
| c0502:AC3: all four narrowed promoted acceptance specs, spec-isolation, and z-nile architecture meta spec pass on the current codebase. | .trackers/z-nile/issues/active/c0502/c0502.md:62, .trackers/z-nile/issues/active/c0502/c0502.md:120-121 and .trackers/z-nile/issues/active/c0502/c0502.md:142 | .trackers/z-nile/issues/active/c0502/check.sh:22 (AC3 check running f0399/docs, f0399/land, f0464/single, f0472/guards, c0049/spec-isolation and meta/architecture) | none |
| c0502:AC4: none | .trackers/z-nile/issues/active/c0502/c0502.md:145 (vacuous: empty Judged criteria list, not a criterion) | .trackers/z-nile/issues/active/c0502/check.sh:31 (vacuous: empty Judged criteria list, no criterion to test; finish line cited for mechanical check) | none |
| c0502:AC5: none | .trackers/z-nile/issues/active/c0502/c0502.md:148 (vacuous: empty Observed criteria list, not a criterion) | .trackers/z-nile/issues/active/c0502/check.sh:31 (vacuous: empty Observed criteria list, no criterion to test; finish line cited for mechanical check) | none |

## Source files

| file | claims |
|---|---|

Promoted acceptance specs narrowed by this stack (counted as tests, so Source files has no rows): `z-nile/tests/acceptance/f0399/docs.spec.luau` (c0502:P1, c0502:S1, c0502:AC1, c0502:AC3), `z-nile/tests/acceptance/f0399/land.spec.luau` (c0502:P1, c0502:S1, c0502:AC1, c0502:AC3), `z-nile/tests/acceptance/f0464/single.spec.luau` (c0502:P1, c0502:S1, c0502:AC1, c0502:AC3), `z-nile/tests/acceptance/f0472/guards.spec.luau` (c0502:P1, c0502:S1, c0502:AC1, c0502:AC3).
