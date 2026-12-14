# Harvest: R0272

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: the spend rules' tests passed with wrong rollback, span folder, share split, writer hash and commit scope (an instance of zz-test/no-vacuous-pass).
- final-review-001 F2 (erred z-design, upstream zz-review): one-off: the Luau span reader's trailing-slash miss made Go and Luau spend rows differ where AC5 claimed identical, and no fixture had session files to show it (an instance of zz-test/no-vacuous-pass).
- final-review-001 F3 (erred z-design, upstream zz-review): z-design/fallbacks-name-the-modes-they-cover
- final-review-001 F4 (erred z-design, upstream zz-review): one-off: AC5's parity check asserted substrings in each form and never compared the two forms' outputs (an instance of zz-test/no-vacuous-pass).
- final-review-001 F5 (erred zz-execute, upstream z-design): one-off: ported ledger writers no command calls yet (`CommitRows`, `CommitTrailers`, `StagedStats`, `WriteRaft`) shipped with no test against the Luau's values.
- final-review-001 F6 (erred zz-execute): one-off: `who` and `metrics` each grew their own `lookGit` and `cat-file --batch` reader instead of one shared reader.
- final-review-001 F7 (erred zz-execute): one-off: `mutants.md` cited a spec case name that does not exist, and the Verification log said "Deviations: none" over two real differences.
- final-review-001 F8 (erred zz-execute): one-off: three errors the Luau also drops were dropped silently in Go, with no comment or report.
