# Trace: R0211

Commit: ac070379327e306cdfa9bc85f4ea56479a42fc81

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0491:P1: Since R0169 (f0481) landed, origin/main fails `z-nile/tests/acceptance/c0049/spec-isolation.spec.luau` because `z-nile/tests/tooling/theme-write.spec.luau` uses the literal `.cache/approve` fixture path that f0481's specs also use. | z-nile/.tracker/issues/active/d0491/d0491.md:21 | z-nile/.tracker/issues/active/d0491/check.sh:14 (AC1) | none |
| d0491:S1: Spell the fixture path in `z-nile/tests/tooling/theme-write.spec.luau` as `'.' .. 'cache/approve'` so that `c0049/spec-isolation.spec.luau` and `theme-write.spec.luau` both pass, and cite the existing lesson `zz-test/spell-shared-cache-names-apart` in harvest.md with the promote-check versus sibling-tooling-spec collision noted. | z-nile/.tracker/issues/active/d0491/d0491.md:27 | z-nile/.tracker/issues/active/d0491/check.sh:14 (AC1) | none |
| d0491:AC1: `tests/acceptance/c0049/spec-isolation.spec.luau` (with `tests/tooling/theme-write.spec.luau`) passes, `harvest.md` cites `zz-test/spell-shared-cache-names-apart`, and `./zn lessons --check` passes. | z-nile/.tracker/issues/active/d0491/d0491.md:51 | z-nile/.tracker/issues/active/d0491/check.sh:14 (AC1) | none |
| d0491:AC2: None. | z-nile/.tracker/issues/active/d0491/d0491.md:54 (Judged: None) | z-nile/.tracker/issues/active/d0491/check.sh:14 (none claimed) | none |
| d0491:AC3: None. | z-nile/.tracker/issues/active/d0491/d0491.md:57 (Observed: None) | z-nile/.tracker/issues/active/d0491/check.sh:14 (none claimed) | none |

## Source files

| file | claims |
|---|---|
