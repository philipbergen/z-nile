# guesses
- G1 (design, 2026-12-06): risk of c0539 Chose: easy Why: One promoted spec narrowed, no behaviour change
- G2 (design, 2026-12-07): shape of the gate-command assertion Chose: the gate log holds a run starting gate: --affected (substring gate: --affected) Why: accepts --affected with or without --base <forkBase> and fails a gate that does not start with --affected (probed on sample logs under .cache)
- G3 (design, 2026-12-07): assertions to narrow Chose: all four gate-command lines in the AC4 blast-radius case (R0030 twice, R0031, R0032), not three Why: the spec has four such lines; leaving one would keep d0535 red
- G4 (design, 2026-12-07): check.sh path to the promoted spec Chose: absolute path from git toplevel, with the literal z-nile/tests/acceptance/c0488/done-cas-skip.spec.luau in it Why: ac.sh cds to z-nile home, so a home-relative path would not contain the Test path the note must name
- G5 (design, 2026-12-07): line 327 (AC3 plain --affected check) Chose: left as is Why: it already expects plain --affected, which d0535 keeps; only comments change
