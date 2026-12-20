# Review 002: R0343 (final mode)
Inputs: commit d1f79c9fc500fae7e367936b572ca650774fa85e (HEAD, top layer faf67be8cf1b44a636b9af25eb34ed821243635e) vs origin/main (d7ecd3ea1cd245fd3cfd8674d480549bfbeec04c) and round-1 diff `git diff 9017762edaecd7aacb6cb65ad7a148990facf1e9..HEAD`; `.trackers/z-nile/rafts/active/R0343/{R0343.md,final-review-001.md,final-refute-001.md,trace.md}`; `z-nile/go/internal/trackerindex/{index.go,types.go,parity_test.go}`; `z-nile/app/{index.html,live.js}`; `z-nile/tests/tooling/app-{surfaces,live,links,md,md-real}.node.js`; promoted specs under `z-nile/tests/acceptance/{f0483,f0578,f0579,f0580,f0588,c0596}/`.

### F1 [high] `trackerindex.loadDoneAtLocked` (round-1 F1 fix) returns zero git `done/` arrival timestamps on the real repository because `git log` omits `-m --first-parent` and processes `A`/`D` line-by-line across root-relocation commits
Where: `z-nile/go/internal/trackerindex/index.go:530-665`
Evidence: Three defects in the new `loadDoneAtLocked` implementation break live `done` `since` timestamps on `origin/main`:
1. `index.go:538` runs `git log mainSHA --reverse --name-status --no-renames --format=%x1e%cI -- <doneDocPath>` without `-m --first-parent` (unlike `spendutil.HistoryLogArgs` at `z-nile/go/internal/cmd/spendutil/history.go:56`). Because `./zn done` lands rafts onto `main` as merge commits, `git log --name-status` prints empty commit bodies for every merge commit. Verified against `origin/main`: `0` done arrivals after `2026-12-03` are parsed without `-m --first-parent` (missing `R0316`, `c0631`, `d0646`, `R0341`, `f0643`, etc.), versus `4253` file lines / `551` total done items with `-m --first-parent`.
2. `index.go:558-568` applies `D` (`delete(out, id)`) and `A` (`out[id] = sec`) line-by-line inside a single commit instead of aggregating added vs deleted IDs per commit (unlike `spendutil/history.go:290-320` `dateTouches`). In root-relocation commit `686f4ac28b` (`c0489`), `A .trackers/*/issues/done/<id>/<id>.md` sorts alphabetically before `D */.tracker/issues/done/<id>/<id>.md` (`'.' < 'a'`), so `A` is ignored (entry exists) and `D` immediately executes `delete(out, id)`. Verified against `origin/main`: all `332` of `332` pre-`c0489` done items are wiped by `D`-after-`A`, leaving the git log pass with `0` of `551` entries on the real repository. Every done unit then falls through to committed-spend fallback, substituting spend-row dates for git `done/` arrival timestamps, scanning hundreds of spend dirs via `ls-tree`/`cat-file`, and leaving spend-less done items/rafts with `since: nil`.
3. In the spend fallback (`index.go:591-598, 645-652`), member issues of an undated `done` raft are inserted into `missingIssues` even when `out[mid]` already holds a git arrival timestamp, and `index.go:648` unconditionally assigns `out[id] = at`, overwriting the member issue's real git `done/` timestamp with its spend timestamp.
Critique: Round-1 F1's fix appears green in `TestDoneSinceParityAndWarmCache` only because the test creates linear single-parent commits in `.trackers/` without testing a `--no-ff` merge commit or a cross-root move (`z-nile/.tracker/...` -> `.trackers/z-nile/...`). Fixing only `-m --first-parent` without per-commit `A`/`D` aggregation would still wipe all 332 pre-`c0489` done items, and fixing only `A`/`D` aggregation without `-m --first-parent` would still miss every merge-landed item since `c0489`.
Consequences: Passing `-m --first-parent` and aggregating per-commit `added` and `deleted` sets (`for id in deleted - added { delete(out, id) }`, then `for id in added { if _, exists := out[id]; !exists { out[id] = sec } }`) matches `spendutil/history.go`'s arrival semantics on both merge landings and cross-root moves in ~0.28 s on `origin/main` while keeping warm `Get` hits at 0 git calls and avoiding hundreds of unnecessary spend fallback `ls-tree`/`cat-file` reads. Guarding line 647 with `if _, exists := out[id]; !exists` prevents raft spend fallback from clobbering member issues' git timestamps.
Recommendation:
1. In `z-nile/go/internal/trackerindex/index.go` `loadDoneAtLocked`, pass `"-m", "--first-parent"` to `git log`, collect per-commit `added` and `deleted` ID sets before updating `out` (`delete` only IDs in `deleted` that are not in `added`, then record `sec` for IDs in `added` not yet in `out`), and guard the spend-fallback write at line 647 with `if _, exists := out[id]; !exists`.
2. In `z-nile/go/internal/trackerindex/parity_test.go` `TestDoneSinceParityAndWarmCache`, add regression cases for (a) a `--no-ff` merge commit moving a raft + issue into `done/` (matching `./zn done`) and (b) a root-relocation commit moving a `done/` item from `z-nile/.tracker/issues/done/<id>/<id>.md` to `.trackers/z-nile/issues/done/<id>/<id>.md` in one commit, verifying its original `done/` timestamp is preserved.
Erred: zz-execute
Upstream: zz-test

