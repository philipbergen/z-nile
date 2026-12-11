# Review 001: R0283 (final mode)
Inputs: branch R0283/1/f0580 at 12dc6ec86 (top layer finished at 440c67f710d40d0319408d63f874ac221ebcadb1), `git diff origin/main...HEAD` against origin/main 1cfbf0f7d (merge base 8b3ad0943), f0580.md, guesses.md (G1 to G15), mutants.md, check.sh and acceptance/, R0283.md, `./zn capture f0580`.

Reviewer: claude-opus-5-5 (`./zn model final-review --for R0283`; it reports the builder's model as a guess, so same-model is not reported).

## What I ran
- `./zn check f0580`: 16/16 criteria passed.
- `z-nile/check.sh --affected`: GATE PASSED, exit 0. Its "app page (node)" stage ran app-surfaces (ok) and app-md (ok). The 23 selected Luau specs were all skipped ("z-nile Luau specs are suspended", origin/main:z-nile/settings.toml), so app-cli.spec.luau (which runs app-live.node.js) and app-links.spec.luau ran nowhere in the gate. I ran their node tools myself (below).
- `node z-nile/tests/tooling/app-live.node.js z-nile/app`: exit 0. `node z-nile/tests/tooling/app-links.node.js z-nile/app`: exit 0. `node z-nile/tests/tooling/app-surfaces.node.js z-nile/app ..`: `ok`. `app-md.node.js`: `app-md: ok`.
- Sequestration: the three-dot name-status diff lists only `A .trackers/z-nile/issues/active/f0580/acceptance/watch.txt`, which `./zn finish` writes (zz-review lesson finish-watch-is-generated). No check.sh or spec changed.
- `./zn trace R0283 --check`: `ok: R0283` after filling trace.md.
- Probes in the page harness (`./zn run --time 120`), on the worktree's page: over http on #/workers, three live repaints (`renderWorkers()`) keep exactly one slot each for workers.queue, workers.claims and workers.spawn; the claims slot is the same node after them; a released claim stays released; focus stays on Launch background worker; the queue shows the launching worker; no errors. G15 holds.
- 19 wrong builds of my own, each on a copy of the page outside the repository, run against approvals, views and surfaces test files (`./zn run --time 1500`): 5 killed, 13 survived, 1 control (no change) survived as it should. Survivors are in F2.
- The old app-live.node.js (origin/main) against today's page and against a copy where withParts prepends its slots (F4).
- Headless Brave over the DevTools protocol, `file://`, both themes: screenshots of Approvals, Workers, Stats, Ideas, #/ticket/f0578 and #/designs/c0553, every new mark found on its route; keys: `i` opens New idea with focus in Title, `a` typed there stays text, Escape closes it and focus returns to New idea, `r` opens the drawer.

### F1 [high] A file dropped anywhere outside the attachment area is not stopped, so the browser opens it and the app is gone
Where: z-nile/app/index.html:4388-4389 (the f0580 `dragover` and `drop` listeners), z-nile/app/index.html:4370-4371 (f0579's)
Evidence: in the harness on #/ideas, `dragover` and `drop` with `dataTransfer.files` fired on the view's heading come back with `defaultPrevented: false` (on the `[data-files]` area both are `true`). Neither f0579's listeners (they act only while a card is dragged) nor f0580's (only on `[data-files]`) prevent a file drag anywhere else, and a browser's default for a file dropped where nothing prevented it is to open that file in the tab. f0580 adds a drop target and tells the owner to drag a PNG from the desktop onto it (OC2): a drop a few pixels outside the dashed box replaces the app with the picture, losing every mock change and, over http, the live page. AC10's "ignores a drop elsewhere" is tested only as "nothing is attached" (views.test.mjs:149-150). I could not make headless Brave perform the navigation (its CDP drop was intercepted), so the navigation is the browsers' documented default, not something I watched.
Critique: the tempting fix is `preventDefault()` on every `dragover` and `drop` on the document. That also swallows a drop into a text field (dropping text into the Talk note or New idea title) and f0579's card drag.
Consequences: the listener must tell a file drag from a text or card drag (`dataTransfer.types` includes `"Files"`), leave f0579's `dragging` path alone, and say what a stray file drop does (nothing, or a toast "Drop it on the attachment area").
Recommendation: one document listener that, for a drag whose `types` include `"Files"` and whose target is not inside `[data-files]`, prevents `dragover` and `drop` and does nothing else (optionally sets `dropEffect = "none"`). Cases in a tooling test the gate runs: a file drop on a heading is prevented and attaches nothing; a text drop into a textarea is not prevented; f0579's card drag still folds.
Erred: zz-execute
Upstream: z-design

### F2 [high] The acceptance tests pass builds that are wrong in ways the ACs name
Where: .trackers/z-nile/issues/active/f0580/acceptance/views.test.mjs:127-157 (AC10), :65-102 (AC8), :104-123 (AC9); approvals.test.mjs:130-172 (AC3), :243-272 (AC6)
Evidence: each of these wrong builds passes approvals, views and surfaces test files unchanged (a copy of the page, `node --test`):
- dragover never prevented (index.html:4388 emptied): in a browser `drop` never fires on the area, so no real file can be attached; AC10 passes because the test fires `drop` directly and never checks `dragover`.
- `drop` not prevented (`e.preventDefault()` removed from index.html:4389): in a browser the dropped picture is also opened in the tab; AC10 passes, nothing checks `defaultPrevented`.
- GIF and WebP refused (kindOf narrowed to png and jpeg): AC10 says "PNG, JPEG, GIF or WebP"; only PNG is ever tried.
- any picture URL accepted (the `data:image/` check removed): the design says "a picture whose URL is not a `data:image/` URL" is refused; no case gives one. The build also accepts `blob:` (index.html:4070), which the design does not allow (probe: `blob:http://x/1` is attached) and no guess records.
- triage never checks `fixes` (only depends_on): AC6 "names what is not an id and refuses to save it" is only tried on depends_on.
- a saved view's load keeps the current bucket: AC8's load case loads "Rework by tributary" then "Mine", both bucket `week`, after the bucket was already set to week.
- the key acts while composing, while the menu is open, or in a contentEditable: R5 and the design's edge cases name all three; AC3 tries none.
- the Talk note is not reset when the popover opens, and the act does not cap the note at 300: AC9 opens the popover once per page and only reads the `maxlength` attribute.
- approvals.actions hears `ruled` for any `g`, not only `G<n>`.
Killed, for contrast: Send back not telling `ruled` (AC2), the explainer's invalid state without `./zn explain` (AC4), Coverage's list holding owned rows (AC12), the reader's unknown id (AC5).
Critique: the specs are sequestered and may not be edited, so the tempting answer is "OC2 covers it". OC2 was not run (Verification log), and the design itself makes the drop a Checked proxy.
Consequences: the missing cases belong somewhere the gate runs. The app page stage runs app-surfaces.node.js and app-md.node.js; app-live.node.js runs only through app-cli.spec.luau, which the suspended Luau specs skip today.
Recommendation: add the cases to a node tooling test the gate's app page stage runs (or give app-live.node.js a gate stage of its own), each pinning its guard's own message and an unchanged state: a dragover and a drop on `[data-files]` are prevented; a GIF and a WebP are attached; a picture with an `https:` or `blob:` URL is refused (and drop `blob:` from the block, or record a guess for it); a bad `fixes` id is named and refuses Save; loading a view sets a bucket that differs from the current one; `r` does nothing with `isComposing`, with the menu open and in a contentEditable; the note is empty when the popover opens again and an act with 301 characters keeps 300. Record the gap on the ticket for the owner, since the sequestered AC text was not met by its own test.
Lesson: zz-test/guard-needs-its-own-case
Erred: zz-test
Upstream: z-design

### F3 [medium] The passkey prompt is a dialog outside the layer stack: keys act behind it, Escape does not cancel it, and focus is lost
Where: z-nile/app/index.html:3932-3950 (approvals.passkey), :3710-3744 (approvals.rework), :4346-4347 (the key's "busy" test)
Evidence: in the harness on #/approvals, click "Approve with passkey": the block draws `<div class="pl-pk" data-pk="prompt" role="dialog">` and focus falls to `body` (the pressed control is gone). Press `r`: the send-back drawer opens behind the "dialog". Press Escape: the prompt stays `prompt` and the drawer stays open. R5 and AC3 say a key does nothing while a dialog is open, and the shell's layers (index.html:4203-4206) give Tab and Escape to the top layer; this "dialog" is in none of them (`modalOf`, `overlay`, `st.menu` are all null). The send-back drawer has the same Escape gap: Escape closes nothing while it is open (the shell would act on a `data-escape` control, and the drawer declares none).
Critique: the tempting fix is to drop `role="dialog"`, which hides the problem from assistive technology and leaves the keys acting during a security prompt.
Consequences: either the prompt goes through the layer stack (returned as `{ modal }`, so the Tab trap, Escape and focus return come with it, and a key does nothing while it is open), or it stays inline, is not called a dialog, declares `data-escape="pk-cancel"`, and moves focus to Touch the key when it opens. The drawer then declares `data-escape="rw-cancel"` and takes focus into its note.
Recommendation: open the passkey prompt as a dialog through `{ modal }` (f0567's prompt is a blocking step), give the drawer `data-escape="rw-cancel"` and focus on open, and add cases: `r` with the prompt open does nothing; Escape cancels the prompt ("Cancelled: nothing was signed …") and closes the drawer; focus is inside each when it opens and back on its opener when it closes.
Erred: zz-execute
Upstream: z-design

### F4 [medium] An edit to app-live.node.js weakened the withParts case, and the three edits are recorded nowhere but the log
Where: z-nile/tests/tooling/app-live.node.js:637-638 (withParts), :735 and :799 (the Tab trap cases)
Evidence: the withParts case used to require that the part the painter did not place is the body's last child ("appended after what it wrote"); it now finds the slot anywhere among the children. With withParts changed to `insertAdjacentHTML("afterbegin", …)` (the slots before the painter's own content), the edited file exits 0 and the origin/main file fails with "FAIL withParts: a part the painter did not place gets its slot, appended after what it wrote". The two Tab trap edits are sound: the note textarea is now the popover's last stop, the old selector picked the CLI select, and a trap that skipped textareas still fails the edited case. None of the three is a guess in guesses.md; the Verification log mentions them. The design's E2 ran app-live on a prototype whose live.js was not f0578's (f0580.md:339), so it could not see these three failures.
Critique: the tempting fix is to restore "last child", which is now false because stats.explorer's slot is appended after stats.extra's.
Consequences: the case should pin what it says, order after the painter's root, without depending on how many parts a view has (R24's membership rule).
Recommendation: assert the stats.extra slot's index among `#pg-body`'s children is greater than the index of the painter's root (`.st-root`), keep the identity check, and record the edit of an existing tooling test with `./zn guess f0580` (why, and that the Tab trap edits follow the note's place).
Erred: zz-execute
Upstream: z-design

### F5 [medium] mutants.md has no rows for nine rules and cites no run
Where: .trackers/z-nile/issues/active/f0580/mutants.md
Evidence: the Design names R1 to R24 (f0580.md:256-279); mutants.md has rows for R1, R2, R3, R5, R7, R9, R10, R12, R14 to R20 and none for R4, R6, R8, R11, R13, R21, R22, R23 or R24. R14 and R20 repeat other rows' mutants (Release claim does nothing; no Coverage list). Its rows are E3's prep variants re-run, and the file names no script or command and quotes no output, so a reader cannot rerun them. Running mutants on a copy of the built page, not the layer, is right; the gap is coverage: F2's survivors are plausible mutants of R5, R8, R11, R12 and R13 that nobody listed.
Critique: the tempting fix is to add a row per rule pointing at the AC that names it; several of those rows would be "survived".
Consequences: a survived row either gets a case where the gate runs it (F2) or says why it is left to review.
Recommendation: one row per rule R1 to R24 with a mutant that changes that rule's own behaviour, the bounded command that ran it (`./zn run --time … -- node <script> …`) and its result; include F2's survivors with their new cases; for R21 to R23 name the gate tool rule or the live variant that kills them.
Erred: zz-execute
Upstream: none

### F6 [low] The Talk note comes after the button that hands it over
Where: z-nile/app/index.html:3166 (`$w.sink("#pop").innerHTML + noteHtml()`)
Evidence: the note textarea is appended after the popover's whole content, so in the DOM and in tab order it follows Copy, Open in terminal and the CLI select (the old Tab trap case's last stop was that select; the textarea is now after it). A keyboard user reaches "Open in terminal", which hands the note over, before the note.
Recommendation: put the note before the hand-over controls (after the context), and keep the Tab trap cases on the popover's real first and last stops.
Erred: zz-execute
Upstream: none

