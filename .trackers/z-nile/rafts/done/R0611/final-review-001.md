# Review 001: R0611 (final mode)
Inputs: 27828d8cdd58065d0182b17528cea0651eed8a2b (layer commit 0102a4cd45fa68fc6dcaa32528b6eea000a679d8); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0611/{R0611.md,check.sh,trace-001.md}`; `.trackers/z-nile/issues/active/f0853/{f0853.md,check.sh,guesses.md,decisions.md,explainer.html}`; `z-nile/app/live.js`; `z-nile/tests/tooling/app-live.node.js`; `taste.md`; `z-nile/README.md`

### F1 [medium] Expanding `.gv-trail-panel` snaps shut on every 2s trail poll and sidepane repaint
Where: `z-nile/app/live.js:7313-7314`, `z-nile/app/live.js:7330-7334`, `z-nile/app/live.js:7175-7186`
Evidence: `f0853.md:43` (`### Short note` Change) states that wrapping `.gv-trail-panel` in `<details>` keeps raw lines "hidden by default while remaining expandable on demand", and `explainer.html:459` promises "clicking the summary reveals the escaped raw lines." In `z-nile/app/live.js:7313`, `renderSidepaneRunSlot()` unconditionally renders `<details class="gv-trail-panel">` without `open`. When a selected item is running (`TR.resp.running === true`), `refreshTrailFacts()` (`z-nile/app/live.js:7175-7185`) polls `/api/trail/<id>` every 2000 ms and unconditionally calls `paintSidepaneRunSlot()` on every response (including HTTP `304 Not Modified`, where `res` is `null`). `paintSidepaneRunSlot()` (`z-nile/app/live.js:7330-7334`) overwrites `el.innerHTML = renderSidepaneRunSlot()` without preserving the existing `<details class="gv-trail-panel">` element's `open` state (and `paintSidepaneRunSlot()` is also called on live-state/queue refreshes at lines 6280, 6330, 6873, 7138, 7875, and 7919). Clicking `<summary>` to inspect a running item's trail therefore collapses back shut within <= 2 seconds.
Critique: The primary time an owner expands the Trail log on demand is while a run is active; snapping closed every 2 seconds makes on-demand expansion unusable. The author will be tempted either to read `el.querySelector(".gv-trail-panel[open]")` blindly in `paintSidepaneRunSlot()` or to skip `paintSidepaneRunSlot()` on HTTP 304.
Consequences: Blindly reading `.gv-trail-panel[open]` from the previous DOM leaks the expanded state across item switches (opening `f0020`'s trail and then selecting `f0021` would render `f0021`'s trail open instead of collapsed by default). Skipping `paintSidepaneRunSlot()` only on HTTP 304 still collapses the panel whenever new trail lines arrive (HTTP 200) or whenever live-state/queue updates repaint the sidepane.
Recommendation: Preserve the expanded state per item id. Stamp `data-trail-id="<esc(id)>"` on `<details class="gv-trail-panel">` (or track `TR.open` reset to `false` whenever `TR.id !== target` or `stopTrailPoll()` runs). Before replacing `el.innerHTML` in `paintSidepaneRunSlot()`, read whether an existing `.gv-trail-panel` for the same `id` is open (`panel.hasAttribute("open") || Boolean(panel.open)`) and pass that flag to `renderSidepaneRunSlot()` (or emit ` open` only when preserved for the same `id`), so newly selected items always start collapsed while an expanded panel stays open across 2s polls and live repaints. Add test assertions in `z-nile/tests/tooling/app-live.node.js` verifying that (1) after opening `.gv-trail-panel` (`panel.setAttribute("open", "")`) on a running item and triggering a poll/repaint (`hTr.tick(1)` + `await hTr.flush()`), `.gv-trail-panel` remains `open`, and (2) selecting a different item resets `.gv-trail-panel` to collapsed (no `open` attribute).
Erred: zz-execute
Upstream: z-design

## Code & design checks
- **Correctness**: `renderSidepaneRunSlot()` renders `<details class="gv-trail-panel"><summary><strong>Trail log...</strong></summary><pre class="mono gv-trail-pre">...</pre></details>` without `open` by default, preserving HTML escaping and disk `trail.log`. Failing edge case on active 2s polling/repaints recorded in F1. Re-ran `zn check f0853`, `node z-nile/tests/tooling/app-live.node.js z-nile/app`, and `node --test z-nile/tests/acceptance/f0566/godview-run-controls.test.mjs` — all pass.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on `check.sh` and `acceptance/**` returned empty; no sequestered files were touched.
- **Weak tests**: Block 17 in `z-nile/tests/tooling/app-live.node.js` covers running and stopped states, tag/attribute, summary text, and XSS escaping, but lacks the poll/repaint open-state preservation and item-switch reset cases (F1).
- **Design adherence**: Matches `f0853.md` Short note; deviation `G2` (defaulting `dir` in `app-live.node.js` when omitted so sequestered `f0853/check.sh` runs unmodified) is recorded in `guesses.md`, `decisions.md`, and `Verification log`.
- **Architecture rules**: Pure HTML string rendering in `live.js`, no storage/cookies, proper escaping via `esc()`.
- **Performance**: No per-frame allocations, O(n^2) loops, or extra fetches.
- **Repository safety**: Diff touches only `z-nile/app/live.js`, `z-nile/tests/tooling/app-live.node.js`, and `.trackers/z-nile/**`; no writes outside `.cache`, no guard changes, no signal/kill calls.
- **Lessons**: Checked `zn lessons --for R0611 --diff --mode final --when build --full`; no `harvest.md` yet (round 1); no `reworks:` needed.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added.
- **Bounded commands**: All probes in `Verification log` used `zn run --time 60 -- ...`.
- **Regressions & Overrides**: `Overrides: none`. Verified `z-nile/tests/acceptance/f0566/godview-run-controls.test.mjs` passes (1/1).
- **Mutants**: Not required (`risk: easy` short-note path).
- **Comprehension goldfish**: Full captured ask (`zn capture f0853`) and Non-goals (disk `trail.log` intact) preserved.
- **Evidence verification**: Claimed checks in `Verification log` match observed command outputs and `file:line` references; `zn trace R0611 --check` verified.
- **Code simplification**: Minimal diff with no unnecessary indirection or dead code.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no violation.
- **Taste**: Checked `taste.md`; `explainer.html` uses the warm cream/amber/green/teal palette and Geist/Instrument Serif fonts with zero purple, and passes `zn explain f0853`.
- **Unreviewed design (`risk: easy`)**: Short note has all 5 labelled lines (`Problem`, `Change`, `Files`, `Test`, `Risk`) and matches the scope; `risk: easy` is appropriate (no `Level:` raise needed).

## Judged criteria (final mode)
- none (`f0853.md` defines no Judged criteria).

Verdict: changes