### F2 [high] River canvas CSS stacking order (round-1 F6 fix) buries `<svg class="gv-edges">` and `<div class="gv-band">` behind opaque `.gv-col` backgrounds, making intra-column arrows and band dividers invisible in browsers
Where: `z-nile/app/index.html:171-189`, `z-nile/app/live.js:1899,2164,2185-2194`
Evidence: In `z-nile/app/live.js:2188-2193`, `renderRiver()` emits `<div class="gv-canvas">` containing three siblings in order: `<div class="gv-band">`, `<svg class="gv-edges">`, and `<div class="gv-cols">`. In `z-nile/app/index.html:171-188`:
- `.gv-band` has `position: absolute; z-index: 1`;
- `.gv-edges` has `position: absolute; z-index: 1`;
- `.gv-cols` has `position: relative; z-index: 2`, creating a stacking context ABOVE both `.gv-band` and `.gv-edges`;
- inside `.gv-cols`, every `<section class="gv-col" style="left:...;width:...;height:<svgH>px">` has an opaque `background: var(--bg)` spanning the full canvas height.
Because `.gv-cols` sits at `z-index: 2` over `.gv-edges` (`z-index: 1`) and `.gv-band` (`z-index: 1`), every opaque tributary column paints directly on top of the SVG edge layer and band divider layer. In a real browser (`OC1`), all intra-column SVG arrows, all arrowheads entering/leaving cards, and all Done/Running/Backlog band lines and headers across the columns are completely hidden behind `.gv-col`.
Additionally, `.gv-node` (`index.html:178`, `live.js:1899,2164`) now fixes `height: 88px; overflow: hidden`: a raft card with a 2-line title (`~31px`), metadata row (`~22px`), `.gv-members` row (`~26px`), padding (`16px`), and grid gaps (`8px`) needs `~104px`, so `.gv-members` links risk vertical clipping.
Critique: Headless DOM checks in `app-live.node.js` verify `data-x`/`data-y` and SVG `width`/`height`/`viewBox` attributes without verifying CSS stacking order, so this visual regression is invisible to the unit assertions while breaking `OC1` on first open. Simply raising `.gv-edges` above `.gv-cols` (e.g. `z-index: 3`) would draw SVG lines ON TOP of the `.gv-node` cards instead of behind them.
Consequences: Removing `z-index: 2` from `.gv-cols` (so neither `.gv-cols` nor `.gv-col` creates a stacking context above `.gv-canvas`) lets `.gv-col`'s opaque background paint at stacking level 0 behind `.gv-band` (`z-index: 1`) and `.gv-edges` (`z-index: 2`, `pointer-events: none`), while `.gv-node` (`position: absolute; z-index: 3`) paints above the edges and `.gv-col-h` (`position: sticky; z-index: 4`) stays above cards when scrolling. Increasing `NODE_H` / `ROW_STEP` (e.g. `NODE_H = 104`, `ROW_STEP = 156`) keeps raft `.gv-members` links unclipped without changing any deterministic edge formula.
Recommendation:
1. In `z-nile/app/index.html`, remove `z-index: 2` from `.gv-cols` (keep `.gv-cols{position:relative}` and `.gv-col` without a trapping `z-index`), keep `.gv-band` at `z-index: 1`, set `.gv-edges` to `z-index: 2`, `.gv-node` to `z-index: 3`, and `.gv-col-h` to `z-index: 4`.
2. In `z-nile/app/live.js:1899`, increase `NODE_H` and `ROW_STEP` (e.g. `NODE_H = 104`, `ROW_STEP = 156`) so raft cards with two-line titles and `.gv-members` links do not clip inside `overflow: hidden`.
3. Add a CSS stacking check in `z-nile/tests/tooling/app-live.node.js` asserting `.gv-cols` has no `z-index` trapping `.gv-col` above `.gv-edges` and that `z-index` satisfies `gv-band < gv-edges < gv-node < gv-col-h`.
Erred: zz-execute
Upstream: zz-test

