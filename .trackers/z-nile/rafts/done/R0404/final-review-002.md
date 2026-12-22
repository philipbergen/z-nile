# Review 002: R0404 (final mode)
Inputs: commit `7b5f40284f` (layer `a26e8ff8e2`), `git diff cfc03eee74..HEAD`, `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0404/final-review-001.md`, `.trackers/z-nile/rafts/active/R0404/final-refute-001.md`, `.trackers/z-nile/rafts/active/R0404/trace-002.md`.

## Round 1 findings verification
- **F1 (Outbox question/approval deduplication)**: verified fixed in `z-nile/app/live.js:2261-2296`. `outById` now merges duplicate IDs with `kind === "question"` taking precedence over `kind === "approval"` and combines both `why` strings without duplicating into `blocking` or `opportunistic` rows in `renderOutbox`.
- **F2 (`[data-gv-jump]` filter adjustment and `.gv-xdep` attributes)**: verified fixed in `z-nile/app/live.js:2469-2473` and `z-nile/app/live.js:4585-4621`. `.gv-xdep` links now carry `data-gv-jump-trib` and `data-gv-jump-proj`, and the `[data-gv-jump]` handler resolves `targetUnit`/`targetState` from `godModel()` to adjust conflicting `GV.projects`, `GV.tributaries`, `GV.states`, `GV.doneScope`, and `GV.query` and resets `_elkLastKey = ""` whenever any filter changes.
- **F3 (`ITEM_CACHE` `If-None-Match` revalidation on updates/refresh)**: verified fixed in `z-nile/app/live.js:2659`, `3377-3381`, `4256`, and `4471-4481`. `markItemsStale()` transitions `"ok"` entries to `"stale"` while preserving `etag` and `data`, is called on `/api/units` updates and `refresh-god` (instead of `ITEM_CACHE.clear()`), and `renderSidepane` renders cached `data` across `"ok"`, `"stale"`, and `"loading"` states while `ensureItemDetail` sends `If-None-Match`.
- **F4 (`GET /api/item/<id>` Go and Node acceptance specs)**: verified fixed in `z-nile/go/internal/trackerindex/{types.go,index.go,itemview.go,parity_test.go}`. `DisplaySpecs` collects `*.spec.luau`, `*_test.go`, `*.test.mjs`, and `*.node.js` (excluding `watch.txt`) for `ItemJSON` and raft `member_items.SpecCount`, while keeping `AcceptanceSpecs` strictly `*.spec.luau` for approval-hash parity. `TestItemJSONIncludesGoAndNodeSpecsExcludesWatch` passes.

## Code & verification checks
- **Correctness**: `ZN_PROOF_CACHE=off ./zn check f0712` passed 6/6 criteria (`AC1`–`AC6`); `go test` passed on `./internal/trackerindex` (including `TestItemJSONIncludesGoAndNodeSpecsExcludesWatch`), `./internal/web`, `./internal/livecmd`, `./internal/cmd/board`, and `./internal/cmd/livefacts`.
- **Trace**: `./zn trace R0404 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0404/trace.md` passed (`ok: R0404`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/f0712/acceptance/watch.txt`; sequestered `check.sh` and acceptance specs are untouched.
- **Regressions / Repository safety**: no new defects introduced in the round-2 diff (`cfc03eee74..HEAD`); `Overrides: none` holds; all tests use `t.TempDir()` fixtures.

## Judged criteria (final mode)
- none (f0712 has no Judged criteria)

Verdict: approve
