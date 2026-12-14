# Trace: R0288

Commit: 7a71f5caa8283384c1ec305d8066f0d752681518

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0596:P1: On main, eight cases in `z-nile/tests/acceptance/f0578` fail (surfaces AC1, AC2, AC11; live-table AC3, AC5, AC7; gate-checks AC8, AC13) because they pin f0578's day-one counts and lists, which f0579 and f0580 have since changed, and f0588's AC11 cannot pass while they fail. | .trackers/z-nile/issues/active/c0596/c0596.md:32 | .trackers/z-nile/issues/active/c0596/check.sh:28 `check "AC1:` (runs f0578-counts.spec.luau and the eight cases) | z-nile/tests/acceptance/f0578/surfaces.test.mjs:57 |
| c0596:S1: Rewrite those eight cases to compute counts from the page's `SURFACES` registry and `live.js`'s register table, check membership only for f0578's own rows, blocks and rules, accept a surface that a later ticket made live, and show with mutants that each rewritten case still fails on the wrong build it targets, and also loosen any such pins in f0579's and f0580's promoted specs. | .trackers/z-nile/issues/active/c0596/c0596.md:32 | .trackers/z-nile/issues/active/c0596/check.sh:28 `check "AC1:` | z-nile/tests/acceptance/f0578/live-table.test.mjs:23 (partly met: see final review F1) |
| c0596:AC1: `tests/tooling/f0578-counts.spec.luau`: f0578's specs count surfaces from the page's registry and live.js's table, and the eight cases pass on the app, with f0579's and f0580's specs and the mutants of each rewritten case | .trackers/z-nile/issues/active/c0596/c0596.md:81 | .trackers/z-nile/issues/active/c0596/check.sh:28 `check "AC1:` | z-nile/tests/acceptance/f0578/gate-checks.test.mjs:43 |
| c0596:AC2: None. | .trackers/z-nile/issues/active/c0596/c0596.md:84 (the "None." of Judged: no claim) | .trackers/z-nile/issues/active/c0596/check.sh:28 (no claim: nothing to prove) | z-nile/tests/acceptance/f0578/facts.mjs:1 (no claim: no code serves it) |
| c0596:AC3: None. | .trackers/z-nile/issues/active/c0596/c0596.md:87 (the "None." of Observed: no claim) | .trackers/z-nile/issues/active/c0596/check.sh:28 (no claim: nothing to prove) | z-nile/tests/acceptance/f0578/facts.mjs:1 (no claim: no code serves it) |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0578/facts.mjs | c0596:S1 |
| z-nile/tests/acceptance/f0578/gate-checks.test.mjs | c0596:P1, c0596:AC1 |
| z-nile/tests/acceptance/f0578/live-table.test.mjs | c0596:P1, c0596:S1 |
| z-nile/tests/acceptance/f0578/surfaces.test.mjs | c0596:P1, c0596:S1 |
| z-nile/tests/acceptance/f0579/colours.test.mjs | c0596:S1 |
| z-nile/tests/acceptance/f0579/flow.test.mjs | c0596:S1 |
| z-nile/tests/acceptance/f0579/views.test.mjs | c0596:S1 |
| z-nile/tests/acceptance/f0580/surfaces.test.mjs | c0596:S1 |
