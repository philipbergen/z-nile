# Review 001: R0404 (final mode)
Inputs: commit `cfc03eee74` (layer `0f34fa3082`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0404/R0404.md`, `.trackers/z-nile/issues/active/f0712/f0712.md`, `.trackers/z-nile/issues/active/f0712/check.sh`, `.trackers/z-nile/issues/active/f0712/acceptance/{api_test.go,godview-elk.test.mjs}`, `./zn capture f0712`, `taste.md`, `z-nile/README.md`, `z-nile/settings.toml`.

### F1 [medium] Outbox silently drops Questions & Open Rulings for any item that also appears in `/api/approvals`
Where: `z-nile/app/live.js:1323-1359` (`waitingItems`) and `z-nile/app/live.js:2258-2285` (`buildModel`)
Evidence: `waitingItems` pushes `/api/approvals` items (`kind: "approval"`) before `/api/units` items (`kind: "question"`). `buildModel` then iterates `waitList` in order with `if (seenOut.has(w.id)) continue; seenOut.add(w.id);`. When a ticket is present in `/api/approvals` AND also has `has_questions: true` or `has_open_human: true` in `/api/units`, `seenOut` keeps the `"approval"` entry and drops the `"question"` entry, so the item never renders in `data-outbox-group="questions"` (`Questions & Open Rulings`) or on the Outbox `Questions` tab—contradicting `waitKindOf` at `z-nile/app/live.js:1821`, which explicitly gives `"question"` priority over `"approval"`.
Critique: Operators triaging open questions and rulings on the Outbox `Questions` tab will miss any ticket that also waits for approval. Simply removing `seenOut` in `buildModel` would break AC3 deduplication by rendering the same item twice on the `All` tab (once in `Questions & Open Rulings` and again in `Blocking`/`Opportunistic`).
Consequences: Giving `"question"` entries precedence during `buildModel` deduplication (merging both `why` strings when an item has both an approval wait and a question/open ruling) keeps each item rendered once on the `All` tab, surfaces it in `Questions & Open Rulings` (matching `waitKindOf` and the workflow rule that open questions/rulings must be resolved before approving), and does not lose the approval context in its `why` line.
Recommendation: In `buildModel` (`z-nile/app/live.js:2258-2285`), deduplicate `waitList` by `id` with `kind === "question"` taking precedence over `kind === "approval"` (preserving both reasons in `why` when both exist), and add a test case with a unit present in both `/api/approvals` and `/api/units` (`has_open_human: true`) asserting it renders in `data-outbox-group="questions"` and not in `blocking` or `opportunistic`.
Erred: zz-execute
Upstream: z-design

### F2 [medium] `[data-gv-jump]` navigation does not adjust conflicting state, doneScope, or search filters, and card `.gv-xdep` links omit tributary/project attributes
Where: `z-nile/app/live.js:4565-4585` (`[data-gv-jump]` click handler) and `z-nile/app/live.js:2450-2454` (`renderNode` `.gv-xdep` links)
Evidence: Clicking a `[data-gv-jump="<id>"]` link only checks `GV.projects` and `GV.tributaries` against `data-gv-jump-proj` and `data-gv-jump-trib`. If the target unit's state is excluded by `GV.states` (for example, after clicking `Hide` Done or `Focus running`), or if `GV.doneScope === "related"` hides a `done` target, or if `GV.query` does not match `<id>`, the handler leaves those filters untouched so the target node is never rendered in the river and `scrollToNode(jid)` finds nothing. In addition, `renderNode` emits `.gv-xdep` links (`live.js:2450-2454`) with `data-gv-jump` but without `data-gv-jump-trib` or `data-gv-jump-proj`, so clicking a card's cross-tributary badge under an active project/tributary filter fails to adjust those filters.
Critique: Design §2 requires that `[data-gv-jump="<targetId>"]` "clears/adjusts any conflicting project/tributary/state filter, opens `<targetId>` in the Sidepane, and focuses it in the river (round-trip jump)". Adding `data-gv-jump-state` attributes only to portal rows would still leave `.gv-xdep` links and `GV.query`/`GV.doneScope` broken.
Consequences: Resolving the target unit from `godModel()` (`indexById.get(jid)` and `stateOf.get(jid)`) inside the `[data-gv-jump]` handler handles portal links, `.gv-xdep` card badges, and sidepane dependency links uniformly. Clearing `GV.query` when non-empty and switching `GV.doneScope = "all"` when jumping to a hidden `done` unit guarantees the target node is mounted before `_pendingScrollId` scrolls to it; note that `_elkLastKey` must be reset whenever any of `GV.states`, `GV.doneScope`, or `GV.query` changes.
Recommendation: In the `[data-gv-jump]` handler (`z-nile/app/live.js:4565-4585`), look up `jid` in `godModel().indexById` (and `stateOf`) to determine its project, tributary, and state; clear/adjust conflicting `GV.projects`, `GV.tributaries`, `GV.states`, `GV.doneScope` (to `"all"` if targeting a `done` unit), and `GV.query` (when non-empty and non-matching); reset `_elkLastKey = ""` when any filter changes; and add tests for jumping when `GV.states` hides the target state and when clicking a card `.gv-xdep` link under an active tributary filter.
Erred: zz-execute
Upstream: z-design

### F3 [medium] Sidepane `ITEM_CACHE` never sends `If-None-Match` and never refreshes after `/api/units` updates
Where: `z-nile/app/live.js:3366-3397` (`ensureItemDetail`) and `z-nile/app/live.js:4457` (`refresh-god`)
Evidence: `ensureItemDetail` returns early when `prev && (prev.status === "loading" || prev.status === "ok")`, nothing marks cached entries stale when `/api/units` updates via SSE/polling, and manual `refresh-god` calls `ITEM_CACHE.clear()` which deletes every stored `etag`. Consequently, `const hdrs = rec.etag ? { "If-None-Match": rec.etag } : {};` at line 3376 is unreachable dead code, and once an item is opened in the Sidepane its details stay stale across subsequent commits/approvals until a manual Refresh.
Critique: Design §4 specifies that the browser adapter "lazily fetches `GET /api/item/<id>` with weak-ETag `If-None-Match` caching". Calling `ITEM_CACHE.clear()` on `/api/units` updates would fix staleness but still discard ETags and defeat `304 Not Modified` caching.
Consequences: Transitioning `"ok"` entries to `"stale"` (keeping `etag` and `data`) on `/api/units` updates and `refresh-god` lets `renderSidepane` keep displaying the existing `rec.data` without flicker while `ensureItemDetail` sends `If-None-Match: rec.etag`, taking the `304` fast path for unchanged items and updating `rec.data` when changed.
Recommendation: Add a `markItemsStale()` helper that sets `rec.status = "stale"` on `"ok"` entries in `ITEM_CACHE` while preserving `etag` and `data`, call it when `/api/units` updates and on `refresh-god` (instead of `ITEM_CACHE.clear()`), allow `renderSidepane` to render `detailRec.data` when `status` is `"ok"`, `"stale"`, or `"loading"` with existing `data`, and add a test verifying revalidation sends `If-None-Match` and preserves `data` on `304`.
Erred: zz-execute
Upstream: none

### F4 [medium] `GET /api/item/<id>` returns empty `specs: []` for Go and Node acceptance specs (including `f0712` itself)
Where: `z-nile/go/internal/trackerindex/index.go:466,952,962,2145` and `z-nile/go/internal/trackerindex/itemview.go:179-188`
Evidence: `trackerindex` only collects `acceptance/*.spec.luau` into `IndexedItem.AcceptanceSpecs`, and `encodeItemView` reads only `it.AcceptanceSpecs`. Under `c0720`, new z-nile tickets—including `f0712` itself (`acceptance/api_test.go`, `acceptance/godview-elk.test.mjs`)—have Go/Node acceptance files under `acceptance/` and no `.spec.luau` files, so `GET /api/item/f0712` returns `specs: []` and the Sidepane Tests tab omits their acceptance specs.
Critique: `f0712`'s Solution and AC4 require `GET /api/item/<id>` to return full unclipped acceptance specs for items. Widening `IndexedItem.AcceptanceSpecs` directly in `index.go` could change approval-hash parity with `trackerfmt` if `trackerfmt` still hashes only `.spec.luau` files.
Consequences: Keeping `AcceptanceSpecs` unchanged for approval-hash parity while storing displayable non-`watch.txt` acceptance spec files (`*.spec.luau`, `*_test.go`, `*.test.mjs`, `*.node.js`) on `IndexedItem` (e.g. `DisplaySpecs`) or reading them into `itemview.go` preserves approval hashing while ensuring Go, Node, and Luau acceptance specs all appear in `/api/item/<id>` and the Tests tab (with `watch.txt` excluded).
Recommendation: Index non-`watch.txt` acceptance spec files (`*.spec.luau`, `*_test.go`, `*.test.mjs`, `*.node.js`) for `ItemJSON` without changing `AcceptanceSpecs` approval-hash parity, and add a test in `z-nile/go/internal/trackerindex/parity_test.go` seeding `acceptance/api_test.go`, `acceptance/ui.test.mjs`, and `acceptance/watch.txt` to verify `ItemJSON` returns the two spec files and excludes `watch.txt`.
Erred: zz-execute
Upstream: z-design

## Code & design checks summary
- **Correctness**: `ZN_PROOF_CACHE=off ./zn check f0712` passed 6/6 criteria (`AC1`–`AC6`, including `app-surfaces`/`app-live`/`app-links`/`app-md`, `f0483`/`f0630`/`f0703` promoted suites, `gofmt`, `go vet`, `sigguard`, and `go test` on `./internal/web`, `./internal/trackerindex`, `./internal/cmd/livefacts`, `./internal/cmd/board`, `./internal/livecmd`, `./internal/modtest`). `z-nile/check.sh --affected` was started and still running its ~90-package Go reverse-dependency closure after 8m under host contention (stopped once `Verdict: changes` was established by F1–F4). Four medium defects found (F1–F4).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/f0712/acceptance/watch.txt` (generated by `./zn finish` per `zz-test`); `check.sh`, `acceptance/api_test.go`, and `acceptance/godview-elk.test.mjs` are untouched.
- **Weak tests**: Acceptance and unit tests cover main paths and negative cases, but missed the four edge cases in F1–F4.
- **Design adherence**: Matches `f0712.md` except F1–F4.
- **Architecture rules (`zz-arch`)**: Pure `LiveApp.make` has zero DOM measurement; Go code is stdlib-only, no CGO, read-only `GET /api/item/` gated behind `Host`/`Origin`/`Sec-Fetch-Site`/method checks in `web.Handler.ServeHTTP`; `TestRoutesAreTheReviewedSet` updated.
- **Performance**: Weak-ETag `304` supported server-side (client `If-None-Match` broken per F3); `/api/item/<id>` lazy from RAM with 64 KiB cap; ELK runs only on visible connected nodes per tributary.
- **Repository safety**: All test fixtures use `t.TempDir()` with `@example.invalid`; `check.sh` copies `go/` to `.cache/f0712-go-$$` and runs `pickman_signal_jail -- go test`; no guard weakened.
- **Lessons**: `./zn lessons` returned no prior matching lessons; `[gate] lessons_harvest = "suspended"` on `origin/main`.
- **Ruling lines**: `f0712.md` carries `Ruled (user, 2026-12-21)` from capture commit `9939511e5f` (unchanged in this branch).
- **Bounded commands**: Prep experiments used `./zn run --time ...`; no unbounded background commands added.
- **Regressions & Overrides**: `Overrides: none`; zero promoted acceptance specs modified.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Avoid list & Taste**: Zero purple, theme CSS tokens only, single God View; 64 KiB cap on `/api/item/<id>` is explicitly approved in `f0712.md` (`approval.md`) and distinct from the `f0437` approval-walk Avoid entry.
- **Unreviewed design (`f0712`, `risk: normal`)**: Design checks pass (scope matches `./zn capture f0712`, Producer/Consumer/Lifecycle Matrix complete, E1–E3 run with fallbacks); no `Level:` raise needed.

## Judged criteria (final mode)
- none (f0712 has no Judged criteria)

Verdict: changes
