# Harvest: R0144

- review-001 F1 (erred zz-execute): one-off: unit cases missing for enumerated corners and helpers, the rule of zz-test/seed-every-enumerated-case; added
- review-001 F2 (erred zz-execute): one-off: the Verification log entries zz-execute Phase 2 step 4 already asks for were missing; added
- final-review-001 F1 (erred zz-execute): zz-execute/a-builder-runs-every-static-step-and-guard-before-reporting
- final-review-001 F2 (erred zz-execute, upstream z-design): zz-execute/a-run-config-reaches-every-helper
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: a seed normalised after the +1 instead of before; fixed with a spec for NaN, infinities and 2^53
- final-review-001 F4 (erred zz-execute, upstream z-design): one-off: the design names no answer for an unknown player in phaseOf; answered "out" and recorded as guess G1 of f0217
- final-review-001 F5 (erred zz-execute): one-off: avoidable per-tick tables in TwoPlayer's shot loop and event tagging, removed
- final-review-001 F6 (erred zz-test): zz-test/no-vacuous-pass
- final-review-001 F7 (erred none): one-off: a doubled comment, an unused type and a missing spec header
- final-review-001 F8 (erred zz-execute): one-off: a "Ruled (user, ...)" log line now names where the owner said it
- note layer 1 held a local merge of origin/main, so restack replayed main's own commits and stopped on conflicts and an emptied commit; the owner ruled to drop them (erred zz-execute): zz-execute/a-layer-never-merges-main
- final-review-002 F1 (erred zz-review): zz-review/a-recommended-guard-reduces-not-collapses
