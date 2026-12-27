# Review 001: R0485 (final mode)
Inputs: commit ab441031bc12537acd3885780206b9d381f7c942 (HEAD 8539529bc5 with trace-001 skeleton), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0485/R0485.md`, `.trackers/z-nile/issues/active/c0166/c0166.md`, `guesses.md`, `decisions.md`, `explainer.html`, `check.sh`, `acceptance/relevant_lessons_test.go`, `z-nile/lesson-areas.md`, `z-nile/check.sh`, `z-nile/tests/lib/engine.luau`, `z-nile/skills/*`, and Go sources under `z-nile/go/`.

### F1 [high] `## Lesson recurrence` hardcodes `since check` equal to `later` instead of measuring recurrences after `check:` was rewritten
Where: `z-nile/go/internal/cmd/metrics/lessons_sections.go:55-60` (and `z-nile/go/internal/cmd/lessons/relevance.go:154-156`)
Evidence: `printLessonRecurrence` emits `rows = append(rows, row{id: id, later: later, sinceCheck: later})`. When a lesson gains a harvest source, has its `check:` line rewritten in a subsequent commit, and gains zero new sources afterward, `./zn metrics` still prints `- <id>: later 1, since check 1` instead of `since check 0`. Meanwhile `lessons.Recurred(afterCheck, firstSource)` in `relevance.go:154` is dead code outside `lessons_test.go`.
Critique: Captured outcome (b) requires measuring whether a lesson stops its defect from recurring after it is rewritten. Hardcoding `sinceCheck: later` fakes the effectiveness metric so rewriting a lesson's `check:` line can never change `since check`. The author may be tempted to drop `since check` or shell out to `git log` once per lesson per source (creating O(lessons × sources) subprocesses).
Consequences: Computing `since check` from git history must stay fast and offline (`taste.md`, f0643) and degrade cleanly when git history is unavailable (falling back to `0` or reporting gracefully without failing `./zn metrics`).
Recommendation: Compute each recurring lesson's `sinceCheck` count in `lessons` or `metrics` by determining the commit that last modified the lesson's `check:` line and counting harvest sources added in commits after that change using `lessons.Recurred(afterCheck, firstSource)` (via a batched git read / `gitx.SessionReader` over only the recurring lessons, degrading cleanly when git history is absent). Add a unit test in `z-nile/go/internal/cmd/metrics/` using a git fixture where a lesson gains a source, rewrites `check:`, and then gains 0 and 1 subsequent sources, asserting `since check 0` after the rewrite and `since check 1` after the later recurrence.
Erred: zz-execute
Upstream: z-design

### F2 [high] `printReviewRoundsAtMax` reopens the tracker and linearly scans `tree.Items` in an O(N²) loop, causing `./zn metrics` to hang for >50s
Where: `z-nile/go/internal/cmd/metrics/lessons_sections.go:12-21,44` and `z-nile/go/internal/cmd/lessons/relevance.go:486-525`
Evidence: `printReviewRoundsAtMax` calls `lessons.CheckRounds(e.RepoRoot, it.ID, tree)` for every item in `tree.Items`. Each call runs `store.OpenTracker(dir)` (re-walking `.trackers/`), `tr.Find(id)`, `query.WalkModelsRoundsAt`, and a linear scan of `tree.Items` (O(N²)). In addition, `lessons.Load(e.RepoRoot)` is called twice (once in `printReviewRoundsAtMax`, once in `printLessonRecurrence`). Running `./zn metrics` on this worktree did not finish within 52 seconds, violating `taste.md`: "Keep everyday commands offline and fast; reach the network only when asked (2026-11-16, c0249)".
Critique: `metricsRunner` already holds `r.m.tr` (`*store.Tracker`) loaded once. The author may be tempted to cache the tracker in a package global inside `CheckRounds`, which would break parallel tests and leak state across fixtures.
Consequences: Passing an explicit preloaded `*store.Tracker`, parsed `query.ModelsRounds`, and `known` lesson map into a helper keeps all functions re-entrant and parallel-safe, and caching `lessons.Load` on `metrics.report` eliminates the duplicate full-tree load across both sections.
Recommendation: Add an explicit helper (e.g. `CheckRoundsItem`) that reuses the caller's `*store.Tracker`, preloaded `query.ModelsRounds`, `lessons.Item`, and `known` map (with `CheckRounds` calling it once for CLI `--rounds <id>`). Load `lessons.Tree` once on `metrics.report` for both `printReviewRoundsAtMax` and `printLessonRecurrence`, and skip `tr.Find`/`os.ReadFile` for items whose `it.Reviews` has neither `design-review-*` nor `final-review-*` files. Add a test in `z-nile/go/internal/cmd/metrics/` verifying both sections stay fast and produce the expected output.
Erred: zz-execute
Upstream: none

### F3 [high] Missing `z-nile/lesson-areas.md` fails open in `./zn lessons --for/--diff/--paths/--mode` and `--stale` instead of failing closed
Where: `z-nile/go/internal/cmd/lessons/lessons.go:2065-2074` and `z-nile/go/internal/cmd/lessons/relevance.go:378-385`
Evidence: `c0166.md` Design (lines 71, 130) states: "Exits 1 if `z-nile/lesson-areas.md` is missing or has parse problems." In `lessons.go:2067`, `if hasFilter && tree.HasAreas` silently skips area loading when `tree.HasAreas == false`, leaving `effAreas == nil` and exiting 0 with zero core lessons, zero area-tag matches, and zero mode-exercised skills. Similarly, `checkStaleSources` (`relevance.go:379`) returns `nil` when `!tree.HasAreas`, so a branch that deletes `z-nile/lesson-areas.md` while `origin/main` has it silently bypasses `--stale`.
Critique: Violates `zz-arch` rule 7 ("Guards fail closed") and the ticket's own Design contract. Fixing only `lessons.go` would still leave `--stale` bypassable by deleting `z-nile/lesson-areas.md` on a branch.
Consequences: Legacy fixtures without `z-nile/lesson-areas.md` only run unfiltered `lessons` or `lessons --check` (not `--for`/`--diff`/`--paths`/`--mode`), so failing closed on `hasFilter && !tree.HasAreas` keeps `TestAC2` and legacy fixtures green. In `checkStaleSources`, checking `origin/main:z-nile/lesson-areas.md` when `!tree.HasAreas` keeps fixtures without the table on `origin/main` green while refusing a branch deletion.
Recommendation: In `lessons.Run`, when `hasFilter && !tree.HasAreas`, write an error naming `z-nile/lesson-areas.md` (e.g. `lessons: missing z-nile/lesson-areas.md`) to stderr and return `1`. In `checkStaleSources`, if `!tree.HasAreas`, check whether `origin/main:z-nile/lesson-areas.md` exists and fail closed (`lessons: missing z-nile/lesson-areas.md`) if it does. Add tests in `z-nile/go/internal/cmd/lessons/lessons_test.go` covering missing `z-nile/lesson-areas.md` for `--for`, `--mode`, and `--stale` (both with and without `origin/main` having the table).
Erred: zz-execute
Upstream: none

### F4 [medium] `checkStaleSources` reads every `harvest.md` and all 409 lesson blobs from `baseSHA` even when zero harvest files changed, and omits the missing-`origin` warning
Where: `z-nile/go/internal/cmd/lessons/relevance.go:378-466`
Evidence: Running `ZN_LESSONS_HARVEST=on ./zn lessons --stale` on this branch (which changed zero `harvest.md` files) took ~10 seconds because `checkStaleSources` runs `ls-tree -r` on `baseSHA` and reads every `*/harvest.md` and every lesson file from `baseSHA`. Line 382 also returns `nil` silently when no `origin` remote exists instead of emitting the warning specified in `c0166.md:135`, and line 461 calls `StaleSource(true, true, false)` with three hardcoded constants.
Critique: `z-nile/check.sh` runs `./zn lessons --stale` on every z-nile gate when harvest is enabled; reading ~900 git blobs on a clean branch contradicts `c0166.md:164` ("walks only the git delta since `git merge-base HEAD origin/main`").
Consequences: Narrowing `baseSHA` reads to only `harvest.md` files changed/added relative to `baseSHA` (committed, staged, unstaged, and untracked) and reading `baseSHA` lesson blobs only for lessons that actually gained a source keeps clean branches fast (<100ms) while preserving full coverage of committed, staged, and working-tree edits.
Recommendation: Scope `checkStaleSources` to diff `harvest.md` paths against `baseSHA` (including unstaged/untracked `harvest.md` files) and only read `baseSHA` blobs for changed `harvest.md` files and lessons that gained a source; remove the vacuous `StaleSource(true, true, false)` call (passing real booleans); and emit a stderr warning when no `origin` remote exists. Add tests in `lessons_test.go` for missing `origin` warning and unstaged `harvest.md` changes.
Erred: zz-execute
Upstream: none

### F5 [medium] `z-nile/lesson-areas.md` maps 397 of 467 tags to `@skill`, leaving obvious domain tags unmapped to their real repository paths
Where: `z-nile/lesson-areas.md:28-491`
Evidence: `z-nile/lesson-areas.md` maps 397 tags to `: @skill` and only 70 to real repository paths or `@item`. Multiple subsystem tags sit beside path-mapped singular/plural twins yet map only to `@skill` (which matches only when editing `z-nile/skills/<skill>`): `dispatcher: @skill` (beside `dispatch`), `gates: @skill` (beside `gate`), `guard`/`guards`/`repo-fence`/`sandboxes: @skill` (beside `sandbox`/`fence`), `models-toml: @skill` (beside `models`), `land`/`landing: @skill`, `watch: @skill`, `reaper`/`signals`/`bounded: @skill`, `work`/`walk: @skill`, `sync: @skill`, `promote-check`/`promoted-specs: @skill`, and `roblox`/`rendering`/`replication`/`studio`/`ui: @skill`.
Critique: Mapping concrete code-area tags to `@skill` weakens Problem (a) and (b) ("selectable by path and area"), because `--paths z-nile/go/internal/cmd/dispatch` or `--paths z-nile/go/internal/cmd/land` will miss lessons tagged `dispatcher` or `land` unless their skill is pulled in wholesale by `mode`/`skill`.
Consequences: Mapping these domain tags to their actual repository prefixes improves `--paths` precision and downstream `c0516`/`c0517` behavior without breaking `--check` or any acceptance test.
Recommendation: Update `z-nile/lesson-areas.md` to map the obvious subsystem/domain tags (`dispatcher`, `gates`, `guard`, `guards`, `repo-fence`, `sandboxes`, `models-toml`, `land`, `landing`, `watch`, `reaper`, `signals`, `bounded`, `work`, `walk`, `sync`, `promote-check`, `promoted-specs`, `roblox`, `rendering`, `replication`, `studio`, `ui`) to their real repository-relative prefixes, and re-verify `ZN_LESSONS_HARVEST=on ./zn lessons --check` stays clean.
Erred: zz-execute
Upstream: z-design

## Code & Design checks summary
- **Correctness**: `z-nile/check.sh --affected` (`GATE PASSED (affected)`), `ZN_PROOF_CACHE=off ./zn check c0166` (`4/4 criteria passed`), and `./zn trace R0485 --check` (`ok: R0485`) passed; F1, F2, F3, F4 found in code inspection and live runs.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` shows only `A .trackers/z-nile/issues/active/c0166/acceptance/watch.txt` (written by `./zn finish`); `check.sh` and `acceptance/relevant_lessons_test.go` are untouched.
- **Weak tests**: `TestAC3` did not assert `since check 0` after a `check:` rewrite (allowing F1), and no unit test exercised missing `lesson-areas.md` under `--for`/`--stale` (F3) or `metrics` performance (F2).
- **Design adherence**: Matches `c0166.md` except F1, F3, and F4 (missing-`origin` warning and delta-only `--stale`).
- **Architecture rules**: Pure `internal/lessonareas` package (stdlib only, zero I/O); `zz-arch` rule 7 broken by F3.
- **Performance**: F2 (`./zn metrics` >52s O(N²)) and F4 (`--stale` ~10s on clean branch).
- **Repository safety**: No guard weakened; all fixtures use `t.TempDir()`, `@example.invalid`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CEILING_DIRECTORIES`, and `pickman_signal_jail -- go test`.
- **Lessons**: Checked `./zn lessons --for R0485 --diff --mode final --when build --full`.
- **Ruling line / Bounded commands / Overrides / Avoid list**: No ruling line added; commands and tests bounded; `Overrides: none` verified (`c0458/docs.spec.luau` and `c0117/docs.spec.luau` failures on `ZN_LUAU_SPECS=run` pre-exist on `origin/main`); no Avoid list conflict.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Taste**: F2 violates `taste.md` ("Keep everyday commands offline and fast; reach the network only when asked (2026-11-16, c0249)").
- **Design review of unreviewed `c0166` (`risk: normal`)**: Scope matches `./zn capture c0166` plus the 2026-11-20 `Decided with the user` line; Producer/Consumer/Lifecycle Matrix, E1–E4 (including E4 stub-fixture check), and `./zn explain c0166` (`ok`) are present and sound; no `Level:` raise needed because F1–F5 are fixable within the existing design and sequestered acceptance contract.

## Judged criteria (final mode)
- none (c0166 declares `### Judged: none`).

Verdict: changes
