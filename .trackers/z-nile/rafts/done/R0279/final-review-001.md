# Review 001: R0279 (final mode)
Inputs: HEAD 05b3920ca (top layer finish 283644b16, build 5e448b1fb) against origin/main 981470055, merge base c2286ef2f (`git diff origin/main...HEAD`: `z-nile/app/index.html`, `z-nile/app/live.js`, `z-nile/check.sh`, `z-nile/tests/tooling/app-surfaces.node.js`, `app-page-harness.js`, `app-live.node.js`, `app-copy.spec.luau`, `z-nile/skills/zz-arch/SKILL.md`, `z-nile/skills/zz-test/SKILL.md`, `z-nile/README.md`, `SETUP.md`, f0578 bookkeeping); f0578.md in full, its `check.sh`, `acceptance/` and `mutants.md`; `trace.md` (filled, `./zn trace R0279 --check`: ok).

Checks run (round 1, the whole diff):
- `./zn sync --fetch`, then `./zn check f0578`: 13/13 criteria passed.
- The five node files of the new gate stage, as `z-nile/check.sh` runs them: all exit 0. `stylua --check` and `selene` on the one changed Luau file: clean. The 13 spec files of other tickets that read the page (f0480, f0481, f0483, app-cli, app-links, app-md, app-copy, theme-write, work-ui-flags, setup-custom-models): 39 passed, 0 failed.
- Gate plans: `app page (node)` is in `--affected`, `--static`, `--slow`, `--full`, `--project pickman --full` and `--project z-nile --static`; a failing stage fails the gate (`z-nile/check.sh:374`).
- Not run: `z-nile/check.sh --affected` (two other sessions' gates held the machine's queue for the whole review; the builder's log reports 1703 passed, 0 failed at finish, which I did not reproduce).
- Mutants: 7 of the 22 rows of `mutants.md` reproduced as killed (R2, R6, R7, R9, R10, R12, R14), then about 40 of my own on scratch copies of the app (the gate tool and the acceptance tests both take the app folder as an argument, so the worktree was never edited). The survivors are F8, F9 and F10.
- A real browser (Brave headless over the DevTools protocol), the branch beside origin/main, from `file://` and over http against a stub daemon in the scratch folder, light and dark, 1400 px and 800 px. It found F1 to F5.
- Injection: hostile route ids on 13 routes from `file://` and http, typed input in the Tickets search, the chat, the send-back box, the copy toast, and Coverage with hostile unit states: everything escaped, no injected element, no console error. Junk `/api/units` answers give the three plain lines the Design names.
- Sequestration: the diff of sequestered files lists one line, `A .trackers/z-nile/issues/active/f0578/acceptance/watch.txt`, which `./zn finish` writes (zz-test skill): not a hand edit. `Overrides: none` holds: no promoted acceptance spec is changed.
- Repository safety and bounded commands: the gate tool, the harness and the node tests only read the app and write under `.cache/`; nothing in the diff starts an unbounded process. `git status` after `./zn check`: clean.
- Colours: the mark's label is `rgb(15,95,122)` on `rgb(225,243,248)` in light and `rgb(127,212,236)` on `rgb(18,58,69)` in dark, both above 4.5:1, no purple; Coverage's links use the page's link tokens, not the browser defaults.

### F1 [high] Typing in the live Approvals view loses focus and keystrokes on every repaint
Where: z-nile/app/live.js:1444-1448 (`withParts`), z-nile/app/live.js:1567 (`repaint`), z-nile/app/live.js:1481 (`paintApprovals`)
Evidence: Over http, open `#/approvals`, click the message box `#ap-msg`, type "hello", let the daemon send one event that changes the facts, type " world". On origin/main the focus stays on `ap-msg` and the text grows. On the branch `document.activeElement` is `BODY` after the event and " world" is lost. Reproduced in Brave against the stub daemon and in the harness. Cause: `repaint()` calls `s.paint()` (inside `withFocus`) and then `withParts()`, which does `b.innerHTML = b.innerHTML + fill(...)` outside `withFocus`, so every element of `#pg-body` is rebuilt, the focused field included.
Critique: The owner approves in this view while workers send events all the time, so the box he is typing in drops his words whenever a fact changes. The Design (f0578.md:146) says the live painter ends with its part slots; the build appends them after the paint instead. The tempting fix is to wrap `withParts` in `withFocus`: that puts the focus back but still rebuilds the field (value typed since the last render, the caret, an input-method composition and the undo history go), and leaves F2 open.
Consequences: Once the painter writes its own slots, `withParts` has nothing to append on Approvals and is needed only for a painter that forgets its slots; if it stays, it must never rewrite the painter's markup (append a node, never `innerHTML +=`). The mock parts in the slots are then redrawn by each live paint, so the mock chat's own typed text must survive a live repaint too.
Recommendation: Make `paintApprovals` end with the slots of the body parts of the surface on screen, filled through `fill`, inside its one `withFocus` write, and make `withParts` append element nodes only. Add to `app-live.node.js` (a gate file, so it holds after landing): a case that types in `#ap-msg`, delivers a changed-facts event and asserts the same element is still focused with its value; and one that types in the mock chat's field inside `approvals.chat` across the same event.
Erred: zz-execute
Upstream: none

### F2 [high] The marked mock parts vanish from live Approvals after Next, Previous, an outline link or a theme's Go
Where: z-nile/app/live.js:1716 (`move`), z-nile/app/live.js:1747 (the theme-go handler), z-nile/app/live.js:1481
Evidence: Over http on `#/approvals` the slots are `approvals.actions` and `approvals.chat`, both marked. Click the live view's Next: `#pg-body` holds no `data-slot` and no `[data-mock-of]` (0 marks) until the next daemon event or route change. Reproduced in Brave (screenshot of the page after Next shows no actions bar and no conversation) and in the harness. `move()` and the theme-go handler call `paintApprovals()` directly, which rewrites `#pg-body` without the slots, and nothing calls `withParts` after them.
Critique: The owner's rule is that every surface is live or a marked mock; here two surfaces of the registry are neither, they are gone, after the most common action in the view. AC4 looks at the view only as it loads, so a wrong build passes it.
Consequences: The same fix as F1 (the painter ends with its slots) closes this; any other direct caller of a painter then needs nothing. With it, the rule "every part of the surface on screen has a slot after any paint" can be asserted in one place.
Recommendation: As F1. Add to `app-live.node.js` a case that clicks the live Next and a theme's Go and asserts both part slots are still there and marked, and to the gate tool's http loop a re-check of the slots after one click on each live control of the view (see F8).
Erred: zz-execute
Upstream: none

### F3 [high] The Talk popover is drawn outside the window in a browser, so Talk shows nothing and the terminal mock cannot be reached
Where: z-nile/app/index.html:852 (`placePop: $w => (() => {})`), z-nile/app/index.html:2121 (its one call), z-nile/app/index.html:2865-2870 (`openOverlay` places nothing), z-nile/app/index.html:576 (`.pop{position:fixed}` with no offsets)
Evidence: From `file://` at 1400 by 900, click a Talk button on `#/tickets`. origin/main: `#pop` at 928,390, 460 by 254, beside the button. Branch: `#pop` is not hidden, has no `style`, and its box is at 0,900: below the bottom edge of the window, and it is `position:fixed`, so no scroll reaches it. The screenshot shows the Tickets view unchanged. Focus moves into the invisible popover (`pop-x`). "Open in terminal" lives only in that popover, so a mouse user never reaches the terminal mock either. Reproduced in Brave; origin/main run beside it.
Critique: Talk is on every ticket, raft and worker row; clicking it now does nothing a person can see while the keyboard focus disappears into an off-screen box. The kit's `placePop` was emptied because a block may not measure the page (Guess G26 gives measuring to the shell), but the shell was never given the placement: the Design's `openOverlay` (f0578.md:109) does not mention it. The tests run in a mini DOM with no layout, so none can see it, and the builder's browser run (E16) did not open Talk.
Consequences: Placement needs the opener's box, so `openOverlay` must receive the opener (the click handler has it) and place `#pop` as today's `placePop` did (beside the opener, kept inside the window), again on `resize`, and at a default place when there is no opener (opened from the send-back dialog's "Talk it through first"). Closing must give focus back to the opener, as today.
Recommendation: Have the shell place `#pop` in `openOverlay` from the opener's rectangle with today's `placePop` arithmetic, replace on `resize`, and return focus to the opener in `closeOverlay`. Since layout cannot be tested in the mini DOM, assert the mechanism in `app-surfaces.node.js` (after a Talk click `#pop` carries a `left` and `top` style) and add the Talk click to the Observed step's list for the person (OC1) in the answer, with a browser run of it in the Verification log.
Erred: z-design
Upstream: zz-review

### F4 [high] Keyboard behaviour of today's mock is lost: focus leaves the dialog and the popover, the menu drops focus, Escape no longer closes the worker panel
Where: z-nile/app/index.html:2941-2947 (the keydown listener), z-nile/app/index.html:2910 (`menu`), z-nile/app/index.html:2873-2878 (`showModal`)
Evidence: All four reproduced in Brave, origin/main beside the branch, from `file://`:
- Send-back dialog open, press Tab from its last button: main wraps to the dialog's first control; the branch goes to `BODY`, then to the rail buttons behind the scrim (`nav-themes`, `nav-approvals`).
- Talk popover open: main cycles `pop-term`, `pop-cli`, `pop-x`, `pop-copy`; the branch leaves it after `pop-cli` for the rail.
- Focus on "Mockup controls", press Enter: main moves focus to the menu's first button and Escape returns it to the menu button; on the branch focus is `BODY` after opening (the button is rebuilt by `renderTop()` outside `withFocus`) and `BODY` after Escape.
- `#/worker/<id>`, press Escape: main closes the panel (`#/workers`); the branch does nothing.
Critique: These are regressions for a keyboard user of a page the owner uses daily, and AC11's promise is that each block does what today's mock does. The Design's input rules (f0578.md:106) name only "Escape closes the dialog, else the overlay, else the menu", so the traps, the menu's focus and the panel's Escape were dropped at design time; `facts.mjs` records acts and fields, not keys.
Consequences: A trap in the shell must find the focusable controls of `#modal` and `#pop` after every redraw of their mark (the dialog is redrawn whole on a choice). The worker panel's Escape is a block act (`wclose`), so the shell needs a rule for it that is not a per-block special case, for example a `data-escape="<act>"` on the mark that the keydown listener calls when no dialog, overlay or menu is open.
Recommendation: In the shell: wrap Tab inside `#modal` and `#pop`; draw the menu inside `withFocus` and focus its first button on open, the menu button on Escape; give a mark a declared Escape act and call it last in the Escape order. Add one case each to `app-surfaces.node.js` or `app-live.node.js` through the harness's `press` (Tab at the last control of the dialog, Enter and Escape on the menu, Escape on `#/worker/<id>`).
Erred: z-design
Upstream: zz-review

### F5 [medium] Layout regressions in a browser: the top bar's controls sit left on every view but Approvals, and the send-back dialog is no longer centred
Where: z-nile/app/index.html:2808-2817 (`renderTop`), z-nile/app/index.html:2873-2876 (`showModal` wraps the dialog in the mark)
Evidence: At 1400 px over http, origin/main puts the worker pill at x 1023 to 1171 and the menu at 1235 to 1382 on `#/stats`, `#/workers` and `#/approvals`. The branch puts them at 225 to 373 and 437 to 584 on `#/stats`, 246 to 394 and 458 to 605 on `#/workers`, and right only on `#/approvals`. main always emitted `<div class="tribs"></div>` (the `flex:1` spacer); the branch emits the top part's slot only when the surface has a top part. The send-back dialog: main at 250,55 (centred); branch at 16,67, because `#modal`'s grid now centres the full-width mark section and the 900 px dialog sits at its left edge. Both measured in Brave and visible in the screenshots.
Critique: Visual only, but on nearly every view, and the builder's own log (deviation 1) shows the top bar was looked at only on Approvals. No test can see layout.
Consequences: A spacer that is always there must not be a second element beside the top part's slot on Approvals (two `flex:1` boxes would halve the filter's room). A dialog's mark must outline the dialog, not the window.
Recommendation: Emit the spacer when the surface has no top part (or give the pill `margin-left:auto`), and make the dialog's mark shrink to the dialog (mark the `.modal` element itself, as `data-mark="self"` already does for fixed panels). Record both in the Verification log with a browser measurement on two views.
Erred: zz-execute
Upstream: none

### F6 [medium] A surface registered as the Design allows, without `err`, breaks the badge on every tick; a late `register` redraws nothing
Where: z-nile/app/live.js:1419-1421 (`updateBadge`: `err: s ? s.err() : null`), z-nile/app/live.js:1413 (`liveSurface`), f0578.md:140
Evidence: The Design gives `register(id, { paint, refresh?, err?, stream? })`. In the harness over http, `LiveApp.result.register("stats", { paint() {...} })` then `#/stats`: `TypeError: s.err is not a function`; the badge keeps the last view's text ("Themes: live, banners off"), the mockup tag keeps its old state, and `tick()` throws again every second. Reproduced. Every test painter passes `err: () => null`, so no test sees it. Also reproduced: a `register` after `install` leaves the rail's count and the badge as they were until the next route change.
Critique: This is the one call every later UI ticket makes; the seven that wait on f0578 will copy the Design's signature. A surface with no error line of its own is the normal case for a simple view.
Consequences: Defaulting `err` means the badge shows "live" for a surface that cannot fail, which is what the Design's badge rule says for `err` null. A late register must redraw the rail, the badge and, when the surface or one of its parts is on screen, the view.
Recommendation: In `liveSurface`, fill the optional members (`err: () => null`, `refresh` absent, `stream` false) and, when installed, redraw rail, badge and the view on screen. Add to `app-live.node.js`: register `{ paint }` only, go to its route, assert no throw across two ticks, the badge text and the rail count.
Erred: zz-execute
Upstream: none

### F7 [medium] A live top part's `refresh` is never called
Where: z-nile/app/live.js:1845-1846 (the refresh loop uses `partIds(onScreen())`), z-nile/app/live.js:1417 (`partIds` defaults its place to "body")
Evidence: Register both `approvals.filter` (a top part) and `approvals.chat` (a body part) with a `refresh` counter, open `#/approvals` over http, deliver one event: `approvals.chat` refresh 1 call, `approvals.filter` 0 calls. Reproduced in the harness. AC3 registers only a body part.
Critique: `approvals.filter` is the first top part a later ticket will turn live; its facts would be fetched never, and it would show its first paint for ever.
Consequences: The loop must cover both places and still call each surface once when an id is in both lists.
Recommendation: Iterate the parts of both places (one helper that returns every part of the surface on screen). Add the two-part case above to `app-live.node.js`.
Erred: zz-execute
Upstream: none

### F8 [medium] The gate tool passes pages that break the rules it exists to hold
Where: z-nile/tests/tooling/app-surfaces.node.js:76-90 (registry and block rules), :125-142 (the `file://` loop), :152-177 (the http loop), :191-212 (`isolated`), :228-233 (main)
Evidence: Each of these broken copies of the app prints `ok`, exit 0 (all run on scratch copies):
- A block whose `act` or `hear` touches `document`, `Date.now()` and `Math.random()` (`isolated` runs only the factory, `render`, 40 ticks and `fill`). It also passes AC2 and AC11.
- A block whose `render` touches the DOM behind `typeof document !== "undefined"`.
- A block commented out with `<!-- -->`, or given `type="text/plain"`: the tool still counts it as the surface's block, the browser shows the not-live line, so the `neither` rule is evaded.
- Two `<script data-mock="board">` blocks (the second silently replaces the first).
- An external `<script src>` added before `live.js`; static markup with an inline `onclick` outside the scripts.
- Made-up, unmarked content drawn by the shell into `#pg-h` or `#top` (the `unmarked` rule reads only the children of `#pg-body`). It also passes AC4 and AC7.
- `owner: "done"`, `"active"` or `"../issues"` (the owner rule is `fs.existsSync(path.join(...))`, and those are folders); a registry row with only `id` and `route`.
- A surface registered live only after the first `hashchange`.
- An unknown third argument (`app-surfaces.node.js z-nile/app . typo`) runs neither part and prints `ok`.
Caught, for the record: a duplicate registry row, an owner with a trailing space, a wrong root.
Critique: After landing no gate runs the ticket's `.test.mjs` files, so this tool and `app-live.node.js` are the whole guard the seven waiting UI tickets meet. The owner's rule (a surface is live or a marked mock, and a ticket's change deletes its mock) is only as strong as these checks. The tempting fix is to patch the first hole only.
Consequences: Exercising acts in `isolated` needs a list of each block's acts: the page already carries them as `data-act` in the rendered marks, so the tool can read them from the block's own render rather than keep a second list. Parsing scripts as the browser does (ignore comments and non-script types) changes how the harness reads blocks, which the acceptance tests also use through the tool's exit code only.
Recommendation: In `app-surfaces.node.js`: (1) in `isolated`, call every act the block's render names, and `hear`, with the DOM, the clock and the random source trapped, and trap them by replacing the globals (a `typeof` guard then sees them and the access throws); (2) read blocks as a browser would (strip HTML comments, require a script type that runs) and fail on a repeated `data-mock`; (3) fail on any `<script src>` other than `live.js` and on inline `on*=` attributes outside scripts; (4) apply `unmarked` to `#top`, `#pg-h`, `#modal`, `#pop`, `#term` and `#toasts` (shell chrome named in an allowlist); (5) require `owner` to match the ticket id pattern or be null, and every row to have `id`, `title`, `where`, `route`; (6) fail on an unknown mode argument; (7) re-check slots and marks after one click per live control (F2). Add one kill case per rule to the tool's own node test in the gate stage (the ticket's sequestered AC8 list stays as it is).
Erred: z-design
Upstream: zz-review

### F9 [medium] Wrong builds of the new live.js wiring pass every suite
Where: z-nile/app/live.js:1419-1426, :1687-1696, :1296-1311; z-nile/tests/tooling/app-live.node.js:84-118
Evidence: Each mutant below survives `app-live.node.js`, `app-links.node.js`, the f0481 and f0483 node tests, the gate tool and the acceptance tests that touch it (run on scratch copies):
- `needsStream: false` in `updateBadge` (the Workers badge never says it is reconnecting).
- `err: null` in `updateBadge` (no surface's error ever reaches the badge).
- the themes registration with `err: () => null`.
- the ticket, raft and tributary registration without `refresh`; the workers `refresh` without its redraw.
- `if (tag && s) tag.hidden = true` (the mockup tag is never shown again after one live view; no test goes from a live view to a mock one).
- `R.coverage` writing the owner's status, or the owner link, without `esc` (no escaping case exists for the new renderer; AC5 uses clean ids).
None is in `mutants.md`. Killed, for the record: approvals without refresh, setup and themes fetch on open, `onScreen` ignoring `surfaceOf`, the tick writing a live detail, a direct load without paint, part refresh.
Critique: The badge and the tag are how the owner tells real from made-up, and the stream state is how he knows the page went stale. A later ticket editing these lines has no test to stop it.
Consequences: Tests of reconnect need the harness to end the stream; `app-live.node.js` already drives events, so one closed-stream case is enough. An escaping case for Coverage needs a hostile status from `/api/units`, which the stub already serves.
Recommendation: Add to `app-live.node.js`: the badge says reconnecting when the stream ends on Workers and on a stream surface only; a surface's `err()` text reaches the badge; a detail page refetches on an event; the workers list redraws on refresh; live view then mock view shows the tag again; Coverage with `<img onerror>` in a unit's state and in an owner id shows it as text. Add the rows to `mutants.md`.
Erred: zz-execute
Upstream: z-design

### F10 [low] Shell rules of the Design that no test holds
Where: z-nile/app/index.html:2941-2947, :2911, :2771-2781, :2881-2886; f0578.md:106, :111
Evidence: These mutants survive AC11, AC1, AC7, the gate tool and `app-live.node.js`: Escape not closing the dialog, the overlay or the menu; Enter with Shift, or while composing, sending; the menu's Reset leaving pause and speed as they were; an empty hash from `file://` not opening Approvals; the shell's `toast` writing its text without `esc`.
Critique: Each is a sentence of the Design with a named behaviour; a later shell edit can drop it unseen.
Consequences: none
Recommendation: One harness case each in the gate stage's node files (`press` Escape with each of the three open; Shift+Enter in the chat field; Reset after Pause and speed 4; `file://` with no hash; a toast with markup in its text).
Erred: zz-execute
Upstream: z-design

### F11 [low] Smaller points
Where: z-nile/app/index.html:2802 (`liveText`), z-nile/app/index.html:2791-2797 (`withFocus`), z-nile/app/live.js:1692-1696 (`paintCoverage`), SETUP.md (the adopting-repository prerequisites), f0578 `acceptance/gate-checks.test.mjs:183`
Evidence: (a) `liveText()` hard-codes "Workers: f0437 not live yet" instead of reading the owner from the registry, and over http that text shows until the first state arrives. (b) `withFocus` builds a selector from the focused element's `data-k` without escaping it, so a focused control whose `data-k` holds `"` would make `querySelector` throw. Read from the code; my injection probes with hostile route ids did not produce such a focused control, so this is not reproduced. (c) Coverage in a page without `SURFACES` paints "0 of 0" where the Design (f0578.md:147) says it lists the registered ids. Read, not run. (d) SETUP.md tells an adopting repository that node is needed for the app page checks, though a tooling copy has no such stage. (e) AC13 fails the first and the last of the stage's five runs only; a stage that ignored a middle run's exit would pass it. Read from the test, not run.
Critique: None blocks the owner; (a) and (c) are places where the registry is not the one source the ticket set out to make it.
Consequences: none
Recommendation: Read the owner in `liveText` from the registry row; escape the `data-k` in the selector (`CSS.escape`) or match by property; make Coverage fall back to the table's ids; correct the SETUP sentence; for (e) add a middle-run kill case to the tool's own node test (the sequestered AC13 stays as it is).
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
The ticket has none (f0578.md:409, "none"); nothing to rule on.

Observed criteria (a person's steps, not ruled here): OC1 and OC2 were not run by a person in this review. My browser run is a proxy only, and it is where F1 to F5 came from, so both steps should be run by the owner after the fixes.

Code mode checks with nothing to report: Sequestration, Architecture rules (the shell is the one DOM adapter, blocks are pure, live.js keeps `make(env)` pure with `install(g)` the adapter), Performance (a tick costs 2.8 ms on Stats and 6.9 ms on Tickets, twice a second), Repository safety, Bounded commands, the Overrides check, a ruling line in the diff (the diff adds no `shipped:` or `Ruled` line: the two `Ruled` bullets under Open to the human predate this stack, and the matches in `results.txt` are spec case names in a gate log), Code simplification.

Outside the diff, not findings: an unhandled rejection in `A.flat` (z-nile/app/live.js:817) for junk approvals facts exists on origin/main too.

Verdict: changes
