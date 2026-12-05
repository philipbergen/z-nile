# Trace: R0240

Commit: 192aa7a891408eec4914f09bda5a317cbcabb817

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0509:P1: In `cmd.land` (`z-nile/engine/main.luau`), `treeNow()` stages `foldedPaths` via `git add` after `costrow.writeFiles` and never unstages or restores them before `take(now)` on a lost-race retry, causing `take(now)` to fail when merging `origin/main` (reproduced by `tests/acceptance/c0072/land.spec.luau`). | .trackers/z-nile/issues/active/d0509/d0509.md:31 | z-nile/tests/tooling/land-retry-spend.spec.luau:114 ("retries land after a lost push race when automatic spend.d rows are staged") | z-nile/engine/main.luau:3044 |
| d0509:S1: In `cmd.land` (`z-nile/engine/main.luau`), restore `planned` via `costrow.restore` and unstage `foldedPaths` via `git reset --quiet` before calling `take(now)` on a lost-race retry, then re-plan and re-write `foldedPaths` after `take(now)` succeeds so the retried push includes the automatic `spend.d/*.tsv` rows. | .trackers/z-nile/issues/active/d0509/d0509.md:32 | z-nile/tests/tooling/land-retry-spend.spec.luau:114 ("retries land after a lost push race when automatic spend.d rows are staged") | z-nile/engine/main.luau:2955 |
| d0509:AC1: `tests/tooling/land-retry-spend.spec.luau` passes | .trackers/z-nile/issues/active/d0509/d0509.md:59 | .trackers/z-nile/issues/active/d0509/check.sh:12 | z-nile/engine/main.luau:3044 |
| d0509:AC2: None. | .trackers/z-nile/issues/active/d0509/d0509.md:62 (vacuous: empty Judged section; not a criterion) | .trackers/z-nile/issues/active/d0509/check.sh:12 (vacuous: no Judged criteria) | z-nile/engine/main.luau:3044 (vacuous: no Judged criteria) |
| d0509:AC3: None. | .trackers/z-nile/issues/active/d0509/d0509.md:65 (vacuous: empty Observed section; not a criterion) | .trackers/z-nile/issues/active/d0509/check.sh:12 (vacuous: no Observed criteria) | z-nile/engine/main.luau:3044 (vacuous: no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/engine/main.luau | d0509:P1, d0509:S1, d0509:AC1 |
