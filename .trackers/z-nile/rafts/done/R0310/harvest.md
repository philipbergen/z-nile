# Harvest: R0310

- final-review-001 F1 (erred zz-test, upstream z-design): zz-test/runner-knobs-are-flags, z-design/a-changed-runner-is-run-nested-in-prep
- final-review-001 F2 (erred z-design, upstream zz-review): one-off: the key's tracker digest kept only `*.luau`, while `reach-check` reads item documents; a hit now runs the gate's tracker stages, and tracker-reading specs are left to the net (guess G5).
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: the done fast path parsed `repo-fence.spec.luau`'s allow-list by pattern and added two require rules the gate does not have; it now evaluates the gate's own rule modules from the done tree and its refusal names `ZN_PROOF_CACHE=off`.
- final-review-001 F4 (erred zz-execute, upstream z-design): zz-test/no-vacuous-pass
- final-review-001 F5 (erred z-design, upstream zz-review): one-off: four guards were copied as text patterns into Luau and Go; one reader per format now holds (`tests/lib/fencerules`, `currentspecs`, `graph.requiresOf`, Go delegating to `proof-cache validate-done`).
- final-review-001 F6 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- final-review-001 F7 (erred zz-execute, upstream z-design): one-off: finish kept its own copy of the gate's post-static stages; the list is now `gate_tracker_stages` in `check.sh` and `proofcache.TRACKER_STAGES`, held together by a case, and the receipt needs every selected spec in `results.txt`.
- final-review-001 F8 (erred zz-execute): one-off: the Regression guard's specs were not run while the suite is suspended; they were run with `ZN_LUAU_SPECS=run` and the pre-existing reds recorded in the Verification log.
- final-review-001 F9 (erred zz-execute): one-off: `ac.sh` turned any failure of the proof cache into a failed `check.sh`; a cache fault is now a miss (the item lint's refusal stays fatal, as without a cache) and a hit says no criterion ran.
- final-review-001 F10 (erred none): one-off: the owner's Go-only ruling of 2026-12-15 is not yet in the repository; landing as built is guess G7, for the owner at approval.
- final-review-002 F1 (erred zz-execute): one-off: moving the fence's rules out of `repo-fence.spec.luau` broke the two promoted specs that copy or read it by name, which the selector does not find; they are now on c0613's `Overrides:` line and every spec naming the guard or `renamed.luau` was run.
- final-review-002 F2 (erred zz-review): zz-review/run-the-evidence-you-cite
- final-review-002 F3 (erred zz-execute, upstream zz-review): zz-test/moved-rules-pin-the-old-caller
- final-review-002 F4 (erred zz-execute): one-off: blanking string literals to `""` also blanked an interpolated or long-bracket require's argument; the delimiters are kept now.
- final-review-002 F5 (erred zz-test): zz-test/source-text-pins-read-the-code
- final-review-003 F1 (erred zz-test): zz-test/moved-rules-pin-the-old-caller
