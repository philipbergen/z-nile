# Trace: R0576

Commit: bbc62aa8831d0729bddf84116ba02503cd5018d6

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0831:P1: Guard t === undefined in z-nile/tests/acceptance/f0578/surfaces.test.mjs:103 to match app-surfaces.node.js:281 so f0446 can delete unused money/prng helpers | .trackers/z-nile/issues/active/c0831/c0831.md:44 | .trackers/z-nile/issues/active/c0831/check.sh:50 | z-nile/tests/acceptance/f0578/surfaces.test.mjs:103 |
| c0831:AC1: z-nile/tests/acceptance/f0578/surfaces.test.mjs AC2 skips deleted kit helpers (t === "undefined") when god.stats, money, and prng are removed, and still fails closed when KIT holds unfrozen non-function state | .trackers/z-nile/issues/active/c0831/c0831.md:46 | .trackers/z-nile/issues/active/c0831/check.sh:50 | z-nile/tests/acceptance/f0578/surfaces.test.mjs:103 |
| c0831:AC2: .trackers/z-nile/issues/done/f0578/check.sh refreshes only S= to match the masked SHA-256 digest of surfaces.test.mjs, page-harness.mjs, and facts.mjs while keeping L= and G= unchanged and leaving z-nile/app/ and z-nile/go/ untouched | .trackers/z-nile/issues/active/c0831/c0831.md:57 | .trackers/z-nile/issues/active/c0831/check.sh:52 | z-nile/tests/acceptance/f0578/surfaces.test.mjs:103 |
| c0831:AC3: z-nile/tests/acceptance/f0578/surfaces.test.mjs and z-nile/tests/tooling/app-surfaces.node.js pass on z-nile/app | .trackers/z-nile/issues/active/c0831/c0831.md:44 | .trackers/z-nile/issues/active/c0831/check.sh:54 | z-nile/tests/acceptance/f0578/surfaces.test.mjs:103 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0578/surfaces.test.mjs | c0831:P1, c0831:AC1, c0831:AC2, c0831:AC3 |