### F7 [low] The one-key shortcut reuses `data-key`, which the stats block already uses for another meaning
Where: z-nile/app/index.html:2711 (stat range buttons carry `data-key="<stat key>"`), :4349 (the shortcut clicks `[data-key="<letter>"]`)
Evidence: today every stat key is several characters ("landed-today", …), so nothing collides; a stat whose key is one lower-case letter would make that letter click its range button on the stat page.
Recommendation: give the shortcut its own attribute (`data-shortcut`), so the two meanings cannot meet.
Erred: z-design
Upstream: none

### F8 [low] The explorer's chart tells first pass from rework by colour alone
Where: z-nile/app/index.html:4008-4011 (chart), :948-949 (`.pl-b.fp`, `.pl-b.rw`)
Evidence: in Brave the bars are green and orange with no legend or label naming the two parts; the design's Usability says states are words as well as colours (f0580.md:300).
Recommendation: a two-item legend ("First pass", "Rework") beside the chart, or each bar's `aria-label` and a visible key.
Erred: zz-execute
Upstream: none

## Code checks
- Correctness: the fourteen blocks, the three enrichments, `also`, the provisional chip, Coverage's list and the workers painter behave as the Design says in the harness and in Brave; F1 and F3 are the wrong results found.
- Sequestration: pass (only the generated watch.txt).
- Weak tests: F2 and F4. AC8 pins "one row per model" at 3, which is the mock's own made-up list, not a registry total; the registry tests pin membership (R24).
- Design adherence: G15 (paintBody instead of three withParts calls) is recorded and holds: no doubled slot, parts survive, focus kept. Unrecorded: the `blob:` picture URL (F2), the triage unknown-id wording ("There is no ticket <id> to triage: a ticket id is f, d or c and four digits." for the design's "…to triage in this mockup."), and the app-live edits (F4).
- Architecture rules: the blocks are pure (no DOM, clock, random or fetch in any added line; the gate tool's isolated, kit-state and unmarked rules pass); the shell stays the only DOM adapter; the stats numbers are an FNV hash of the selectors.
- Performance: workers.queue's tick builds the Next up HTML twice per tick for a comparison; small and mock-only.
- Repository safety: the diff adds no script that writes; app-live.node.js reads only. My probes and wrong builds ran on copies outside the repository.
- Everything in the first round: done above.
- Lessons: F2 repeats zz-test/guard-needs-its-own-case.
- Ruling line: the diff adds none.
- Bounded commands: the diff starts no process. mutants.md does not say its runs went through `./zn run` (F5).
- Overrides: `Overrides: none` holds; the diff changes no promoted acceptance spec (app-live.node.js is a tooling test, F4).
- Mutants: F5.
- Code simplification: nothing to cut; `noTicket` and the paintBody filter are the smallest form.

## The design nobody reviewed
f0580 is `risk: normal` with no design review. Judged with design mode's checks: the scope matches the capture (owner action, explainer, rulings, queue, stats explorer, talk, attachment and passkey surfaces, inside existing views), every Solution outcome has a rule and a Checked criterion, and the open owner disagreements are listed. The holes are the ones above: the Checked proxy for a real drop does not check the two calls that make a browser drop work (F1, F2), the edge cases the design names for keys (composing, menu, contentEditable) have no case (F2), the passkey prompt and drawer are not placed in the layer stack (F3), and E2 ran app-live on a prototype live.js (F4). None needs a higher level.

## Judged criteria (final mode)
- none: the ticket has no Judged criterion.

## Not verified
- OC1 and OC2 by a person. The reviewer's Brave run covered the look in light (theme emulation did not switch the page's own theme; the dark screenshots were taken after its theme button) and the keys of OC2; a real desktop file drop, paste of a copied file and a stray drop were not seen in a real browser.
- The live views over http in a real browser (the daemon was not started).

Verdict: changes
