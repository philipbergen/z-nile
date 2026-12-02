# Trace: R0225

Commit: 325fd72a2d8f3ffda9cae04d0b27aa6c9f7fdaec

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0499:P1: `z-nile/tests/acceptance/c0049/spec-isolation.spec.luau` fails on `main` because `z-nile/tests/acceptance/f0480/path-dispatch.spec.luau`, `z-nile/tests/acceptance/f0480/refresh-user.spec.luau`, and `z-nile/tests/acceptance/f0480/shared-cache.spec.luau` all contain the literal `.cache/zn` path for their own isolated fake `HOME` directories. | z-nile/.tracker/issues/active/d0499/d0499.md:31 | z-nile/.tracker/issues/active/d0499/check.sh:12 | none |
| d0499:S1: Exempt `zn` in `SHARED_BY_DESIGN` inside `z-nile/tests/acceptance/c0049/spec-isolation.spec.luau` (with a comment noting that `f0480` specs only reference `.cache/zn` inside their own isolated fake `HOME` fixtures) so `z-nile/tests/acceptance/f0480/path-dispatch.spec.luau`, `z-nile/tests/acceptance/f0480/refresh-user.spec.luau`, and `z-nile/tests/acceptance/f0480/shared-cache.spec.luau` pass `c0049/spec-isolation.spec.luau` without splitting literals. | z-nile/.tracker/issues/active/d0499/d0499.md:32 | z-nile/.tracker/issues/active/d0499/check.sh:12 | none |
| d0499:AC1: `tests/acceptance/c0049/spec-isolation.spec.luau` | z-nile/.tracker/issues/active/d0499/d0499.md:34 | z-nile/.tracker/issues/active/d0499/check.sh:12 | none |

## Source files

| file | claims |
|---|---|
