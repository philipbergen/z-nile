# Review 003: R0279 (final mode)
Inputs: the layer commit 10ad8807c (one squashed commit; the fixes were made in ed2e2a828) against origin/main e20781fa9, merge base c2286ef2f; `final-review-002.md`, `final-refute-002.md` (all five findings answered fixed, none refuted, and the three points round 2 saw and did not raise fixed too), the amended Design, the new Deviations entry and Verification log of f0578.md, the 26 new rows of `mutants.md`, and the code as it stands. During the review a tracker commit was added to the branch (75b686912 "tracker: approve f0578", `approval.md` and `provenance.md` only): the source reviewed is 10ad8807c's, which HEAD's still is.

This round checks the answers. It is the last round (risky: three). A new finding is raised only for a defect in the lines the fixes changed.

Checks run:
- `./zn sync --fetch`; `./zn check f0578`: 13/13 criteria passed.
- The five node files of the `app page (node)` stage as `z-nile/check.sh` runs them: all exit 0 (`app-surfaces.node.js` prints `ok`; an unknown third argument exits 2; a wrong root fails `owner`).
- The 13 spec files of other tickets that read the page: 39 passed, 0 failed (4 executed, 9 from the cache). The Verification log says 40; I count 39 in rounds 2 and 3 with the same list. No Luau file changed in this round, so `stylua` and `selene` have nothing new to read.
- Sequestration: `check.sh` and `acceptance/` did not change between rounds 2 and 3. `Overrides: none` holds.
- Each fix of this round put back on a scratch copy of the app (and, for the tool's rule, of the test files), one at a time, 38 copies, and `app-live.node.js`, the gate tool and `app-links.node.js` run on each. Every revert of F1, F2, F3, F5 and of the three "seen" points is killed by the case the refute names (26 killed). The 11 survivors are in F2 below; one more (the Themes painter writing its body itself) is the same thing today, as Themes has no part.
- `app-live.node.js` on a byte-identical copy of the app in the scratch folder: exit 0 with the working folder inside the repository, exit 0 with `ZN_REPO_ROOT` and with the root as second argument; from a working folder outside any repository with neither, it fails `owner` (13 lines), which is right: there is no tracker to read. No `os.tmpdir()` or `mkdtemp` is left in the file. The harness's `page` option reads the page from memory and `live.js` from the folder.
- My 20 broken copies of round 1 through the tool: all 19 broken ones fail, with the line they should. Eight correct future pages (f0580's `also` and `layout` keys, new parts under live Approvals, the live ticket page, live Workers, live Themes and a mock view; parts turned live with their blocks deleted): the same results as in round 2, no new false failure. Twelve blocks with an act of a given kind: in F3 below.
- A real browser again (Brave headless over the DevTools protocol, the branch beside origin/main, a stub daemon in the scratch folder for http that can answer `/api/state` late or with an error, `file://` for the mocks, 1400 by 900). No exception or console error on any load.

The answers, one by one:
- F1 closed. Brave over http, `approvals.actions` registered by hand as a live part with a field: it reads "live actions for f0482" at load and "f0446" after Next; "abc" typed in its field, then an event: focus still on the field, value "abc", caret 3, and "d" goes on ("abcd"); the mock chat beside it keeps its mark, and its field typed "hi there" is the same element with focus and text after an event. The address and `st.route.id` name the ticket on show at load, after Next and after Previous (on origin/main `st.route.id` stayed null). A deep link to a waiting ticket shows it; a hash for a ticket not in the queue (`#/approvals/zzzz`) shows the first with the note "No ticket zzzz waits for your approval", address and route set to it; Back from Themes lands on the ticket left, Forward goes on; a typed hash for another ticket shows it with both slots marked. Themes, a ticket, a raft and a tributary page keep one root and their text across an event (on origin/main the ticket page went blank after an event in this stub); Themes keeps focus on its control.
- F2 closed. Brave from `file://`: Send back by keyboard opens with focus on `sb-msg`; "Talk it through first" opens the popover over the dialog at 277,460 beside the link (277,746), focus on `pop-copy`, still there after an event and two ticks; Tab cycles `pop-term`, `pop-cli`, `pop-x`, `pop-copy` inside the popover; the first Escape closes the popover with focus on `sb-talk`, the second the dialog with focus on `sendback`. Dialog, Talk, Open in terminal: Tab stays on `term-x` (origin/main let it go to the page behind), Escape gives focus to `sb-talk`, the next to `sendback`. Talk, terminal, Escape over the page: focus on `talk-ticket:c0083`. The send-back's result dialog, then Escape: focus on `sendback` (origin/main: nowhere). A route change with the dialog and the popover open closes both and moves no focus (origin/main left the dialog open). The opener's row filtered away with the popover open: Escape closes it, focus nowhere, as on origin/main. Over http the dialog opened from the mock part keeps "hello world" and focus across an event. The worker panel opens with focus on `wclose`; Escape goes to `#/workers` with focus on its heading. The heading is the right place: no Workers view of the branch has a row or link for a worker (0 links to `#/worker/` on it, from `file://` and over http), and origin/main's own code went to the heading when the row was not there (`focusHeading()`). What the heading focus does not cover is F1 below.
- F3 closed. The Tab stops are the browser's: Tab and Shift+Tab cycle `sb-msg`, `sb-lesson`, `sb-talk`, Not yet, `sb-go`, the checked stage, and never leave the dialog (origin/main left it on Shift+Tab). The cases the refute names fail on the old code.
- F4 closed, as measured above.
- F5 closed. An act and a `hear` that read `st` fail `isolated` with the name; an act that throws a TypeError on its made-up data passes. What the rule still lets through is F3 below.
- The three points seen in round 2: closed. The dialog opens in its message box, Talk on Copy, and over http the pill reads "Workers: loading" before the first state (measured with the state held back 2.5 s), "1 worker working" after it, and "Workers: cannot reach the daemon" when `/api/state` answers 500.

## Findings

### F1 [low] After the worker panel closes, focus is on the heading only until the next state event over http, and nowhere when the panel is left to a mock view
Where: `z-nile/app/index.html:2838`; `z-nile/app/live.js:1445`.
Evidence: Brave over http: `#/worker/claude-66554@M5-Max`, Escape: focus on the `h1` "Workers"; one state event later focus is on `body`, as `renderLiveWorkers` writes `#pg-h` again with every paint and `withFocus` brings back only an element with a `data-k`. Brave from `file://`: a worker link on `#/tickets`, then Back: focus on `body`; origin/main put it on that page's heading. `$("#pg-h h1")` finds nothing on Tickets or Stats, whose heading is inside the mock's mark (`#pg-h h1` is there on Approvals, Workers and Themes only).
Critique: the fix of round 2's F2 gives focus to something that the live Workers view replaces a few seconds later, and looks for the heading where only three views have one. The case "worker: Escape puts focus on the page's heading" runs from `file://` and does not paint again.
Consequences: a keyboard user who closes the panel over http starts again from the top of the page after the next event; one who goes Back to Tickets or Stats starts from the top at once. No text or data is lost.
Recommendation: look for the heading in the view (`#view h1`), and keep it across a live paint: either `renderLiveWorkers` leaves `#pg-h` alone when its header text has not changed, or `withFocus` gives focus back to the page's heading when that is what had it. Add a case over http (close the panel, send an event, focus still on the heading) and one for Back to `#/tickets`.
Erred: zz-execute
Upstream: none

### F2 [low] Parts of this round's fixes that no test holds
Where: `z-nile/app/index.html:2995`, `:2938`, `:2914`, `:2834`, `:2961`, `:2838`, `:2993`, `:2936`; `z-nile/app/live.js:1539`; `z-nile/tests/tooling/app-live.node.js:715-790`.
Evidence: these changed copies pass `app-live.node.js`, the gate tool and `app-links.node.js`: (a) a terminal over the dialog is not trapped (`topLayer` gives the dialog); (b) the dialog that takes another's place loses its opener (`mBy = by`), and `showModal` reads the opener again while open; (c) a route change, and Reset, give focus to the dialog's opener (`closeModal()` for `closeModal(true)`); (d) the heading takes focus after every route change (`else if (prev)`); (e) a radio group with none checked loses every Tab stop; (f) `apply` does not hand an overlay's opener on for the two calls that pass a field (`:2979`, `:2983`); (g) the detail painter keeps its body under another surface's parts (`paintBody("approvals", "dt-root", …)`), which draws Approvals' two mock parts on every ticket, raft and tributary page.
Critique: the behaviour is right in the browser for (a) to (c) (measured above); nothing fails when it stops being so. (d) and (g) would change every page a person sees and pass the gate.
Consequences: a later ticket that edits the layers, the painters or the Tab stops can undo these and stay green. f0580 adds parts under the ticket page, which is where (g) matters.
Recommendation: add cases to `app-live.node.js`: Tab with the terminal over the dialog stays in the terminal; the result dialog's Escape gives focus to Send back; a route change with the dialog open leaves focus where it was; a route change between two views that are not the worker panel does not focus the heading; a dialog whose radio group has none checked keeps its radios as stops; over http a ticket page's body holds no slot of another surface.
Erred: zz-execute
Upstream: none

### F3 [low] The tool's new rule for an act reads only the names that throw: the shell's state behind `globalThis`, a `typeof` test or a `try` passes, and a browser's own function fails as "not its own"
Where: `z-nile/tests/tooling/app-surfaces.node.js:149-150` (`UNDEF`, `why`), with `actFails` and `hearFails`.
Evidence: on a correct copy with one more block (`stats.explorer`), an act `$w.n = globalThis.st.view.length` passes (a TypeError in the bare run, left to the block), `typeof st !== 'undefined' ? st.view.length : 1` passes (no error in the bare run), `try { toast('x') } catch (e) {}` passes. An act that calls `structuredClone` or `new URLSearchParams(...)` fails with `FAIL isolated stats.explorer: its act bump names structuredClone, which is not its own`. `st.view`, `render()`, `setTimeout`, `location` and `Date.now()` fail, as they should.
Critique: the Design's sentence for the page's globals says a `typeof` guard reaches them too, because they are defined to throw; the shell's own names are not defined at all, so the same guard hides them. The message for a function every browser has says the block reached outside its world, which it did not.
Consequences: the owner's "share code, own data" ruling is held for an act written plainly, not for one written defensively. A later block's author who uses a browser function reads a wrong reason and has to guess that node's bare context lacks it.
Recommendation: define the shell's top-level names (read from the `<script id="shell">` text: `st`, `render`, `toast`, `apply` and the rest) in the bare context to throw the tool's own trap when read, as the page's globals are, so `typeof`, `globalThis` and `try` reach them; say "is not defined in a block's world (the kit and its own data)" for any other missing name. Add the three evasions and one browser function as cases beside the two at `app-live.node.js:898`.
Erred: zz-execute
Upstream: none

### F4 [low] The dialog closed under its popover leaves the popover open, where origin/main closed both
Where: `z-nile/app/index.html:2941` (`apply`, `eff.close`), `z-nile/tests/tooling/app-live.node.js:752`.
Evidence: Brave from `file://`, both builds: Send back, "Talk it through first", then the dialog's "Not yet" (a click beside the popover). origin/main: dialog and popover closed. Branch: dialog closed, popover open over the page, focus on `sendback` behind it; Tab then goes into the popover and Escape closes it with focus on `sendback`. The new case asserts the branch's behaviour.
Critique: the Deviations entry lists five changes of behaviour and not this one; the case was written to prove the opener's fall-back, and holds the difference in place.
Consequences: a popover about a send-back stays on screen after the send-back was dropped. Nothing is lost and one Escape closes it.
Recommendation: either close the overlay whose opener goes with the dialog (as origin/main did) and prove the fall-back with a dialog that takes another's place, or add the difference to the Deviations entry so the owner sees it.
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
The ticket has none (f0578.md, Judged: "none"); nothing to rule on.

Observed criteria (a person's steps, not ruled here): OC1 and OC2 were not run by a person. OC1's text now names the dialog's caret, the popover over the dialog and its two Escapes and the terminal's Escape; my browser run is a proxy for those and passed them.

The one decision asked about, the worker panel's Escape giving focus to the page's heading and not the worker's row: sound. The row is not on any Workers view of the branch, the heading was origin/main's own fall-back, and Escape still goes to `#/workers` as it did. F1 is about where the heading is looked for and how long the focus lasts, not about the choice.

Seen, and round 2 could have listed it, so not raised: Escape on the panel of a worker that does not exist (`#/worker/no-such-worker`, the mock's "Not found") does nothing, where origin/main went to `#/workers`; the `data-escape` of round 1's fix is on the found panel only (`index.html:2604`).

For the tickets that wait on this one: a live part is rebuilt by every paint of its surface, so its field needs a `data-k` (to get focus back) and must render its typed text from its own state (the Design says the second); a painter of a surface with body parts writes through `paintBody` (f0580's design names three `withParts()` calls); a block's act may use the kit, its world and JavaScript's own names, not a browser's (F3).

Trace: refilled at 10ad8807c. `./zn trace R0279 --check` on the file as it lies uncommitted prints one line, `row Commit, commit: table is stale (commit 75b6869129f9 added to R0279/1/f0578 before trace.md)`: the approval commit came onto the branch during the review, and the engine then wants `trace.md` committed after it (`z-nile/engine/trace.luau`, `staleReason`). Every row passes. In a throwaway clone in the scratch folder with `trace.md` committed on top, the same command prints `ok: R0279`.

Code mode checks with nothing to report in the changed lines: Sequestration, Architecture rules, Performance (`stops` reads a dialog's inputs once per radio, a handful; `paintBody` writes one slot per live part), Repository safety (the node file writes no fixture any more), Bounded commands, Lessons.

## Open to the human
- final-review-003 F1: after the worker panel closes, the heading's focus is lost at the next state event over http, and is not given at all when the panel is left to Tickets or Stats (low).
- final-review-003 F2: seven parts of this round's fixes that no test holds, among them the heading taking focus after every route change and a detail page drawing another surface's parts (low).
- final-review-003 F3: the tool's rule for an act lets the shell's state through behind `globalThis`, `typeof` or `try`, and fails a browser's own function with a wrong reason (low).
- final-review-003 F4: the dialog closed under its popover leaves the popover open, where today's page closes both; not in the Deviations entry (low).

Verdict: approve
