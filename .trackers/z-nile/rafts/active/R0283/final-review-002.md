# Review 002: R0283 (final mode)
Inputs: branch R0283/1/f0580 at 9ec711305a38a4cd6588b137ac2dcb6910d442c3 (the re-squashed layer), `git diff origin/main...HEAD` (merge base 8b3ad0943), `git diff 12dc6ec86 9ec711305` (what changed since round 1), final-review-001.md, final-refute-001.md, guesses.md G16 to G19, mutants.md, experiments/mutants.mjs, check.sh and acceptance/.

Reviewer: claude-opus-5-5 (`./zn model final-review --for R0283`; the builder's model is a guess there, so same-model is not reported). Round 2 of 2: it checks the answers and raises only defects in the lines they changed.

## What I ran
- `./zn check f0580`: 16/16 criteria passed.
- `z-nile/check.sh --affected`: GATE PASSED, exit 0. The app page stage runs app-surfaces, app-live, app-links and app-md (z-nile/check.sh:126-134); app-live and app-links print nothing when they pass.
- By hand: `app-live.node.js z-nile/app` exit 0, `app-links.node.js` exit 0, `app-surfaces.node.js` `ok`.
- `./zn run --time 900 -- node .trackers/z-nile/issues/active/f0580/experiments/mutants.mjs "$PWD"`: `unmutated: surfaces AC1 exit 0, app-live exit 0`, then 24 rows R1 to R24, each `killed` with the first failing assertion mutants.md quotes, and `all killed`. Its copies are under `.cache/f0580-mut-*` and are removed after; none was left.
- My own wrong builds (24, on copies outside the repository), each run against approvals, views and surfaces test files and against app-live.node.js: 21 killed and 2 survived (F1, F2). The 24th made no change and passed, as it should. Every round 1 survivor is now killed by an app-live case: stray file dragover, stray file drop, dragover and drop on the area, every drag treated as files, GIF refused, any picture URL accepted, keys while composing, with the menu open, in a contentEditable, keys behind the passkey prompt, the Talk note not reset, the note after the hand-over row. The same goes for the round 2 mechanics: no `data-escape` on either prompt, no `data-focus-in` on either, focus never given back, the legend removed, withParts prepending its slots.
- f0579's promoted node tests (`z-nile/tests/acceptance/f0579/flow.test.mjs`, `views.test.mjs`, `colours.test.mjs`) on a copy of origin/main's page and on this branch's: the same 15 pass, 2 fail on both. AC16 and AC17 fail in a copy outside the checkout because the tool path and merge base are not there. Flow's AC7 (a card dragged onto a card makes a raft and onto a raft folds in) passes on both, so the new drag listeners did not regress f0579's card drag in the harness.
- Harness probes (`./zn run --time 120`) of the inline prompts' focus, in F1.
- `./zn trace R0283 --check`: `ok: R0283` after refreshing trace.md for 9ec711305.

## Answers checked
- 001 F1 (fixed): accepted. A drag whose `types` hold "Files" is prevented on `dragover` (`dropEffect = "none"`) and on `drop` everywhere outside `[data-files]` (z-nile/app/index.html:4402-4410; paste at :4411). A text drag is left alone. Both branches step aside while f0579's card drag is under way. Each branch has its own case (app-live.node.js:645-664), and removing either one fails it.
- 001 F2 (fixed): accepted, with one vacuous case (F2 below). The `blob:` URL is gone (index.html:4074), and an `https:` and a `blob:` picture are both refused by a case.
- 001 F3 (fixed): accepted for the single prompt. While a passkey prompt is open the shortcut does nothing (index.html:4359; the mutant without it is killed). Escape cancels it, the act it declares in `data-escape`. Focus moves to Touch the key and comes back to Try again. The drawer declares `rw-cancel`, takes focus into its note and gives it back to Send back. Tab is not trapped: from Touch the key it walks on into the page behind. With the shortcut dead and the prompt inline (not a modal dialog any more), that does not matter for a mock. The refutation of a `{ modal }` holds: AC5 clicks `pk-cancel` and `pk-touch` inside the in-page mark (approvals.test.mjs:231-238), so the prompt's controls must stay in it. The mechanics fail when both prompts are open, and after a signature (F1 below).
- 001 F4 (fixed): accepted. The withParts case again asserts that the slot comes after `.st-root` (app-live.node.js:638), and the `afterbegin` build now fails it. The Tab trap cases are back to their original selector, which is right now that the note comes before the hand-over row.
- 001 F5 (fixed): accepted. Each of the 24 rows changes its own rule. The runner reproduced each recorded result, with the bounded command named.
- 001 F6 (fixed): accepted. The note is inserted before `<div class="prow">` (index.html:3170), and the order case fails when that is undone.
- 001 F7 (refuted): accepted. AC3 selects the controls by `[data-key="<k>"]` inside the mark (approvals.test.mjs:136), so renaming the attribute turns a sequestered spec red. Today no stat key is one letter, and G18 puts the choice to the owner.
- 001 F8 (fixed): accepted. The legend uses tokens of both themes, AC13 passes, and a case fails without the legend.
- G16 to G19 say what deviates, truthfully, with one overstatement: G17's "Escape and focus behave as a dialog's do" does not hold with both prompts open or after a signature (F1). G19 also covers the `blob:` removal. The triage unknown-id words now match the design, so that change needs no guess.

### F1 [medium] Focus is lost when both inline prompts are open, and after a passkey signature
Where: z-nile/app/index.html:4287-4297 (`focusIn`, `focusBackOf`, `actOn`)
Evidence: `actOn` records only whether any `[data-focus-in]` is on screen (`hadIn`) and the first `[data-focus-back]`. In the harness on #/approvals:
- Open the drawer (focus goes to its note), then click Approve with passkey: the prompt opens and focus is `body`, because `hadIn` was already true from the drawer.
- With both open, Cancel the passkey: focus is `body`. `now` is still the drawer's note, so no focus is given back, and the pressed Cancel is gone.
- With both open and focus on the page, Escape closes the drawer (the first `data-escape`) and focus is `body`.
- Passkey open, then pick another option on a guess card: the drawer opens and focus stays on the option. Cancel the drawer: focus is `body`.
- Touch the key: the prompt becomes "Signed" and focus is `body`, because its `data-focus-back` target, Try again, exists only in the cancelled state.

A wrong build that drops `!hadIn` (focus the first prompt after every act) passes every test. That build moves focus out of a field into the drawer's note whenever another act runs while the drawer is open, and nothing pins against it.
Critique: the tempting fix is to make `hadIn` a count. That still gives focus back to the wrong prompt, because `focusBackOf` reads the first prompt on screen.
Consequences: focus must follow each prompt by its own mark: which prompts appeared and which went, and the back target of the one that went. A prompt that goes with no back target left (signed) needs a place to put focus.
Recommendation: before the redraw, record the set of marks holding a `[data-focus-in]` and each one's `data-focus-back`. After it, focus the `[data-focus-in]` of a mark that newly has one; for a mark that lost its prompt, focus its own back target (looked up in that mark), else the mark's status (`role="status"` with `tabindex="-1"`). Add app-live cases:
- drawer open, then passkey: focus on `pk-touch`;
- Cancel the passkey with the drawer open: focus on `pk-start`;
- Escape with both open closes one prompt, and focus lands on that prompt's back target;
- after Touch, focus is on the signed status;
- typing in the questions field with the drawer open keeps focus there (kills the `!hadIn` mutant).
Erred: zz-execute
Upstream: zz-review

### F2 [low] The "ruled: a g that is not G<n> is ignored" case cannot fail
Where: z-nile/tests/tooling/app-live.node.js:708-709
Evidence: the case tells `ruled` with `g: "bogus"` and checks that approvals.actions' text lacks "bogus". The actions strip only prints `ruled[tid + "G<n>"]`, so a stored "bogus" key is never shown. Both wrong builds that drop the `/^G\d+$/` guard pass every test: in approvals.actions (index.html:2980) and in approvals.guesses (index.html:3667). The guesses one then shows "Last ruling: d0331 bogus approved", which the case does not read.
Recommendation: assert on approvals.guesses: no `[data-last-ruling]` names "bogus" and no card state changes. Either drop the actions guard (nothing shows the value) or pin it through its strip.
Erred: zz-execute
Upstream: none

### F3 [low] The shell's shortcut listener now knows the passkey block's markup
Where: z-nile/app/index.html:4359 (`allMarks().some(k => $('[data-pk="prompt"]', k))`)
Evidence: the design says neither shell listener knows a view (f0580.md:291), and a part's owner deletes its block when the part goes live. This line names one block's own attribute and state, and it would stay behind when f0567 replaces the block.
Recommendation: a generic attribute on a prompt's root that switches the keys off (for example `data-keys-off`), read by the shell the way it reads `data-escape` and `data-focus-in`. Keep the passkey case in app-live.
Erred: zz-execute
Upstream: none

### F4 [low] Round 1 said wrongly that app-live and app-links ran nowhere in the gate
Where: final-review-001.md, "What I ran"
Evidence: z-nile/check.sh:126-134 runs app-surfaces, app-live, app-links and app-md in the "app page (node)" stage, which the Luau suspension does not touch. Those tools print nothing when they pass, and round 1 read that silence as not run. F2 in round 1 still stands, since its point was that the cases were missing; its "or give app-live.node.js a gate stage of its own" was needless.
Recommendation: none for the author.
Erred: zz-review
Upstream: none

## Code checks
- Correctness: the answers work as claimed for one prompt, and for file drags, picture types, triage, saved views, the Talk note and the legend. F1 is the defect in the new focus lines.
- Sequestration: the name-status diff still lists only `A .trackers/z-nile/issues/active/f0580/acceptance/watch.txt` (generated by `./zn finish`).
- Weak tests: F2. The other new cases each fail under their own wrong build.
- Design adherence: deviations are recorded (G15 to G19).
- Architecture rules: the blocks stay pure, and the gate tool passes. F3 notes the shell coupling.
- Performance: `actOn` now scans every mark twice per act for `[data-focus-in]` and `[data-focus-back]`. That is a few dozen elements per click and negligible.
- Repository safety: experiments/mutants.mjs writes only under `<root>/.cache/f0580-mut-*` and removes it. It runs no git command and only reads the real page and live.js. It took its root from the argument I gave it.
- Lessons: nothing in the changes repeats a lesson.
- Ruling line: the diff adds none.
- Bounded commands: mutants.md names its `./zn run --time 900` command. The diff starts no process.
- Overrides: `Overrides: none` holds; app-live.node.js is a tooling test.
- Mutants: mutants.md now has R1 to R24, each reproduced. F2's vacuous case is the one gap left.
- Code simplification: nothing to cut.

## The design nobody reviewed
Unchanged from round 1. No `Level:` raise.

## Judged criteria (final mode)
- none: the ticket has no Judged criterion.

## Not verified
- OC1 and OC2 by a person. No real desktop file drop, paste or stray drop was tried in a browser this round. The drag handling is checked in the harness only.
- The live views over http in a real browser (no daemon started).

## Open to the human
- final-review-002 F1 [medium]: focus is lost when the send-back drawer and the passkey prompt are open together, and after a passkey signature. This is the last round; the fix and its cases are in F1.

Verdict: changes