### F3 [medium] Switching drawers from a direct `#/coverage` or `#/setup` route leaves `st.view` pointing at the old drawer, re-opening it on top of the new drawer on the next refresh
Where: `z-nile/app/live.js:3145-3159`
Evidence: `open-setup` (`live.js:3145-3151`) and `open-coverage` (`live.js:3153-3158`) call `clearDrawerRoute()` only when toggling the clicked drawer OFF (`if (!GV.setupOpen)` / `if (!GV.coverageOpen)`), not when switching away from the OTHER drawer opened by `st.view`. Reproduced with `app-page-harness.js`: loading `#/coverage#t=deadbeef` yields `cov=true, setup=false`; clicking `[data-gv-act="open-setup"]` sets `cov=false, setup=true` while leaving `st.view === "coverage"`; calling `renderView()` (as on the next 15s `refresh()` or SSE `repaint()`) invokes `paintCoverage()` (`live.js:3032`), which forces `GV.coverageOpen = true`, leaving BOTH drawers open (`cov=true, setup=true`). Symmetrically, `#/setup` -> `[data-gv-act="open-coverage"]` -> `renderView()` re-opens Setup over Coverage.
Critique: Round-1 F4 fixed explicit close clicks (`close-coverage`, `close-setup`, `close-sidepane`), but missed cross-drawer switches between the top-bar Setup and Coverage buttons.
Consequences: Calling `clearDrawerRoute()` unconditionally at the start of `open-setup` and `open-coverage` (or whenever `st.view !== "god"`) transitions `st.view` to `"god"` cleanly without disturbing `GV.setupOpen` / `GV.coverageOpen` state or explicit `hashchange` navigation back to `#/setup` or `#/coverage`.
Recommendation: In `z-nile/app/live.js:3145-3158`, call `clearDrawerRoute()` whenever `open-setup` or `open-coverage` runs (replacing the conditional `if (!GV.setupOpen)` / `if (!GV.coverageOpen)` guards), and add a regression case in `z-nile/tests/tooling/app-live.node.js` testing `#/coverage` -> `[data-gv-act="open-setup"]` -> `renderView()`, asserting `[data-drawer="coverage"]` remains `data-open="false"` while `[data-drawer="setup"]` remains `data-open="true"`.
Erred: zz-execute
Upstream: zz-test

