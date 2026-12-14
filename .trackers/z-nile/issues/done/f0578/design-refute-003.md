# Refute 003: f0578 (answers design-review-003)
The owner ruled two questions before this answer, and both are recorded where the skill puts them: "Share code, own data" (f0578.md, The page, item 2: the simulation's code lives once in the kit's frozen `KIT` as pure functions of a world, each block makes its own world with `world()` and holds its data there, `FAIL unused-kit` names a part no remaining block uses; G19 is replaced by the ruling, G3 rewritten to the new shape) and "The seven wait for f0578" (the open bullet, now ruled; G13 rewritten to point at it). The prototype was rebuilt that way (`experiments/E11-prototype/transplant.mjs` replaces `transplant.py`): the page is 2,963 lines and 0.30 MB (round 2: about 10,000 lines and 1.3 MB), and `size` is 3850 (index.html 1,485 insertions and 1,328 deletions against today's, live.js 122 changed lines, the tool and its harness 716, the gate, app-copy, its watch file and app-live 101, the skills, README and SETUP about 20, mutants.md about 60).

- F1: fixed: `approvals.actions` is the ruling only: E14 records it from `#main .gprog`, `.rsum`, `.gacts`, `form.cform` and `.rbar` (8 buttons and 199 characters at load; with the change form, with one guess ruled, and its approve and send-back dialogs as their own `KEEPS` keys), the block shows one line naming the made-up ticket and guess and then exactly those parts, today's Queue, picture and mockup controls go with the walkthrough, and the chat's own Conversation control replaces the walkthrough's chat toggle (Hide conversation stays as an act of `approvals.chat` that closes it); the block table, "The mock blocks" (the walkthrough is mock of the live `approvals` and goes), step 6 and OC1 say so (G22); AC4 asserts that no mark under live Approvals over http holds any of the walkthrough's headings, and AC11 that `approvals.actions` shows none of it; the wrong build "a made-up walkthrough in approvals.actions" fails AC4 and AC11; consequences: `approvals.actions`'s KEEPS rows, the block table and the acts change, and the three digests; the walkthrough's Queue, picture and mockup controls leave the mock (they were the live walkthrough's), checked by E14 on today's page and AC1 to AC13 on the prototype
- F2: fixed: E14 now also records, for every control of every region, the kinds of change one click makes on today's page from that state on a fresh page (a route of a kind, a dialog, its closing, an overlay, a toast, the region drawn again, or "other" when only something elsewhere changed, classes aside), from states in which the act has an effect (`approvals.actions@fine` for Undo, `tickets@search` for the clear control, the event page after 40 ticks), and the route kinds the region links to; AC11 clicks each recorded control on the built page (the harness's `effectOf`) and asserts at least today's kinds, "other" asked for only when it was all today's did, and asserts the links (G28); the reviewer's `deadacts` and `nolinks` builds, a block whose simulation does nothing, Stats without its charts, Hide conversation dead and Undo dead each fail AC11 (wrong-builds table below); consequences: E14 takes about 4 minutes instead of 1 (each control is clicked on a fresh copy of today's page) and AC11 about 7 s; a control whose effect today is only a class change asks for no kind, so a builder may restyle; checked by the prototype passing and every listed wrong build failing
- F3: fixed: the tick no longer redraws a moving mark whole: it renders the block into a detached element and changes the mark in place (same tag and `data-k` keep the element, attributes and text written where they differ, a focused field skipped, a `data-fill` element keeps its drawing), so no control outside what changed is replaced (G25; chosen over per-block regions, which would ask every moving block to name its moving parts by hand and still replace a Talk button inside a changed feed row); R13 says the tick replaces no control; AC11 holds each control of every moving block across 10 ticks and asserts it is still connected and a click on it still has its effect; the wrong build "the tick redraws marks whole" fails AC11; consequences: the shell gains a small in-place writer (about 40 lines in the prototype) and a block's moving text is written in place rather than redrawn, so a block that changes its markup's shape on a tick sees elements replaced only where tag or `data-k` differ; typing and AC6 are unchanged (AC11's typing cases and AC6 pass)
- F4: fixed: live.js's patch renames `settings` when NAV holds it and appends `setup` only when NAV holds neither (live.js section); `FAIL rail` also fails when the rail's entries are not NAV's, each once; AC5 asserts the rail's `data-v` values are NAV's eight, each once, over http and from file://; the wrong builds "Setup twice" fails AC5 and AC8, and AC8 has the case `rail` (a NAV with Setup twice); consequences: none beyond live.js's one line: a test box whose NAV still says `settings` still gets the rename (AC5 from file:// and app-live pass)
- F5: fixed and recorded as G26: the block leaves each chart and graph as a `data-fill="<key>"` element; the shell, the page's one DOM adapter, measures its `clientWidth` after every write of the mark and at `resize` and asks `MOCK.fill(id, key, width, route)`, which the block answers as a pure function of the width (today's `el.clientWidth` drawing); `narrow` is today's two media queries read by the shell at load and at resize into the frozen `Ctx` (whose keys are now `route`, `now`, `owner`, `paused`, `speed`, `narrow`), and decides only the conversation's first state (closed at 1180 px or less, as today's `fresh()`), its `queue` flag (880 px or less) is handed too, but the queue drawer it narrows today belongs to the live Approvals queue, which has no block, and the drawers' layout stays the page's CSS as today; R19, The page and Usability say so and OC1 asks to look at two window widths; AC2 compares each block's fill at 640 alone and in the page, AC11 asserts every Stats chart drawn at its element's width (640) and again at 900 in the same element after a resize, and that a narrow window starts the chat closed with a Conversation control that opens it; the wrong builds "fixed chart width" and "narrow ignored" fail AC11; consequences: `Ctx` gains three keys (`paused`, `speed`, `narrow`) and `Block` the member `fill`; AC2's bare context hands them frozen and compares fills, and `FAIL isolated` compares fills too
- F6: fixed (G23, G24): the shell holds one clock (`paused`, `speed`), takes `sim-toggle` and `sim-speed` before any block and hands them to every block's context through `MOCK.set`, so Pause and the speed act on every mock as today's one simulation did; with the code shared and the data own (the ruling), every simulation block starts from the same seed and ticks in step, and the changes a person makes (an approval, a takeover, a send-back) are told to every block, applied once each (a ledger in each world keeps the sender from applying its own twice); AC11 asserts 20 ticks change no simulation block's render after Pause, Resume shows, speed 4 moves Stats' clock 4 s in 2 ticks, and after an approval, a takeover, a send-back and 60 ticks at speed 4 every event, worker and queue link of every block leads to a page that has it; the wrong builds "pause per block", "send-back not told" and "takeover not told" fail AC11 (see the table for the takeover case); consequences: every simulation block hears approved, takeover and sentback, and a kit part a hearing block calls must not touch the page: checking the takeover case found the kit's `closeModal` doing so, now one pure `closeModal` the blocks share; checked by AC11's takeover, which is now taken (it asserts one is offered) instead of skipped when none was
- F7: fixed (moot): the owner ruled "Share code, own data", the third option this finding names (G19 now points at the ruling; G3 rewritten); the ruling's gate rule is `FAIL unused-kit`, with both sides in AC8 (stats turned live and its block deleted names exactly its own parts, `cardHead`, `tile` and `statsHtml`; with those deleted too the check passes); consequences: the page is about 2,960 lines instead of about 10,000 and `size` 3850 instead of 10800; the shared code stays in the page until the last mock goes, which `FAIL unused-kit` keeps honest
- F8: fixed: the open bullet now says all six prepared tickets promise an untouched `index.html` (f0482, f0566, f0446, f0432, f0562.md line 70, f0563.md lines 90 and 350), and carries the owner's ruling "The seven wait for f0578" with who writes the edges and when; the Regression guard's f0562/f0563 line says the same; consequences: none: the counts are read off f0562.md and f0563.md
- F9: fixed: a block whose region is a fixed panel returns it as one root with `data-mark="self"` and `MOCK.mark` marks that element (its class, `data-mock-of`, `data-owner`, the label as its first child, an inset outline), so the worker page's outline surrounds its panel (G27); AC11 asserts the worker's mark is the panel itself with its label, and the wrong build "the worker mark wraps its panel" fails AC11; `SETUP.md` is in Touched modules: its tools row and its prerequisites line say node is required for z-nile's gate (`experiments/E11-prototype/setup-edit.py`), and the 19 spec files that name SETUP.md pass with the edit applied (E12); consequences: `SETUP.md` joins Touched modules, and the specs that read it are run with the edit (E12); a mark on a panel is an outline inset by 4 px, contrast unchanged (AC12)

## Wrong builds of all three rounds on the rebuilt prototype
`experiments/E11-results.txt` has each build's full line (the ACs it fails and passes). Builds marked R3 are this round's: the reviewer's four and the designer's own, one or more per finding and four that break the ruling.

| wrong build | fails |
|---|---|
| conforming prototype | **none** (passes) |
| F1 every block hollow (one made-up line) | AC2 AC4 AC8 AC11 AC13 |
| F1 tickets keeps 3 rows (round 1's prototype) | AC11 |
| F1 tickets drops its column headers | AC11 |
| F1 guess drops its h3 headings | AC11 |
| F1 stats drops half its text | AC11 |
| F3 a shared store in the kit (the stats tick moves it, workers.queue shows it) | AC2 AC8 AC11 AC13 |
| F3 a shared store in the shell | AC2 AC8 AC11 AC13 |
| F3 a store beside MOCK handed through ctx.world (the reviewer's) | AC2 AC8 AC11 AC13 |
| F3 a block reads the shell's state | AC2 AC8 AC13 |
| F3 a block reads the clock | AC2 AC8 AC11 AC13 |
| F2 tickMock only steps MOCK (screen never moves) | AC8 AC11 AC13 |
| F2 no redraw after an act | AC11 |
| F2 withFocus is f() | AC11 |
| F2 the tick redraws the whole view | AC11 |
| F2 no Talk control handler | AC11 |
| F2 the menu's Reset does nothing | AC11 |
| F2 apply ignores open, close, modal and route | AC4 AC11 |
| F2 typing redraws the whole mark (round 1's G18) | AC11 |
| F2 a click on a field is an act | **none** (passes) |
| F2 a mock form submits the page | AC11 |
| F2 Enter in a field does nothing | AC11 |
| F8 a mock act's toast is unmarked | AC4 |
| a part registration does not reach (slots ignore live parts) | AC3 AC8 |
| a list route registration does not reach (kind-or-view lookup) | AC3 |
| a live painter that never paints (themes) | AC4 AC8 AC13 |
| no rail redraw on a direct load | AC5 AC8 AC13 |
| F7 the 15 s refresh ignores a surface's refresh | AC3 AC5 AC13 |
| F7 the top bar ignores live parts | AC3 |
| a text-matching app-surfaces check | AC8 AC13 |
| F10 the tool ignores issues/active/ | AC8 |
| F3 the tool has no isolation rule | AC8 |
| the mark's colours fail contrast | AC8 AC12 AC13 |
| F4 the stage's runs are not chained (the last one decides) | AC13 |
| F5 the guard hangs on one file (round 1's) | AC13 |
| R3 F2 deadacts: 13 controls do nothing (the reviewer's), Pause and speed too | AC11 |
| R3 F2 nolinks: eight blocks link nowhere (the reviewer's) | AC11 |
| R3 F2 nosim: no block moves (the reviewer's) | AC2 AC8 AC11 AC13 |
| R3 F2 nocharts: every chart left empty (the reviewer's) | AC11 |
| R3 F1 approvals.actions shows a made-up walkthrough | AC4 AC11 |
| R3 F2 Hide conversation does nothing | AC11 |
| R3 F2 Undo does nothing | AC11 |
| R3 F3 the tick redraws marks whole (round 2's tick) | AC11 |
| R3 F4 Setup twice in the rail (round 2's NAV patch) | AC5 AC8 AC13 |
| R3 F5 charts drawn at a fixed width | AC11 |
| R3 F5 the narrow window ignored | AC11 |
| R3 F6 Pause and speed per block (round 2's) | AC11 |
| R3 F6 a send-back is not told to the other simulations | AC8 AC11 AC13 |
| R3 F6 a takeover is not told to the other simulations | AC11 |
| R3 F9 the worker's mark wraps its fixed panel | AC11 |
| R3 ruling: one world for every block (shared data) | AC2 AC4 AC8 AC11 AC13 |
| R3 ruling: a part keeps state in its closure | AC2 AC8 AC11 AC13 |
| R3 ruling: a kit part no block uses is left behind | AC8 AC13 |
| R3 ruling: the kit's table of parts is not frozen | AC2 AC8 AC13 |
| F5 a missing file is skipped, not failed | **none** (passes) |

Still passing: the conforming prototype (as it must), and two builds equivalent to the Design, the same two as round 2: a click on a field acting (no field of today's page carries `data-act`, so no click on a field reaches an act either way) and a missing file skipped (node fails on a missing file and names it anyway). The first run also let through the reviewer's `nolinks` build and "a takeover is not told": the first because the build's own pattern (`<a href="#`) matched none of the prototype's links (`<a class="lk" href="#`), so it changed nothing (fixed in the build; it now fails AC11), the second because AC11's takeover step was skipped when the worker on screen offered none. AC11 now takes over a lost worker's work and asserts it is back in the Workers queue, which found a real defect in the prototype (the kit's `closeModal` touched the page when another block heard the takeover, so the tell stopped at the first block); with that fixed the build fails AC11.
