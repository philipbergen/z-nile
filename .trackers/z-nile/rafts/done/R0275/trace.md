# Trace: R0275

Commit: e0a252291e89ded2a9695a8db05baa2585e87cd8

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0573:P1: Avoid literal c0032-old-slug.md in c0520/frontmatter-store.spec.luau so c0044/guard.spec.luau passes | .trackers/z-nile/issues/active/d0573/d0573.md:45-55 | .trackers/z-nile/issues/active/d0573/check.sh:12-14 (runs AC1 `legacy-literal.spec.luau`, AC2 `c0044/guard.spec.luau`, and AC3 `c0520/frontmatter-store.spec.luau`) | none |
| d0573:AC1: `z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau` replaces the legacy filename literal at line 336 with Go string concatenation `".trackers/z-nile/issues/c0032/c0032-" + "old-slug.md"` with zero `LEGACY` pattern matches, keeps `c0044/guard.spec.luau` unrelaxed, preserves all unaffected lines under whole-file `@tests/lib/pin` checks, and introduces no undeclared promoted-spec edits. | .trackers/z-nile/issues/active/d0573/d0573.md:53-55 | .trackers/z-nile/issues/active/d0573/check.sh:12 (runs `legacy-literal.spec.luau` case "c0520/frontmatter-store.spec.luau uses concatenated Go path with zero legacy-pattern matches and preserves unaffected lines under whole-file pin checks") | none |
| d0573:AC2: `z-nile/tests/acceptance/c0044/guard.spec.luau` passes with zero legacy filename matches across `z-nile/tests/`. | .trackers/z-nile/issues/active/d0573/d0573.md:53 | .trackers/z-nile/issues/active/d0573/check.sh:13 (runs `z-nile/tests/acceptance/c0044/guard.spec.luau` case "no spec under tests/ or tracker/ names a <ID>-<slug>.md document") | none |
| d0573:AC3: `z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau` passes with the runtime legacy-document error check and all frontmatter/store unit and acceptance checks intact. | .trackers/z-nile/issues/active/d0573/d0573.md:54 | .trackers/z-nile/issues/active/d0573/check.sh:14 (runs `z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau` case "z-nile/go/internal/frontmatter and z-nile/go/internal/store pass unit tests and black-box round-trip, malformed-input, and tracker lookup parity checks") | none |
| d0573:AC4: none | .trackers/z-nile/issues/active/d0573/d0573.md:105-106 (vacuous: empty Judged criteria section; not a criterion, derived from "none") | .trackers/z-nile/issues/active/d0573/check.sh:16 (vacuous: empty Judged criteria section; not a criterion, derived from "none") | none |
| d0573:AC5: none | .trackers/z-nile/issues/active/d0573/d0573.md:108-109 (vacuous: empty Observed criteria section; not a criterion, derived from "none") | .trackers/z-nile/issues/active/d0573/check.sh:16 (vacuous: empty Observed criteria section; not a criterion, derived from "none") | none |

## Source files

| file | claims |
|---|---|

Promoted spec changed (counted as a test by `trace`, not a source file): `z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau` (line 336, declared on `d0573` `Overrides:`, serves `d0573:P1`, `d0573:AC1`, `d0573:AC2`, `d0573:AC3`).
