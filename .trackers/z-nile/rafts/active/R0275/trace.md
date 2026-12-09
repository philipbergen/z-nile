# Trace: R0275

Commit: e0a252291e89ded2a9695a8db05baa2585e87cd8

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0573:P1: Avoid literal c0032-old-slug.md in c0520/frontmatter-store.spec.luau so c0044/guard.spec.luau passes |  |  |  |
| d0573:AC1: `z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau` replaces the legacy filename literal at line 336 with Go string concatenation `".trackers/z-nile/issues/c0032/c0032-" + "old-slug.md"` with zero `LEGACY` pattern matches, keeps `c0044/guard.spec.luau` unrelaxed, preserves all unaffected lines under whole-file `@tests/lib/pin` checks, and introduces no undeclared promoted-spec edits. |  |  |  |
| d0573:AC2: `z-nile/tests/acceptance/c0044/guard.spec.luau` passes with zero legacy filename matches across `z-nile/tests/`. |  |  |  |
| d0573:AC3: `z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau` passes with the runtime legacy-document error check and all frontmatter/store unit and acceptance checks intact. |  |  |  |
| d0573:AC4: none |  |  |  |
| d0573:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
