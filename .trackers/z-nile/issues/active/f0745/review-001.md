Commit: 92a7f40d30b3f345681b52ef02da5f776115b9e1
Patch: 2f1c4482c2b134d39d7ac21e63c516e26a34c187
# Review 001: f0745 (code mode)
Inputs: 92a7f40d30b3f345681b52ef02da5f776115b9e1 (git diff origin/main...HEAD: z-nile/app/{index.html,live.js}, z-nile/go/internal/trackerindex/{types,index,webviews,itemview,trackerindex_test}.go, z-nile/go/internal/web/{units,units_test}.go, z-nile/tests/tooling/app-live.node.js; .trackers/z-nile/issues/active/f0745/{f0745.md,check.sh,guesses.md,decisions.md,harvest.md,mockup/index.html,acceptance/temporal_god_view_test.go}; .trackers/z-nile/rafts/active/R0569/R0569.md; taste.md; z-nile/README.md)

### F1 [high] Real `trackerindex` rafts omit `decisions_count`/`decisions_none`, hiding `Walk` and `Walkthrough` buttons on every active raft card and sidepane
Where: `z-nile/go/internal/trackerindex/webviews.go:390-403`, `z-nile/go/internal/trackerindex/itemview.go:351`, `z-nile/app/live.js:2027,2350-2351,2953-2955,3433-3451,3675-3676`
Evidence:
- `encodeUnitsView` (`z-nile/go/internal/trackerindex/webviews.go:390-403`) sets `wu.DecisionsCount` and `wu.DecisionsNone` only inside `if it.Kind == "issue"`; for every `it.Kind == "raft"` (`R0569`, `R0100`, etc.), `/api/units` emits neither `decisions_count` nor `decisions_none`.
- `encodeItemView` (`z-nile/go/internal/trackerindex/itemview.go:351`) sets `wi.Decisions = decisionsOf(it)`, which is `nil` on rafts because member decisions live on `member_items[i].decisions`.
- In `z-nile/app/live.js`, `allTopUnits = allUnits.filter(u => !raftOfMember.has(u.id))` (`live.js:2027`) hides member tickets from the Grand Plan river so only the parent raft renders as a `.gv-node`.
- `nodeMap.set` (`live.js:2350-2351`) sets `decisionsCount: Z(u.decisions_count)` and `decisionsNone: u.decisions_none === true` from the raft unit `u` alone (always `0` / `false` against real `trackerindex`), so `renderNode` (`live.js:2953-2955`) renders no `[data-gp-open-walk]` `Walk` button on any raft card.
- `renderSidepane` `"item"` view (`live.js:3675-3676`) computes `hasWalk` only from `u.decisions_count`/`u.decisions_none` and `full.decisions` — never inspecting `u.members` or `full.member_items` — so opening a raft in the Item Sidepane also renders no `Walkthrough` button.
- `walkthroughQueue(model)` (`live.js:3443-3449`) iterates `model.indexById.values()` directly, pushing hidden member tickets and terminal (`closed`/`retired`/`withdrawn`) tickets while omitting real rafts whose `decisions_count` sits on their members, so `Prev ticket`/`Next ticket` queue controls do not match the raft open in walkthrough mode.
- `TestAC3` (`acceptance/temporal_god_view_test.go:298`) missed this because it hand-fabricated `{ id: "R0100", kind: "raft", ..., decisions_count: 1 }` in `/api/units`, and `TestAC4` never checked `R0100` in `/api/units`.
Critique: Because `./zn ready <id>` wraps every active ticket (including single-ticket rafts like `R0569` for `f0745`) in a raft, every active ticket in production renders as a raft card and loses both its card `Walk` button and its sidepane `Walkthrough` button. A narrow fix that only sums `decisions_count` inside `renderNode` leaves `renderSidepane` `hasWalk` and `walkthroughQueue` broken for rafts.
Consequences: Aggregating raft decision counts on the client from `u.members` (via `indexById`) preserves `/api/units` raft wire keys (keeping `web/units_test.go` and `f0758` AC4 exact-key checks green) and works identically for file-backed `units.json`. For a raft with multiple members: `decisionsCount` is the sum of its members' `decisions_count` values (or `u.decisions_count` when directly set on a unit), and `decisionsNone` is `true` only when the total count is `0` and at least one member has `decisions_none === true`. In `renderSidepane` `"item"` view, `hasWalk` also checks `full && buildWalkthroughSteps(full).state !== "missing"`. In `walkthroughQueue(model)`, skipping `closed`/`retired`/`withdrawn` units and mapping member tickets to their parent raft (`raftOfMember.get(u.id) || u.id`) keeps queue navigation aligned with visible top-level units without duplicating member IDs beside their raft.
Recommendation: Add a pure helper (e.g. `unitDecisionsSummary(u, indexById)`) in `z-nile/app/live.js` and use it in `buildModel` (`nodeMap.set`), `renderSidepane` `"item"` view (`hasWalk`, alongside `full && buildWalkthroughSteps(full).state !== "missing"`), and `walkthroughQueue(model)` (skipping terminal states and mapping raft members to their parent raft via `raftOfMember`). Add a regression test in `z-nile/tests/tooling/app-live.node.js` using a realistic `trackerindex`-shaped raft (`R0100` with no `decisions_count`/`decisions_none` on the raft object, only on member `f0101`) verifying `[data-gp-open-walk="R0100"]` renders on the card, `Walkthrough` renders in `R0100`'s item sidepane, and `walkthroughQueue` contains `R0100` without duplicating `f0101`.
Lesson: zz-arch/a-rule-reads-only-what-something-writes
Erred: zz-execute
Upstream: z-design

