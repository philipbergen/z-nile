# Review 001: R0284 (final mode)
Inputs: `git diff origin/main...HEAD` at b8e111b22 (code 7bd7f0560, base 889a5d758), f0588.md, check.sh, acceptance/, guesses.md, mutants.md, trace.md, R0284.md

What I ran, in this worktree:
- `./zn check f0588`: 11/11 PASS, exit 0.
- `z-nile/check.sh --affected`: GATE PASSED (affected), exit 0; 52 passed, 0 failed in 7 spec files, 276 of 283 skipped (z-nile Luau specs are suspended in settings.toml).
- `./zn trace R0284 --check`: `ok: R0284`, exit 0, after I filled the table.
- Reviewer's probes over the ticket's own page harness and facts (`.cache/rev284/`, through `./zn run`), ten spot mutants, and headless screenshots of `#/approvals` with the acceptance facts: dark at 1400 px, light at 1150 px and 900 px.

### F1 [high] On the engine's real facts a tributary splits into two cards, so the chain, the break and the order are wrong
Where: z-nile/app/live.js:989 (`chain`: `keyOf(project, id)`, and the `a.project` filter); z-nile/engine/approvewalk.luau:456 and :671; f0588.md "What the daemon serves today"; acceptance/facts.mjs
Evidence: the approval facts' `project` is the tracker root (`project = root`, `project = i.item.root`), while the theme facts' is the registry name (`project = p.name`, themewrite.luau:25). The files on this machine say the same: `.cache/live/approvals.json` has `.trackers/z-nile`, `.cache/live/themes.json` has `z-nile`. `chain` keys a section by project and id, so the two never meet. I rendered the acceptance facts with only the approval facts' `project` set to `.trackers/z-nile`, as the engine writes it. The page then draws two alpha cards: `[.trackers/z-nile] alpha | c0010 c0011 c0012 c0017 c0050 c0018, c0015 and c0016 below` and `[z-nile] alpha | R0020 c0019`. c0015 reads "after R0020 in alpha" inside alpha, instead of a line. The quiet line says nothing waits in beta while a beta card with two waiting tickets is on the page. Themes > alpha, which passes `z-nile`, shows only R0020 and c0019 and none of the eight tickets that wait. The acceptance facts use `z-nile` in both files, so all 11 checks pass.
Critique: this is the ticket's main outcome (one chain per tributary, the break inside it, the lines through it), and it fails for every tributary that has both a waiting ticket and work on its way. The tempting fix is to drop the project from the key. That merges same-named tributaries of two projects (`unsorted` exists in every project) and no test would notice: both mutants that ignore the project survive (F4).
Consequences: fixing the producer alone is not enough. `approvewalk.refreshAll` keeps the old file when the waiting ids and hashes are unchanged (`samePairs`), so a file already written with the root stays. The daemon accepts versions 1 and 2 only, so a version bump needs the daemon too. The same mismatch already makes `scoped` drop waiting tickets from the walk when a theme filter is on (that part is on main), and a producer fix repairs it as well.
Recommendation: make the approval facts carry the registry's project name at both places in approvewalk.luau, and make `refreshAll` rewrite the file when a theme's `project` differs from what it would write now, so no version change is needed. Keep the project in the section key and in the filter. Record the decision and the added touched module with `./zn guess`. Do not edit the sequestered facts; add tooling cases: (1) the project that approvewalk writes equals the one themewrite writes for the same tracker; (2) an old file with the root and unchanged hashes is rewritten; (3) the page, given both files as the engine writes them, draws one alpha with its lines and break; (4) two projects that each have an `unsorted` stay two sections; (5) the filter from Themes shows the waiting rows.
Lesson: zz-test/grammar-cases-from-real-producers
Erred: z-design
Upstream: none

### F2 [high] Clicking a ticket in the list can open another ticket's walk
Where: z-nile/app/live.js:1754 (`paintApprovals`, the list branch returns before `syncWalkRoute`) and `syncWalkRoute` (`AP.appliedHash === key` returns early)
Evidence: three sequences on the page harness with the acceptance facts. (a) Themes > alpha, open c0010, go back to the list, press "Show every theme", open c0010 again: the address becomes `#/approvals/c0018` and the walk shows "c0018 Also alone". (b) Open c0010, go to Themes, press alpha, open c0010 from the list: c0018 again. (c) Open c0010, go back to the list, the facts drop c0010, then Back to `#/approvals/c0010`: the page shows c0015 and rewrites the address, with no "no longer waits for your approval" line. The cause is that `appliedHash` still holds `#/approvals/c0010` from the first visit, so the route is taken as already applied while `AP.idx` was reset or now points at another ticket.
Critique: the walk is where the owner copies the approve and send-back commands, so opening the wrong ticket invites approving the wrong one. Before this change `#/approvals` was itself a walk address that overwrote `appliedHash`; the list branch removed that. The tempting fix is to stop the theme buttons resetting `AP.idx`, which leaves (c) broken.
Consequences: clearing `appliedHash` when the list paints makes every entry to a walk apply its route again. That also clears a theme filter the ticket is outside of, and says so, and shows the "no longer waits" note, which is the existing rule. Stepping with Next and Previous is unaffected, because the walk sets `appliedHash` after each step.
Recommendation: in the list branch of `paintApprovals` set `AP.appliedHash = null` and `AP.note = null`. Add page cases for (a), (b) and (c) that assert the heading and the address, and a mutant row that removes the reset.
Erred: zz-execute
Upstream: z-design

