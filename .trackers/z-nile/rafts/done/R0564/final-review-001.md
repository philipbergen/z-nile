# Review 001: R0564 (final mode)
Inputs: commit 15480af6e10994a4e41fdbe0cf6e848b2c1a9609 (`git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0564/{R0564.md,check.sh,handoff.md}`, `.trackers/z-nile/issues/active/f0758/{f0758.md,check.sh,guesses.md,decisions.md,explainer.html,mockup/index.html,acceptance/sidebar_detail_test.go}`, `taste.md`

### F1 [high] `.gp-id-link` uses `--accent-strong` for foreground text, yielding 1.32:1 contrast in light theme
Where: `z-nile/app/index.html:349`
Evidence: `.gp-id-link` sets `background:transparent;color:var(--accent-strong)` inside `.gp-ticket-row` (which sits on `--bg: #f8f7f4` in light mode). In `:root` (`z-nile/app/index.html:17`), `--accent-strong` is `#f4d98e` (pale gold, used elsewhere exclusively as a filled button/tab background paired with `color: var(--on-accent)` at lines 91, 162, 180, 209, 287). `#f4d98e` text on `#f8f7f4` has a WCAG contrast ratio of 1.32:1, violating the 4.5:1 requirement (`z-nile/app/index.html:12-13`, `taste.md` `f0425 colours`) and deviating from `.trackers/z-nile/issues/active/f0758/mockup/index.html:77`, which uses `color: var(--accent)` (`#7a5a18` in light mode, `#f4d98e` in dark mode).
Critique: Every ticket ID link in the tributary drill-down is nearly illegible in the default light theme. `f0630/colours.test.mjs` and `TestAC5` check declared token pairs and token-only usage, not whether a foreground text rule mistakenly selects a background token, so this slipped past automated checks. A tempting quick fix is to hard-code a darker hex color or add a new token, which would break the token-only rule.
Consequences: Switching `.gp-id-link` from `var(--accent-strong)` to `var(--accent)` gives `#7a5a18` on `--bg` (~6.1:1) in light mode and `#f4d98e` on `--bg` (~10.9:1) in dark mode, matching every other link in the page and the approved mockup with zero new tokens or state.
Recommendation: Change `color:var(--accent-strong)` to `color:var(--accent)` in `.gp-id-link` (`z-nile/app/index.html:349`), and add a regression check in `z-nile/tests/tooling/app-live.node.js` asserting that `.gp-id-link` uses `var(--accent)` (not `var(--accent-strong)`).
Erred: zz-execute
Upstream: none

### F2 [medium] `.gv-sp-body` lacks flex column layout and gap, making tributary cards stack flush with 0px spacing and leaving `.gp-rp-back` flex properties inert
Where: `z-nile/app/index.html:301-352`, `z-nile/app/live.js:3018`
Evidence: `z-nile/app/index.html` defines no `.gv-sp-body` rule, so `<div class="gv-sp-body">` defaults to `display: block`. In `trib` view (`z-nile/app/live.js:3012`), `.gp-rp-purpose`, `.gp-rp-xdeps`, and every `.gp-raft-card` are direct children of `.gv-sp-body` with no vertical margins, so they butt directly against each other with 0px spacing. Meanwhile `.gp-rp-back` (`z-nile/app/index.html:337`) sets `align-self: flex-start; flex: none` and `.gp-raft-card` sets `flex: none`, which are inert on a block container. The mockup (`.trackers/z-nile/issues/active/f0758/mockup/index.html:101`) gives `#sp-body` `display:flex;flex-direction:column;gap:9px;min-width:0`.
Critique: Tributary drill-down cards visually run together instead of matching the mockup's separated card stack, and `.gp-rp-back`'s `align-self: flex-start` has no effect. Simply adding `margin-bottom` to `.gp-raft-card` leaves `.gp-rp-purpose`, `.gp-rp-xdeps`, and `.gp-rp-back` inconsistent and keeps the `flex: none` / `align-self` declarations misleading.
Consequences: Adding `.gv-sp-body{display:flex;flex-direction:column;gap:10px;min-width:0}` activates `flex:none` on `.gp-raft-card`, `.gp-rp-purpose`, `.gp-rp-xdeps`, and `.gp-rp-back` in both `trib` and `item` views; check that `.gv-sp-tabs` and `.gv-sp-panel` remain non-shrinking (`flex:none` if needed) inside the scrolling `.gv-sidepane`, and remove the now-redundant `margin-bottom:8px` on `.gp-rp-back` (or keep it tuned to the gap).
Recommendation: Add `.gv-sp-body{display:flex;flex-direction:column;gap:10px;min-width:0}` in `z-nile/app/index.html` (and verify `.gv-sp-tabs`/`.gv-sp-panel` layout in `item` view), and add a CSS rule check in `z-nile/tests/tooling/app-live.node.js` confirming `.gv-sp-body` uses `display:flex` and `flex-direction:column`.
Erred: zz-execute
Upstream: none

### F3 [low] Back button disappears when drilling from a tributary into an unknown/missing item ID
Where: `z-nile/app/live.js:3062-3063`, `z-nile/app/live.js:3344-3347`
Evidence: In `renderSidepane` (`item` view), when `!u && !apEntry && !full` (`z-nile/app/live.js:3062`), `bodyHtml` is set directly to `'<div class="gv-sp-sec"><p><strong>No unit ' + esc(id) + " in the tracker.</strong></p></div>"` and skips the `else` branch where `backBtnHtml` (`data-gp-act="back-to-trib"`) is prepended at line 3344. Clicking a link to a missing or pruned ID while `originTrib` is set drops the Back button so the user cannot return to the tributary list and saved `scrollTop`.
Critique: Navigating to a missing item from a tributary drill-down strands the user without the Back button, even though `GV.originTrib` and `GV.originScroll` are still held in state.
Consequences: Computing `backBtnHtml` before `if (!u && !apEntry && !full)` and prepending it in both branches restores Back navigation on missing IDs while leaving non-drill-down (`originTrib === ""`) output identical.
Recommendation: Move `backBtnHtml` above `if (!u && !apEntry && !full)` in `renderSidepane` (`z-nile/app/live.js:3062`) so it prepends in the missing-unit branch too, and add a test case in `z-nile/tests/tooling/app-live.node.js`.
Erred: zz-execute
Upstream: z-design

## Audit summary
- **Design mode (f0758 had no `design-review-NNN.md`)**: Capture fidelity verified (`./zn capture f0758` matches Problem/Non-goals/Solution verbatim); Producer/Consumer/Lifecycle Matrix, E1–E4 (with stub-fixture check E2), `Overrides: none`, `explainer.html` (`./zn explain f0758` ok), `mockup/index.html`, and R1–R6 behavioural rules are sound. No `Level:` raise needed (`risk: normal` is appropriate).
- **Code mode checks**:
  - **Correctness**: F1 (high), F2 (medium), F3 (low). Direct runs of `TestAC1`–`TestAC5` (5/5 pass, 0.37s), `go test -count=1 ./internal/trackerindex ./internal/modtest` (pass), `app-{surfaces,links,live}.node.js`, `f0482/app-owner-ui.node.js`, `f0580/colours.test.mjs`, `f0630/colours.test.mjs`, `f0703/tributary-tiers.test.mjs`, `f0712/godview-elk.test.mjs`, and 10/10 JS tests in `f0630/godview.test.mjs` passed; `./zn check f0758` hit `proof-cache: hit item-check f0758 (b2407285d6c9)`; `./zn promote-check R0564` passed. (`z-nile/check.sh --affected` passed static/app/gofmt/govet/gobuild and failed only on `pickman_signal_jail` due to this outer sandbox disallowing nested `sandbox-exec`, same for `f0630/godview.test.mjs` AC3.)
  - **Sequestration**: Pass (`git diff --find-renames=100% --name-status origin/main...HEAD` shows only `A .trackers/z-nile/issues/active/f0758/acceptance/watch.txt` written by `./zn finish`; neither `check.sh` nor `sidebar_detail_test.go` was modified).
  - **Weak tests**: Good coverage in `sidebar_detail_test.go`, `parity_test.go`, and `app-live.node.js`; F1/F2/F3 recommend small targeted additions in `app-live.node.js`.
  - **Design adherence**: Matches Design; local deviation `D4` (`opt.selfId` in `mdMake` with `sig` cache key) is recorded in `decisions.md` and `Verification log`.
  - **Architecture rules (`zz-arch`)**: Pass (stdlib-only Go, `gofmt`/`go vet`/`modtest` clean, pure `extractSection` and pure `buildTribDetail`/`reverseUnblocks`).
  - **Performance**: Pass (`O(V+E)` lazy on click, zero initial-load requests, zero DOM measurement).
  - **Repository safety & Bounded commands**: Pass (no real-repo writes, no guard weakening, no signal/kill calls, bounded timeouts on all subprocesses).
  - **Lessons, Mutants, Overrides, Ruling lines, Avoid list**: Pass (`lessons_harvest` and `mutants` suspended in `origin/main:z-nile/settings.toml`; `Overrides: none`; no ruling lines added; no avoid-list conflict).
  - **Taste & Mockup**: F1 (light-mode contrast on `.gp-id-link` vs `f0425` and `mockup/index.html:77`) and F2 (`.gv-sp-body` flex/gap vs `mockup/index.html:101`).

## Judged criteria (final mode)
- none (`f0758` has Checked criteria AC1–AC5 only).

Verdict: changes