### F2 [high] Updating `GV_PLACEMENTS` in `z-nile/app/live.js` turns promoted spec `z-nile/tests/acceptance/c0821/band_order_narrow_test.go` red (unnamed in `Overrides:`)
Where: `z-nile/app/live.js:1691`, `z-nile/tests/acceptance/c0821/band_order_narrow_test.go:153-154,276-284`, `.trackers/z-nile/issues/active/f0745/f0745.md` (`## Regression guard`)
Evidence:
- Running `./zn check c0821` on `92a7f40d30` fails `AC2` (`3/4 criteria passed`):
  `FAIL AC2: grand_plan_test.go AC1 fails closed on ... invalid 5-band R.god.PLACEMENTS`
  `band_order_narrow_test.go:280` calls `t.Fatalf("live.js missing expected GV_PLACEMENTS declaration")`.
- `z-nile/tests/acceptance/c0821/band_order_narrow_test.go:278` asserts `z-nile/app/live.js` literally contains the pre-`f0745` 5-band line `const GV_PLACEMENTS = Object.freeze(["blocked", "blocking", "running", "recent"]);` (and `TestAC1` line 153 silently no-ops its `strings.Replace` on the same literal).
- `z-nile/tests/acceptance/c0821/watch.txt` watches only `z-nile/tests/acceptance/f0755/grand_plan_test.go`, so `z-nile/check.sh --affected` did not select `c0821`, and `f0745.md`'s `Overrides:` line lists only `z-nile/tests/acceptance/f0755/grand_plan_test.go (c0821)`.
Critique: Merging `R0569` as-is leaves promoted acceptance spec `z-nile/tests/acceptance/c0821/band_order_narrow_test.go` red on `main` (violating `zz-review` Code mode item 12). Under `zz-test` and `zz-execute` stop conditions, `f0745` cannot edit a promoted acceptance spec directly; fixing a wrong promoted spec requires a chore.
Consequences: In `c0821/band_order_narrow_test.go`, simply changing the string search in `TestAC2` subtest `"5-band wrong R.god.PLACEMENTS"` is not enough once `live.js` ships 6-band mode: because `f0755/grand_plan_test.go` branches on `Boolean(h.doc.querySelector('[data-gp-section="ready"]'))`, testing the 5-band `R.god.PLACEMENTS` negative case against a 6-band `live.js` must also patch `replaceGrandPlanBlock` to render a 5-band layout (without `data-gp-section="ready"`) so `grand_plan_test.go` takes the `!hasReadyBand` branch, and `TestAC1:153` should match `const GV_PLACEMENTS = Object.freeze([...]);` structurally so both 5-band and 6-band `live.js` work cleanly.
Recommendation: Do not edit `z-nile/tests/acceptance/c0821/band_order_narrow_test.go` inside `f0745`. Escalate (per `zz-execute` stop conditions) to file and land a chore that fixes `z-nile/tests/acceptance/c0821/band_order_narrow_test.go` so its 5-band negative case synthesizes a 5-band Grand Plan block and replaces `GV_PLACEMENTS` structurally (staying green on both 5-band and 6-band `z-nile/app/live.js`), and add `z-nile/tests/acceptance/c0821/band_order_narrow_test.go` to `f0745`'s `Overrides:` / `depends_on` once that chore is filed/landed.
Lesson: z-design/run-the-other-rafts-specs
Erred: zz-execute
Upstream: z-design

