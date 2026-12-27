# Review 002: R0485 (final mode)
Inputs: commit 7808b00d466cfe8557bb532a05319e5749bf7849 (fix commit 0a2472d9fac46f3d693881aeb384ec6656471947 on top of finish commit ab441031bc12537acd3885780206b9d381f7c942), `final-review-001.md`, `final-refute-001.md`, `harvest.md`, `trace-001.md`, and `git diff origin/main...HEAD`.

### F1 [high] `printLessonRecurrence` spawns O(lessons × sources) git subprocesses (hanging `./zn metrics` >52s) and miscounts moved items' `harvest.md` as post-rewrite recurrences
Where: `z-nile/go/internal/cmd/metrics/lessons_sections.go:94-171`
Evidence: Round 1 F1 warned against shelling out per lesson per source and recommended a batched git read. In `0a2472d9fa`, `printLessonRecurrence` runs `git log -G ^check: -n 1 --format=%H -- <rel>` inside `for i := range rows` (line 145) and `git show <checkSHA>:<hp>` inside `for idx, src := range sources[id]` (line 114). Running `./zn run --time 60 -- ./zn metrics` on this worktree completed `## Review rounds at max` in <1s (`00:08:01` to `00:08:01`), entered `## Lesson recurrence` at `00:08:01`, and hung until the 60s wall-clock cap (`bounded: stopped at the wall-clock limit (--time 60 s)`). In addition, `harvestPath[itemID]` (lines 95-105) stores each item's *current* HEAD path (e.g. `.trackers/z-nile/issues/done/c0001/harvest.md`); when an item was in `backlog/` or `active/` (or an earlier tracker layout) at `checkSHA` and later moved to `done/`, `git show <checkSHA>:<hp>` fails, `sourcesAt` returns an empty map, `at[id][src]` is `false`, and `afterCheck` stays `true`, falsely counting pre-rewrite sources as post-rewrite recurrences.
Critique: Violates `taste.md` ("Keep everyday commands offline and fast; reach the network only when asked (2026-11-16, c0249)") and breaks the accuracy of the `since check` effectiveness metric on every completed item that moved to `done/` after a lesson's `check:` line was rewritten. The author may be tempted to cap the number of lessons queried or silence git errors, which would still leave `since check` wrong for moved items.
Consequences: A single batched `git log` pass over `*/lessons/*.md` for `^check:` commits combined with a single batched pass (or commit-order / `ls-tree` lookup keyed by `<itemID>/harvest.md` via `gitx.SessionReader` / `git cat-file --batch`) keeps `./zn metrics` fast (<2s for both lesson sections) and tracks items across lifecycle directory moves (`backlog/` → `active/` → `done/`).
Recommendation: Replace the per-lesson `git log -G` and per-blob `git show` subprocess loops in `printLessonRecurrence` with batched git reads (one `git log -G '^check:'` pass to collect the latest `check:` commit per lesson path, and a batched `git` pass or `gitx.SessionReader` lookup that resolves each item's `harvest.md` by item ID even when it moved directories between `checkSHA` and HEAD). Verify `./zn metrics` finishes end-to-end well under 15s on this worktree, and add a case in `z-nile/go/internal/cmd/metrics/lessons_sections_test.go` where an item's `harvest.md` moves from `active/` to `done/` after a `check:` rewrite and still reports `since check 0`.
Erred: zz-execute
Upstream: none

### F2 [high] Layer `c0166` was not re-finished after commit `0a2472d9fac4`, leaving `./zn trace R0485` broken and `trace-001.md` stale
Where: branch `R0485/1/c0166` (commit `0a2472d9fac46f3d693881aeb384ec6656471947`, `.trackers/z-nile/rafts/active/R0485/trace-001.md`)
Evidence: Running `./zn trace R0485` exits 1 with `c0166 is not finished: ./zn finish c0166`. Running `./zn trace R0485 --check --file .trackers/z-nile/rafts/active/R0485/trace-001.md` exits 1 with `row Commit, commit: table is stale (commit 0a2472d9fac4 added to R0485/1/c0166 after trace.md)` and `row z-nile/go/internal/cmd/metrics/lessons_sections_test.go, file: changed source file missing from table`.
Critique: `zz-execute/SKILL.md` (Phase 5 step 3) requires running `./zn finish <issue>` whenever a review fix modifies a layer's source files, and `zz-review/SKILL.md` (Final mode item 2) marks any `./zn trace <R-id> --check` failure or post-trace source commit as a high finding. Leaving `0a2472d9fac4` un-finished on top of `ab441031bc` breaks `./zn trace R0485` and prevents `./zn done R0485` from landing.
Consequences: Re-finishing `c0166` after fixing F1 squashes the layer cleanly into its finished commit, updates `results.txt` and `acceptance/watch.txt`, and lets `./zn trace R0485` and `./zn trace R0485 --check` pass.
Recommendation: After fixing F1, run `./zn finish c0166` to re-finish the layer, regenerate the trace skeleton with `./zn trace R0485`, and confirm `./zn trace R0485 --check` exits 0.
Erred: zz-execute
Upstream: none

## Round 1 resolution summary
- **F1**: Re-raised above as Round 2 F1 (performance regression in `printLessonRecurrence` + moved-item `harvest.md` lookup bug).
- **F2**: Accepted. `## Review rounds at max` now finishes in <1s on this worktree; `lessons.Load` is cached on `metrics.report` and `CheckRoundsItem` reuses preloaded tracker/limits/known maps without package globals.
- **F3**: Accepted. `lessons.Run` fails closed on missing `z-nile/lesson-areas.md` for `--for`/`--diff`/`--paths`/`--mode`, `checkStaleSources` fails closed when `origin/main:z-nile/lesson-areas.md` exists, and `TestFailClosedMissingAreasAndStaleDelta` passes.
- **F4**: Accepted. `ZN_LESSONS_HARVEST=on ./zn lessons --stale` runs in 0.517s wall (0.10s user CPU), diffs only `*harvest.md` against `baseSHA`, passes real booleans to `StaleSource`, and warns when `origin` is absent.
- **F5**: Accepted. All 23 named domain tags (plus `rework`) now map to real repository prefixes in `z-nile/lesson-areas.md`, and `ZN_LESSONS_HARVEST=on ./zn lessons --check` reports zero errors on `z-nile/lesson-areas.md`.

## Delta checks summary
- **Gate & acceptance**: `z-nile/check.sh --affected` (`GATE PASSED (affected)` in 113.3s), `ZN_PROOF_CACHE=off ./zn check c0166` (`4/4 criteria passed`), and `go test -count=1 ./internal/cmd/lessons ./internal/cmd/metrics ./internal/lessonareas` passed.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/c0166/acceptance/watch.txt` (generated by `./zn finish`); zero adapted (`M`) files under `acceptance/` (`check.sh` and `acceptance/relevant_lessons_test.go` are unchanged from `origin/main`).
- **Trace**: `./zn trace R0485` fails (`c0166 is not finished: ./zn finish c0166`) and `./zn trace R0485 --check` reports commit `0a2472d9fac4` added after `trace.md` (F2).
- **Taste**: F1 violates `taste.md` ("Keep everyday commands offline and fast; reach the network only when asked (2026-11-16, c0249)").

## Judged criteria (final mode)
- none (c0166 declares `### Judged: none`).

Verdict: changes
