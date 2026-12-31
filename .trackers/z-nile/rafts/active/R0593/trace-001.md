# Trace: R0593

Commit: 5f8eadb6402c075f01d716a983fbcaa4830a0d8a

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0860:P1: applyOverlaysLocked spawns git log once per layer branch (423+) on every RefsSig change while holding idx.mu | .trackers/z-nile/issues/active/d0860/d0860.md:87 | .trackers/z-nile/issues/active/d0860/check.sh:84 | z-nile/go/internal/trackerindex/index.go:2135 |
| d0860:AC1: `layerBuilt` runs `git log --format=%s` only for active rafts (skipping done, backlog, and untracked/historical layer branches) while keeping `Links.Branch` populated for all matched branches. | .trackers/z-nile/issues/active/d0860/d0860.md:106 | .trackers/z-nile/issues/active/d0860/check.sh:84 | z-nile/go/internal/trackerindex/index.go:2171 |
| d0860:AC2: `layerBuilt` caches results keyed by `(prevSHA, brSHA)` so unrelated `RefsSig` updates spawn zero `git log --format=%s` calls, a loose-over-packed update to one active layer recomputes only that layer, and an `origin/main` advance recomputes only `pos == 1` layers while leaving `pos > 1` cached. | .trackers/z-nile/issues/active/d0860/d0860.md:109 | .trackers/z-nile/issues/active/d0860/check.sh:85 | z-nile/go/internal/trackerindex/index.go:2198 |
| d0860:AC3: Raft transitions between `backlog`, `active`, and `done` update `Built` for the new active set even when layer branch refs do not change, without spawning `git log --format=%s` for non-active rafts. | .trackers/z-nile/issues/active/d0860/d0860.md:112 | .trackers/z-nile/issues/active/d0860/check.sh:86 | z-nile/go/internal/trackerindex/index.go:2149 |
| d0860:AC4: none | .trackers/z-nile/issues/active/d0860/d0860.md:170 (not a criterion; the tool derives a claim from the `none` line under Judged) | .trackers/z-nile/issues/active/d0860/check.sh:84 (not a criterion; no Judged criteria) | z-nile/go/internal/trackerindex/index.go:2135 (not a criterion; no Judged criteria) |
| d0860:AC5: OC1: Against a running `znlive` attached to the canonical checkout with 400+ historical layer branches, confirm `/api/units` and `/api/themes` respond promptly (<3s) after an unrelated ref update. | .trackers/z-nile/issues/active/d0860/d0860.md:173 | .trackers/z-nile/issues/active/d0860/check.sh:85 (Observed human playtest criterion OC1; automated proxy in AC1 and AC2) | z-nile/go/internal/trackerindex/index.go:2135 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/trackerindex/index.go | d0860:P1, d0860:AC1, d0860:AC2, d0860:AC3, d0860:AC5 |
| z-nile/go/internal/trackerindex/layer_built_test.go | d0860:AC1, d0860:AC2, d0860:AC3 |
| z-nile/go/internal/trackerindex/refs.go | d0860:P1, d0860:AC1, d0860:AC2 |
| z-nile/go/internal/trackerindex/types.go | d0860:P1, d0860:AC2, d0860:AC3 |