### F3 [medium] Outbox, question-open, `q` shortcut, and hash-route navigation leak `walkthrough` / `walkReturn` / `walkStep` state
Where: `z-nile/app/live.js:5251,6253,6320-6328,6551`, `.trackers/z-nile/issues/active/f0745/f0745.md` (`### Edge cases`)
Evidence:
- `f0745.md` (`### Edge cases`) requires: *"f0758 Back-to-tributary and f0745 Back-to-walkthrough state reset cleanly on Close, Escape, and direct river/outbox clicks."*
- Clicking `.gv-outbox-row[data-outbox-id]` (`live.js:6320-6328`) runs only `GV.selectedId = oid; GV.sidepaneOpen = true; paintGod(true);` without resetting `GV.sidepaneView`, `GV.walkReturn`, `GV.walkStep`, `GV.selectedTrib`, `GV.originTrib`, or `GV.originScroll`:
  1. From walkthrough mode on `f0010` at step 2 (`GV.walkStep = 1`), clicking `f0020` in the Outbox keeps `data-sp-view="walkthrough"` and `GV.walkStep = 1` instead of opening `f0020`'s item detail.
  2. From item view with `GV.walkReturn = true` (after clicking `Open full design` on `f0010`), clicking `f0020` in the Outbox leaves `GV.walkReturn = true`, showing a stale `← Back to walkthrough` button on `f0020` that jumps into `f0020`'s walkthrough at `f0010`'s step index.
- The same `GV.walkReturn`/`GV.walkStep` leak occurs on `question-open` (`live.js:6253`), keyboard shortcut `q` (`live.js:6551`), and `applyGodRoute` (`live.js:5251`), all of which reset `sidepaneView`/`selectedTrib`/`originTrib` while omitting `walkReturn` and `walkStep`.
Critique: Duplicating manual `GV.*` field resets across 8 click/route handlers caused 4 of them to miss the new walkthrough state fields, directly violating the documented Outbox edge-case contract.
Consequences: Extracting a single `openItemDetail(id)` helper that resets every transient sidepane mode (`sidepaneView = "item"`, `selectedTrib = ""`, `originTrib = ""`, `originScroll = 0`, `walkReturn = false`, `walkStep = 0`, `selectedId = id`, `sidepaneOpen = true`) prevents future navigation state leaks while keeping `openDetailFromSidebar` (which preserves `originTrib`) and `[data-gp-walk-open]` (which sets `walkReturn = true`) distinct.
Recommendation: Extract `openItemDetail(id)` in `z-nile/app/live.js`, call it from `.gv-outbox-row`, `question-open`, keyboard `q`, `applyGodRoute`, `.gv-node`, `[data-gv-jump]`, and `#/ticket|raft` link handlers, and add a test in `z-nile/tests/tooling/app-live.node.js` that clicks an outbox row from walkthrough mode and from `walkReturn === true` item mode to assert `data-sp-view="item"` and absence of `[data-gp-act="back-to-walkthrough"]`.
Erred: zz-execute
Upstream: none

### F4 [medium] Empty 0-byte `decisions.md` is silently ignored instead of failing closed through `decisions.Parse`
Where: `z-nile/go/internal/trackerindex/index.go:1012-1020`
Evidence:
- `buildIndexedItem` (`index.go:1012`) checks `if dText := files["decisions.md"]; dText != ""` instead of checking map presence `if dText, ok := files["decisions.md"]; ok` (unlike `guesses.md` at line 980, `approval.md` at line 995, `rework.md` at line 999, and `idea-review-001.md` at line 1006).
- When a tracked issue contains an empty 0-byte `decisions.md` file, `files["decisions.md"]` is present with value `""`, so `dText != ""` skips `decisions.Parse("")` (which returns `line 1: missing header "# decisions"`). `item.DecisionsErrs` remains empty and `/api/item/<id>` silently omits `decisions` as if no file existed.
Critique: Violates `zz-arch` Rule 7 ("Guards fail closed") and `f0745` R6 (fail closed on malformed `decisions.md`).
Consequences: Switching to `if dText, ok := files["decisions.md"]; ok` routes empty `decisions.md` files through `decisions.Parse("")`, surfacing the missing-header error in `DecisionsErrs`, `decisions_count`, and `/api/item/<id>` `decisions.errors` while leaving issues without a `decisions.md` file (`ok == false`) unchanged.
Recommendation: Change `z-nile/go/internal/trackerindex/index.go:1012` to `if dText, ok := files["decisions.md"]; ok` and add a 0-byte `decisions.md` fixture case in `z-nile/go/internal/trackerindex/trackerindex_test.go` verifying `len(item.DecisionsErrs) > 0` and non-empty `decisions.errors` in `ItemJSON`.
Erred: zz-execute
Upstream: z-design

### F5 [medium] Bus-claimed active workers (`worker@host`) duplicate in `workedBy`, and `renderSidepane` omits live claims and raft member ownership
Where: `z-nile/go/internal/trackerindex/index.go:809`, `z-nile/app/live.js:1948-1960,2114-2120,3673-3674`
Evidence:
- For a bus-claimed ticket with `ClaimEntry{Worker: "active-worker@mac-a"}`:
  1. `trackerindex` (`index.go:809`, tested at `trackerindex_test.go:437`) emits `worked_by: ["active-worker@mac-a"]` on `/api/units`.
  2. `web.go:327` emits the same `worker: "active-worker@mac-a"` in `/api/state` `claims`.
  3. `live.js:1948-1951` strips `@host` (`shortW = rawW.split("@")[0]`) and writes `"active-worker"` into `workerHandleOf`.
  4. `unitWorkedByOf(u)` (`live.js:2114-2120`) unions `u.worked_by` and `workerHandleOf.get(u.id)`, emitting two chips and two filter options (`"active-worker"` and `"active-worker@mac-a"`) for one active worker.
