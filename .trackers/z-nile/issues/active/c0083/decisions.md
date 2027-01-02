# decisions

## D1 | design | 2026-12-31 | Suite boundary by project home and Go watchmap package
- Trigger: guess
- Choice: Keep project homes as the suite boundary (z-nile = harness, game homes = game) and add pure suite helpers in z-nile/go/internal/watchmap/suites.go sharing gameHome with ForSuite.
- Alternatives: Create literal tests/harness and tests/game folders or a separate Go package with a duplicate game-home list.
- Pros: Zero spec moves, matches 2026-12-28 owner ruling (G5 Option A), impossible for SuiteOf and ForSuite to drift.
- Cons: Adding a new game project still edits watchmap's gameHome map (unlisted projects default safely to harness).
- Ref: G2, G5

## D2 | design | 2026-12-31 | Opt-in --full --suite changed while keeping merge --full bare
- Trigger: guess
- Choice: Expose --suite harness|game|all|changed on zn affected and z-nile/check.sh with --full --suite changed opt-in, leaving Merging's clean-clone gate as bare --full and keeping root configs in static ALL while harness-only for specs.
- Alternatives: Narrow Merging's clean-clone gate to --full --suite changed, or treat root configs as touching both suites' specs.
- Pros: Matches 2026-12-28 owner ruling (G1 Option A), keeps watch-map gap detection at merge, and avoids running game specs on root/hook edits.
- Cons: check.sh tracks two project lists (wanted for static stages, spec_wanted for specs) under --full --suite changed.
- Ref: G1, G3, G4, G6