## Round 1 dispositions
- **F1 (round 1)**: Re-raised as **F1 [high]** above (`loadDoneAtLocked` misses merge commits and wipes pre-`c0489` done items on `D`-after-`A` root moves, plus raft spend fallback can overwrite a member's git timestamp).
- **F2 (round 1)**: Accepted (verified fixed). `f0578/surfaces.test.mjs` (3/3), `f0578/gate-checks.test.mjs` (4/4), `f0580/colours.test.mjs` (3/3), `f0580/surfaces.test.mjs` (4/4), `c0596/mutants.mjs page` (exit 0), `f0578/live-table.test.mjs` (5/5), `f0579/{views,flow,colours}.test.mjs` (17/17), `f0580/{approvals,views}.test.mjs` (9/9), `f0588/list.test.mjs` (7/7), `f0483/setup-ui.node.js`, `app-surfaces.node.js`, and `app-md-real.node.js` all pass. Confirmed the `c0596/mutants.mjs gate` `AC13` mismatch is pre-existing in the promoted `c0596` regex (the mutant is killed at `gate-checks.test.mjs:234` before line 236).
- **F3 (round 1)**: Accepted (verified fixed). `saveSetup()` now checks `st.view === "setup" || GV.setupOpen` (`live.js:2901`); verified with `app-live.node.js` and `f0483/setup-ui.node.js`.
- **F4 (round 1)**: Partially fixed; cross-drawer switch bug raised as **F3 [medium]** above. Direct `#/coverage`, `#/setup`, `#/ticket/<id>`, `#/project/<p>` close/clear persistence is verified fixed.
- **F5 (round 1)**: Accepted (verified fixed). `[data-region="outbox-note"]` syncs cleanly in `paintGod(true)` without disturbing the four `god.outbox-*` mock slots; positive and negative checks pass in `app-live.node.js`.
- **F6 (round 1)**: Geometry fixed, but CSS stacking regression introduced; raised as **F2 [high]** above.
- **F7 (round 1)**: Accepted (verified fixed). Cycle-safe transitive `gv-edge-up`/`gv-edge-down` highlighting and `topoMembers()` ordering for both river raft hull and Item Sidepane pass in `app-live.node.js` and `app-links.node.js`.
- **F8 (round 1)**: Accepted (verified fixed). `gvt-from`/`gvt-to` `data-k`, `withFocus()` around `paintGodTop()`, layered `Escape` handling, `focus-running` toggle, and dead `.gv-node-meta` removal all verified in `app-live.node.js`.

## Code mode checks
- **Correctness**: Re-ran `./zn check f0630` (proof-cache hit), `z-nile/check.sh --affected` (`app page (node)` passed; `go test` failed only on pre-existing running `znlive` daemon leak in `query`/`work`, both of which pass with `ZN_TEST_POOL=off`), `gofmt -l`, `go vet`, `sigguard`, `ZN_TEST_POOL=off go test ./internal/trackerindex/... ./internal/cmd/livefacts/...`, all tooling node suites (`app-{surfaces,live,links,md,md-real}.node.js`, `f0483/setup-ui.node.js`), and all promoted `.test.mjs` specs + `c0596/mutants.mjs page`. Found 2 high and 1 medium defects in the round-1 revision (F1–F3).
- **Sequestration**: No new edits to sequestered `check.sh` or `acceptance/*.mjs` files since round 1 (`approval.md` `4a72f374392f`, `./zn approve f0630 --check` exit 0). Pass.
- **Weak tests**: `TestDoneSinceParityAndWarmCache` lacks merge-commit and root-relocation cases (F1); `app-live.node.js` lacks river CSS stacking-order and cross-drawer route-switch checks (F2, F3).
- **Design adherence**: Preserves captured scope and design; F1 and F2 are required so live `./zn app` (`OC1`) actually displays git-dated Done units and visible SVG edges/bands.
- **Architecture rules**: `trackerindex` remains free of `internal/cmd/*` imports, stdlib-only, `gofmt`/`go vet`/`sigguard` clean; `index.html` restores `<script id="kit">` parity (`money`, `prng`, multi-line `KIT`).
- **Performance**: `TestHotIndexLatency` median 266 µs, warm `Get` hits perform 0 git calls; fixing F1 eliminates hundreds of unnecessary spend fallback `ls-tree`/`cat-file` reads on real `origin/main`.
- **Judged criteria**: None (`f0630.md` defines no Judged criteria).
- **Repository safety**: `sigguard .` passed clean; no guard file modified; `TestDoneSinceParityAndWarmCache` uses isolated `t.TempDir()` fixtures.
- **Everything in the first round**: Round 2 checked only round-1 answers and defects introduced in those changes.
- **Lessons**: Checked `./zn lessons`; no existing lesson violated.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` line added.
- **Bounded commands**: No unbounded processes introduced in the revision.
- **Overrides**: All promoted `.test.mjs` specs on `f0630.md`'s `Overrides:` line and `c0596/mutants.mjs page` now pass green.
- **Mutants**: `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish**: Re-checked round-1 findings F1–F8 and `OC1` against the revised diff end to end.
- **Evidence verification**: `./zn trace R0343 --check` passes (`ok: R0343`); every finding cites observed command output and `file:line` evidence.
- **Code simplification**: Dead `.gv-node-meta` removed; `.gv-band`/`.gv-band-h` and `.gv-edge-up`/`.gv-edge-down` wired into the DOM.

## Judged criteria (final mode)
- none (f0630 defines no Judged criteria)

Verdict: changes