- In `renderSidepane` `"item"` view (`live.js:3673-3674`), `itemAssignees` and `itemWorkedBy` read only `(full && full.assignees) || (u && u.assignees)` and `(full && full.worked_by) || (u && u.worked_by)`, omitting live `/api/state` `workerHandleOf` claims (so card and sidepane disagree on file-backed `units.json`) and showing `—` on rafts whose assignees and worked-by handles come from `member_items` / `u.members`.
Critique: A single active bus worker splits across two `Worked by` filter chips, and opening a raft or live-claimed ticket in the sidepane disagrees with the chips and filter matches shown on the Grand Plan board.
Consequences: Keeping the full `rawW` in `workerHandleOf` (using `shortW` only for the compact `holderOf` status badge) makes `Set` deduplication match `trackerindex`'s `worked_by` exactly; reading the model's aggregated assignees/worked-by in `renderSidepane` `"item"` view (including `workerHandleOf` and, for rafts, member `assignees`/`worked_by`) keeps card, filter, and sidepane metadata consistent without changing `/api/units` wire shapes.
Recommendation: Store `rawW` (not `shortW`) in `workerHandleOf` (`z-nile/app/live.js:1951,1959`) so active claims deduplicate with `u.worked_by`, aggregate live `workerHandleOf` and raft member `assignees`/`worked_by` in `renderSidepane` `"item"` view (`live.js:3673-3674`), and add a check in `z-nile/tests/tooling/app-live.node.js` asserting that a ticket with `worked_by: ["bot@host"]` and `/api/state` claim `worker: "bot@host"` yields one `worked-by` chip and one filter option.
Erred: zz-execute
Upstream: none

### F6 [low] `.gp-band-ready` and `.gp-band-recent` headers omit the band header styling from `mockup/index.html`
Where: `z-nile/app/index.html:317-321,376-380`, `.trackers/z-nile/issues/active/f0745/mockup/index.html:54-55`
Evidence:
- `mockup/index.html:54-55` styles `.band-ready .band-h` (`border-color:var(--tint-line);background:var(--tint);color:var(--accent)`) and `.band-recent .band-h,.band-done .band-h` (`border-color:var(--ok);background:var(--ok-bg);color:var(--ok)`).
- `z-nile/app/index.html:318-321` only styles `.gp-band-blocked`, `.gp-band-blocking`, `.gp-band-running`, and `.gp-band-done`, leaving `.gp-band-ready .gp-band-h` and `.gp-band-recent .gp-band-h` in neutral `--surface-2`.
Critique: Visual drift against the approved clickable mockup (`zz-review` Code mode 18a).
Consequences: Adding two token-only CSS rules uses existing gold-e tokens (`--tint-line`/`--tint`/`--accent` and `--ok`/`--ok-bg`) with zero literal colors or contrast regressions.
Recommendation: Add `.gp-band-ready .gp-band-h{border-color:var(--tint-line);background:var(--tint);color:var(--accent)}` and `.gp-band-recent .gp-band-h{border-color:var(--ok);background:var(--ok-bg);color:var(--ok)}` in the `f0745` CSS block of `z-nile/app/index.html`.
Erred: none
Upstream: none

## Verification summary
- `z-nile/check.sh --affected`: `GATE PASSED (affected)` (144.4s; `gofmt`, `go vet`, `sigguard`, `go test`, `app page (node)`, `skills`, `hooks`, `doctor --parity`).
- `./zn check f0745`: proof-cache hit (`be1bae246d2b`, 5/5 passed).
- Promoted sibling checks run: `./zn check f0755` (5/5 PASS), `./zn check f0756` (5/5 PASS), `./zn check f0758` (5/5 PASS), `./zn check f0815` (5/5 PASS), `./zn check c0821` (**3/4 FAIL on AC2** — see F2).
- Sequestration: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` shows only `A .trackers/z-nile/issues/active/f0745/acceptance/watch.txt` (written by `./zn finish`); `check.sh` and `acceptance/temporal_god_view_test.go` are unchanged.
- Repository safety, bounded commands, avoid list (`f0437 G40` unclipped design), taste (`taste.md`), and ruling-line checks: clean.
- Mutants: `[gate] mutants = "suspended"` on `origin/main:z-nile/settings.toml`.

Verdict: changes