### F3 [high] The holder on a row stays wrong after a claim is made or given back
Where: z-nile/app/live.js `refresh()` and `refreshApprovals()`; R15 in f0588.md
Evidence: the list reads its holders from `LIVE.state`, but a new `/api/state` answer does not repaint it. `refresh()` stores the state and calls `refreshApprovals`, whose three fetches repaint only when their own file changed. On the harness I opened `#/approvals`, then added a claim on c0018 by worker w2 to `/api/state` and ran two refresh rounds: the row still says "holder no worker". It says "grok w2 (review)" only after leaving the view and coming back. A released claim stays on the row in the same way.
Critique: R15 says the holder is the live claims of `/api/state`, and f0588.md says the table's `refresh` can stay as it is because "the list needs the same four answers". It needs the fourth answer to cause a paint, which the walk never did. AC5 reads only the first paint. Repainting on every state answer is the tempting fix: the state is polled every 15 seconds and its `now` and `heard` always differ, so the list would be rebuilt four times a minute for nothing.
Consequences: a repaint needs a comparison of only what the list shows: each claim's unit, raft, worker and activity, and each worker's id and cli. The walk must not be repainted by it, so a message being typed is left alone. The Themes view and the ticket and raft pages have the same gap on main; they are outside this ticket.
Recommendation: keep a signature of the claims and workers beside `LIVE.state`, and when it changes while the list is on screen, paint the list. Add page cases: a claim added, a claim released, and a state answer that differs only in `now` and `heard` (no write to the body). Add a mutant row that removes the repaint.
Erred: z-design
Upstream: none

### F4 [medium] Six plausible mutants of the stated rules survive every test of the app
Where: .trackers/z-nile/issues/active/f0588/mutants.md; z-nile/tests/tooling/app-live.node.js
Evidence: I ran ten mutants against `list.test.mjs`, `app-live.node.js` and `app-links.node.js`. Four were killed. These six exit 0 in all three: the one-second tick no longer rewrites `[data-ldays]` (R12; AC5's tick step only checks for no errors); a tie between tributaries takes the reverse of the facts' order (R8); a claim that names the raft is not matched to its member (R15); a waiting ticket's raft is left out of its holder ids (R15); the section key ignores the project; the theme filter ignores the project (R17). None has a row in mutants.md. Two rows also name a case that is not there: `list.test.mjs :: AC8` is in `units-index.test.mjs`.
Critique: mutants.md says every mutant was killed, which holds only for the mutants listed. The two project mutants are why F1's tempting fix would pass. For R15, the acceptance scenario's claim names both the unit c0050 and the raft R0050, so either match alone is enough.
Consequences: none
Recommendation: add app-live cases for a day that turns over on a tick, two tributaries whose top rows tie, a claim on the raft alone for a waiting member, and two projects with one tributary name. Add their rows to mutants.md and correct the two case names.
Lesson: zz-test/no-vacuous-pass
Erred: zz-execute
Upstream: z-design

### F5 [low] Dead code left by the change
Where: z-nile/app/live.js
Evidence: `chain` has `.filter(s => s.rows.length || true)`, which keeps everything; `gutter(marks, lanesN)` never reads `lanesN` and no caller passes it; `graphOf` returns `rev`, which nothing outside it reads; the `.th-strip` and `.th-st` rules style the "What is coming" card that this change deleted.
Critique: the filter reads as if empty sections were dropped there, when they are dropped further down.
Consequences: none
Recommendation: remove the four.
Erred: zz-execute
Upstream: none

## Code checks
- Correctness: F1, F2, F3. The engine fields, the signature and the daemon's validation read correctly, and AC8 and AC9 pass.
- Sequestration: the diff lists one entry, `A acceptance/watch.txt`. It is the file `./zn finish` generates, and its eight paths are this layer's source files. No `check.sh` or sequestered spec changed.
- Weak tests: F4, and the acceptance facts in F1.
- Design adherence: the code follows R1 to R20 as written except R15 (F3). G14 to G18 record the build's own choices.
- Architecture rules: `chain` and `list` are pure and the painter is thin. The engine adds no read and the daemon stays read-only.
- Performance: the graph is built once per index answer, and a paint is bounded by the waiting rows. No finding.
- Judged criteria: the ticket has none.
- Repository safety: the specs and `check.sh` write only under `.cache`, and no guard is touched.
- Everything in the first round: the whole diff was read.
- Lessons: the raft has no harvest.md yet, so there are no added lessons to judge.
- Ruling line: the diff adds none.
- Bounded commands: nothing in the diff starts an unbounded process, and the log's probes name `./zn run`.
- Overrides: `none`, and the diff changes no promoted spec.
- Mutants: F4.
- Comprehension goldfish: the ask ("one dependency chain" per tributary, on "real data from the daemon") is not met on real facts (F1).
- Evidence verification: my own runs match the log's last entry on the 11 criteria. The earlier log entry's `repo-fence.spec.luau` failure did not recur.
- Code simplification: F5.

The design had no design review. I judged it here: the approach is sound and small, and its gaps are F1 (a fact's shape assumed, not read from its producer) and F3. Both have a bounded fix inside this ticket, so its level stands.

OC1 is the owner's to observe. In the three screenshots the rows, lines, break, chips and wrapping look as the Design says and nothing overlaps or is cut, but they use the acceptance facts, not the real ones (F1). The light theme at 1400 px did not render, dark at 900 px was not taken, and I did not click through in a browser.

## Judged criteria (final mode)
None: the ticket's Judged section is `none`. The trace's AC12 row is that word read as a claim.

Verdict: changes
