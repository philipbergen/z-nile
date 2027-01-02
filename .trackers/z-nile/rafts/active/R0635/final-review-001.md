# Review 001: R0635 (final mode)
Inputs: HEAD 65168c14524bbe7b180a85d2991638377dd90f5c (layer f0872 finished at 0bf74c7e49bcd72d0e967107d224b4bf5bb1d3e3), origin/main 6c9e9de4fdb1b1b76543c0c1bbf84df945be74eb; `git diff origin/main...HEAD` (z-nile/app/index.html, z-nile/app/live.js, z-nile/tests/tooling/app-surfaces.node.js, tracker files); f0872.md, check.sh, acceptance/five_view_shell_test.go, mockup/index.html, decisions.md, guesses.md, idea-review-001.md; `zn capture f0872` and capture commit 94120ee805; taste.md; `zn lessons --for R0635 --diff --mode final --when build --full`.

Reviewer model: claude-opus-5-5 (the builder's model is not recorded, so same-model is unknown).

Commands run:
- `zn check f0872`: proof-cache hit item-check f0872 (e024d0d617ae), passed.
- `z-nile/check.sh --affected`: GATE PASSED (affected), proof-cache hit gate-affected (e7a3d4f3d738).
- `ZN_APP_DIR=… node --test tests/acceptance/f0578/surfaces.test.mjs tests/acceptance/f0580/views.test.mjs tests/acceptance/f0630/godview.test.mjs` (through `zn run --time 300`): 18 pass, 0 fail.
- Live harness probe (`zn run --time 60 -- node .cache/.tmp/f0872-review.*/probe.js`, built on `app-page-harness.js` and the acceptance facts): the output is quoted in F2.
- `zn run --time 60 -- node z-nile/tests/tooling/app-visual.node.js z-nile/app --hash "#/plan" --screenshot …/plan.png`: `ok`. I looked at the screenshot. With `--hash "#/inbox"` the tool prints `FAIL river-height: .gv-river height 0px < 240px` (see F6).
- `zn trace R0635 --check --file …/trace.md`: `ok: R0635`.

Sequestration: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0872/acceptance/watch.txt`. That file is the watch map `zn finish` generates (it names three source paths). No spec or `check.sh` changed (lesson zz-review/finish-watch-is-generated).
Acceptance audit: pass — acceptance/watch.txt is zn finish's generated watch map naming z-nile/app/index.html, z-nile/app/live.js and z-nile/tests/tooling/app-surfaces.node.js; five_view_shell_test.go and check.sh are unchanged from origin/main.

### F1 [high] The captured outcome "SWR boot cache" was dropped into Non-goals with no owner ruling, and no ticket owns it
Where: .trackers/z-nile/issues/active/f0872/f0872.md:31 (Non-goals), :22 (Problem)
Evidence: `zn capture f0872` gives the captured Problem as "Instant (<0.1s) 5-view SPA shell (Grand Plan, Inbox, Outbox, Stats, Progress Report), SWR boot cache, and zero-refetch switching". The capture commit 94120ee805 rewrote the Problem to leave that phrase out. It also added the Non-goal "Do not implement IndexedDB/localStorage SWR boot caching … those belong in a separate performance/sync ticket". There is no `Scope decision (user, …)` or `Decided with the user (…)` line. No such ticket exists: I grepped every unfinished issue for "boot cache", "IndexedDB", "SWR boot", "prefetch" and "optimistic mutation". f0871's SWR work is server-side (`trackerindex`), and its own Scope decision hands warm disk snapshots to f0884 and gzip to f0885, not a client boot cache. f0878 is auto-pull. So an outcome from the plan the owner approved ("Approve the plan, carry on") now has no owner. The cut seems to come from idea-review-001 F2 ("bundles four separate concerns"), which was answered `revised`. This ticket had no design review (normal risk, review optional), so nothing caught it before the build.
Critique: Design mode's Scope fidelity check makes "an outcome dropped, deferred, moved into Non-goals … or a Problem rewritten to match a smaller design" high. The tempting fix is to file a backlog ticket for the boot cache and move on. That is still a scope decision the owner has not made, and findings do not become tickets by themselves.
Consequences: Keeping the boot cache in f0872 makes this raft bigger. It needs a new Design section (which cache, its invalidation against the f0871 ETags, first paint from cache before `/api/*` answers) and a new Checked criterion, so a new sequestered spec and `check.sh` line. That means going back to design, not a build fix. Moving it to a new ticket needs the owner's Scope decision line quoted in f0872 and the new ticket named in the Non-goal.
Recommendation: escalate to the user: (a) keep the SWR boot cache in f0872: back to design, add its Design section and a Checked criterion (for example, a reload with a primed cache paints Grand Plan and the Inbox badge from cache before any `/api/*` response, then revalidates); costs a redesign round and a larger raft. (b) Move it to a new named ticket: the owner records `Scope decision (user, YYYY-MM-DD): "…"` in f0872's Problem, the ticket is captured now, and the Non-goal names it; costs one capture and nothing here. (c) Drop it: the owner records the ruling in f0872; costs the outcome. I recommend (b): the shell as built already meets "zero-refetch switching", and a boot cache is a separable client-cache design that depends on f0871's ETags.
Lesson: z-idea/split-designs-name-each-owner
Erred: z-idea
Upstream: zz-review

### F2 [high] On Inbox/Outbox/Stats/Reports, the Setup, Coverage and Stats-pane buttons set the URL to `#/plan` while the other view stays on screen, and the Grand Plan tab then stops working
Where: z-nile/app/live.js:5712-5722 (`clearDrawerRoute`, not changed by the diff), reached from z-nile/app/live.js:7958-7980 (`toggle-stats`, `open-setup`, `open-coverage`) and the Escape handler at :8801-8803
Evidence: `clearDrawerRoute()` treats any `st.view !== "plan"` as a drawer route. It calls `history.replaceState(null, "", "#/plan")` and sets `st.route`/`st.view` to plan, but it never calls `switchShellView`. The diff makes `st.view` equal to `"inbox"`, `"outbox"`, `"stats"` or `"reports"` for the new views, so this predicate now fires on them. Live harness probe output:
```
after go inbox             | hash= #/inbox | activeView= inbox | tab= inbox | planHidden= true
after click Setup on inbox | hash= #/plan  | activeView= inbox | tab= inbox | planHidden= true
after toggle-stats again   | hash= #/plan  | activeView= inbox | tab= inbox | planHidden= true
```
Now the URL says Grand Plan, the Inbox panel is still showing, the Inbox tab still has `aria-current="page"`, and the Setup drawer opened inside the hidden `.gv-shell`, so nothing visible happened. Then clicking the "Grand Plan" tab (`<a href="#/plan">`) fires no `hashchange`, because the hash is already `#/plan`. A mouse user cannot get back to Grand Plan from the tab bar; only a key (`1` or `g p`) or another tab gets them out. A reload lands on Grand Plan, not the view they were on.
Critique: This is a wrong result on the ticket's main path: switching views from the persistent bar. None of the sequestered ACs clicks a plan-scoped top-bar button from a non-plan view, so the stack is green. The tempting fix is to add `switchShellView("plan")` inside `clearDrawerRoute`. That would make Escape on Inbox (with a drawer left open from Grand Plan) jump the person to Grand Plan when they did not ask for it.
Consequences: The predicate has to tell a drawer route (`st.view === "setup" | "coverage"`, or `st.route.kind` set) apart from a top-level shell view. A top-level view must never be rewritten. The open-drawer buttons then need a defined behaviour from a non-plan view (F3).
Recommendation: Change `clearDrawerRoute` to rewrite the hash only when `st.view` is `setup` or `coverage`, or `st.route.kind` is set. Leave the five shell views alone. Add an editable spec next to the existing app tooling tests (for example a case in `z-nile/tests/tooling/app-live.node.js`, or a new `*.node.js` with its watch file) that, on `#/inbox`: clicks `#top [data-gv-act="open-setup"]` and asserts hash, `.shell-views[data-active-view]` and the `aria-current` tab all agree; clicks `toggle-stats` twice and asserts the same; presses Escape with `GV.statsOpen` and asserts the hash stays `#/inbox`. Rerun `zn check f0872` after the fix (lesson zz-execute/fix-rounds-rerun-every-member-check).
Erred: zz-execute
Upstream: z-design

### F3 [medium] Plan-only buttons in the persistent top bar do nothing visible from the four other views
Where: z-nile/app/index.html:801-808 (`renderTop`), z-nile/app/live.js:7958-8012 (`toggle-stats`, `open-setup`, `open-coverage`, `focus-running`); design f0872.md:67
Evidence: The Design keeps `+ Idea`, `Stats` (pane toggle), `Setup`, `Coverage` and the live pill (`focus-running`) in the bar on every view, but never says what they do when Grand Plan is hidden. In the build, on `#/inbox` the Stats pane, Setup and Coverage drawers open inside the hidden `[data-shell-panel="plan"]`. `focus-running` changes Grand Plan's state filters (`GV.states`) and repaints a hidden panel. The probe shows `planHidden= true` after each click. The click has an effect, but the person never sees it. The mockup (mockup/index.html:70-82), which is the owner-approved look (`taste.md`: "Show a change to what a person sees as a clickable HTML mockup before it is built"), shows only the five tabs, Refresh and the live pill. These buttons were never in the mockup.
Critique: This is a design hole. It breaks principle (b), the simplest and most reliable user experience, and it is what let F2 through. The tempting fix is to hide the plan-only buttons on non-plan views. That changes the bar's contents per view, which AC1's "persistent" bar and `app-surfaces.node.js`'s `TOP` allowlist then need to account for.
Consequences: Choosing "the button switches to Grand Plan and then acts" needs a hash write (`#/setup`, `#/coverage` or `#/plan`) so the URL, the tab and the panel agree. The live pill should do the same. `+ Idea` opens the global modal and needs nothing.
Recommendation: Record a guess (`zn guess f0872 --step build`) choosing "a plan-scoped top-bar action first switches to Grand Plan (`switchShellView("plan")` plus the matching hash), then acts". Implement it for `toggle-stats`, `open-setup`, `open-coverage` and `focus-running`, and add the spec cases from F2 that assert the plan panel is visible afterwards. If the guess instead hides those buttons off Grand Plan, say so in the guess and check that AC1's persistent-bar test still holds.
Erred: z-design
Upstream: none

### F4 [medium] `#/stats` silently stops opening the stats pane (f0630 R20); a dead branch is left behind, and the bar now has two "Stats" and two "Refresh" controls
Where: z-nile/app/index.html:755 and z-nile/app/live.js:7761 (`#/stats` is now the Stats view); z-nile/app/live.js:6669 (`else if (r.kind === "stats") GV.statsOpen = true;`, now unreachable); index.html:803 and :807; live.js:3509
Evidence: On origin/main, `#/stats` parsed to `{ view: "plan", kind: "stats" }`, and `applyPlanRoute` opened the on-screen stats pane. f0630's done design (f0630.md:102, R20) names `#/stats` as a direct drawer route that opens the pane with `data-open="true"`. After this diff, `#/stats` shows the empty Stats placeholder and nothing can set `kind: "stats"`. No promoted spec pins the old behaviour, so the gate stays green, and f0872's Design, Regression guard and decisions.md never mention it. The plan screenshot shows a "Stats" tab and a separate "Stats" button in the same bar, which do different things. It also shows a top-bar "Refresh" plus the existing river-control "Refresh" (`data-k="gv-refresh"`, live.js:3509).
Critique: Handing `#/stats` to the Stats view is what the Solution asks for, so the route change itself is in scope. What is missing is the record: the supersession of f0630 R20, the dead code, and two same-named controls side by side, which the mockup never showed the owner.
Consequences: Deleting the dead branch is safe: nothing produces `kind: "stats"` any more. Renaming the pane button (for example "Stats pane") changes text that `f0578` KEEPS facts might pin, so run f0578/f0580 after any rename.
Recommendation: Delete the `kind === "stats"` branch in `applyPlanRoute`. Record a build guess saying the Stats view now owns `#/stats` and the on-screen pane stays reachable only through its button. In that guess, either keep both Refresh buttons with a reason or drop the river-control one, and give the pane button a label that cannot be confused with the Stats tab. Run `node --test` on f0578/surfaces, f0580/views and f0630/godview afterwards.
Erred: z-design
Upstream: none

### F5 [medium] No test covers the `g`-chord expiry or cancellation that the Design lists as edge cases
Where: z-nile/app/live.js:4850-4871 (`shellHandleKey`); f0872.md Edge Cases ("`g` chord expiry & cancellation"); acceptance TestAC2 (five_view_shell_test.go:181-245)
Evidence: TestAC2 presses `g` and then the second key straight away. Nothing presses `g`, waits more than 1000 ms and then presses `i`, and nothing presses `g`, then an unrelated key, then `i`. Mutating `now - prev <= 1000` to `true`, or dropping the `prev > 0` guard, survives every spec in the stack. The builder added no editable test at all: the only test change is the `TOP` allowlist. `R.shell` is pure and takes `nowMs`, so this is a few lines of plain Node. Mutants are suspended on origin/main (`z-nile/settings.toml` has `mutants = "suspended"`), so no `mutants.md` was needed, and that suspension is why nobody noticed the rule had no killing test.
Critique: A stale `g` would silently hijack a later `i`/`o`/`s`/`r`/`p` keystroke. In owner mode that also swallows the owner's `i` (idea) and `r` (rework) shortcuts.
Consequences: None beyond the spec file and its watch entry.
Recommendation: Add editable cases calling `LiveApp.make(env).shell.handleKey` directly: `g` at t=0 then `i` at t=1001 gives `navigateTo: null` with `consumed: false` (and the owner `i` path still fires); `g` at t=0 then `i` at t=1000 gives `"inbox"`; `g`, then `x`, then `i` gives `null`; `isEditableTarget` with a `[contenteditable="false"]` host gives false; `inboxBadgeCount` with whitespace-only ids gives 0.
Erred: zz-execute
Upstream: none

### F6 [low] Duplicate and dead shell code: five copies of the view list, and `R.shell.renderNavHtml` is never called
Where: z-nile/app/index.html:714-746 (`SHELL_VIEWS`, `shellViewOf`, `renderShellNavHtml`, `syncShellView`), :755; z-nile/app/live.js:4798-4900 (`SHELL_VIEWS`, `shellRenderNavHtml`), :6279 (`switchShellView`), :6642 (`["inbox","outbox","stats","reports"]`), :7761, :8896 (`isTopShellView`)
Evidence: `grep renderNavHtml` finds only its definition and export: the nav is rendered by index.html's `renderShellNavHtml`, which writes a hidden, empty badge that `updateShellBadges` then fills. `syncShellView` (index.html) and `switchShellView` (live.js) are the same function twice. The list of five view ids is spelled out again in each parse function, in `isTopShellView` and in the `paintPlan` mount. f0873-f0876 will mount into these slots, and a sixth view or a renamed id has to be changed in every copy.
Critique: This is code-simplify. The dead `renderNavHtml` (with its inbox count) looks like the nav renderer but is not, so the next ticket may change the wrong one.
Consequences: index.html must still work without live.js (`file://` mock mode), so the index.html copy has to stay. live.js can reuse it.
Recommendation: In live.js, derive `isTopShellView`, the `paintPlan` slot list and the `parseRoute` override from `R.shell.VIEWS`/`viewForRoute`. Either delete `shellRenderNavHtml` or have `renderTop`'s live wrapper use it. Have `switchShellView` call the global `syncShellView` when it exists.
Erred: zz-execute
Upstream: none

### F7 [low] The f0864 visual tool fails on any non-plan view because it always measures `.gv-river`
Where: z-nile/tests/tooling/app-visual.node.js (river-height check); z-nile/app/live.js:6639-6645 (non-plan views hide `[data-shell-panel="plan"]`)
Evidence: `app-visual.node.js z-nile/app --hash "#/inbox"` prints `FAIL river-height: .gv-river height 0px < 240px`. The river is hidden on purpose there. `#/plan` passes. f0873-f0876 will want a visual check of their own views (zz-review 18b), and they will hit this.
Critique: The page is right here; the check assumes a single view. Leaving it means each of the next four tickets either works around the check or gets a false high.
Consequences: The check has to skip Grand Plan-only geometry (river height, sidepane overlap, overlay endpoints) when `[data-shell-panel="plan"]` is hidden.
Recommendation: Gate app-visual's plan-only checks on the plan panel being visible, and add a case that `--hash "#/inbox"` exits `ok`. This is a small fix in this raft; it does not belong in a separate ticket.
Erred: zz-execute
Upstream: none

## Code checks
- Correctness: F2 (view/URL desync) and F3. Everything else holds. Routing for `#/god`, deep links and `#/setup`/`#/coverage` returns to plan through `paintPlan(true)` → `switchShellView(viewForRoute)`. The keydown handler runs after the modal guard and before the owner shortcuts. The badge dedupes. The gate and `zn check f0872` pass.
- Sequestration: clean, with only the generated `acceptance/watch.txt` (Acceptance audit line above).
- Weak tests: F5. The sequestered tests are black-box and include negative cases (modifiers, editable targets, zero/absent approvals). AC4 measures real Chromium timing and the fetch count.
- Design adherence: the build matches the Design's modules, names and data flow. Deviations not recorded: `#/stats` superseding f0630 R20 (F4), and top-bar buttons acting on a hidden panel (F3). Scope drop in F1.
- Architecture rules: the pure `R.shell` sits in `LiveApp.make`; the adapters are thin; there is no server code, no new fetch, and no storage/cookie access.
- Performance: a view switch is O(5) attribute writes plus three `querySelectorAll` calls. `inboxBadgeCount` is O(approvals) and runs only on approvals change or top repaint. Nothing extra happens per frame or per tick.
- Judged criteria: none to rule on (see below).
- Repository safety: nothing in the diff writes outside `.cache`. The check.sh Go run works in `$PWD/.cache/f0872-go-$$` under `fence.sh` and `pickman_signal_jail`. The test's Chrome profile is under `t.TempDir()`. Its only kill is `cmd.Process.Kill()` on the Chrome process it started (pid > 1), the same pattern promoted d0538/f0619/c0243 tests use. No guard file is touched.
- Everything in the first round: the whole diff has been judged; F1-F7 are everything I found.
- Lessons: F1 repeats z-idea/split-designs-name-each-owner. finish-watch-is-generated is applied above. The raft has no `harvest.md` to judge.
- Ruling line: the diff adds no `shipped:` or `Ruled (user, …)` line.
- Bounded commands: check.sh bounds `go test -timeout 120s`, the Go test bounds Node at 60 s and Chrome through its context, and nothing uses `nohup`/`setsid`. The author's probes (E1, E2, visual) ran through `zn run` as recorded.
- Overrides: `Overrides: none` holds. No promoted acceptance spec changed; `app-surfaces.node.js` is an editable tooling check. The f0578, f0580 and f0630 suites pass (18/18).
- Mutants: `[gate] mutants = "suspended"` on origin/main, so no `mutants.md` audit. The unkilled rule is raised in F5.
- Avoid list: f0872 has no `## Avoid / Tried & rejected` section, and the z-nile design doc lists nothing this diff rebuilds.
- Taste: "Never split one picture into separate views: one god view" and "Hated: Eight separate views" are overridden by the owner's quoted 2026-12-31 ask in the Problem ("overriding `taste.md` (`f0630`, 2026-12-31)"), so no finding. Gold-e tokens, zero purple: held (the AC5 regex and the screenshot agree). Mockup: F3/F4.
- Mockup / visual: the `#/plan` screenshot shows a single-row nav with Grand Plan active in accent-strong, no clipping, the filters row beneath, the river at full height, and no overlay problems. It differs from the mockup as described in F3/F4 (extra buttons, duplicate labels, no `kbd` digit hints on the tabs).
- Evidence verification: every Verification log claim I re-ran matches (check, gate, sequestration, visual on `#/plan`).
- Design of an unreviewed ticket: f0872 is `risk: normal` with no design review. Judged by design mode, it has F1 (scope fidelity) and F3 (incomplete Usability/Regression guard for plan-scoped actions and `#/stats`). Its Producer/Consumer matrix missed the readers of `st.view` (`clearDrawerRoute`), which is where F2 came from. None of this needs a risky-level design review, so no Level line.

## Judged criteria (final mode)
- None: f0872 has no Judged criterion (f0872.md:168-169). OC1 (Observed) is for the owner: it is judged by eye against the mockup. The measurable proxy (gold-e tokens, zero purple) passes in AC5.

Verdict: changes
