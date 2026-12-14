# Review 001: R0259 (final mode)
Inputs: branch head 193b55fde (layer commit 0a742e505, base c030a228f); `git diff origin/main...HEAD`; c0200.md, guesses.md, check.sh, acceptance specs, experiments, design reviews 001 and 002; `./zn capture c0200`; origin/main at 7e748a940.

### F1 [high] The stack turns c0164's promoted spec red, and no override names it
Where: pickman/tests/acceptance/c0164/walls.spec.luau:18 and :35; caused by pickman/tests/acceptance/f0126/views.spec.luau:27 and :59; missing from the `Overrides:` list at .trackers/pickman/issues/active/c0200/c0200.md:169
Evidence: `lune run tests/run -- tests/acceptance/c0164/walls.spec.luau` from `pickman/` on this branch: 2 passed, 1 failed. `views.spec is exactly f0126's with c0164's case added` expected `9c01130d52c05cbbb794057cda30ab7df35abb9c213acdc5e50f5c4c8beea04b`, got `1d86569120dd8c67e398c256736534ba9e87ef9ca8bbae81680ebdfaab094dcd`. At the base commit c030a228f the same spec is 3 passed. All of pickman's specs on the branch merged with today's origin/main: 2154 passed, 1 failed, this one. c0164 pins f0126's views.spec whole by digest, and c0200 removes two `Travel` lines from that file.
Every check the author ran is green all the same. `z-nile/affected` on the views spec lists only that spec and c0049's spec-isolation, because c0164's `watch.txt` names only `t.luau` and `tiers.luau`. c0200's `check.sh` does not run c0164 either. The raft's `check.sh` runs the gate with `--affected`, so it would pass, and main would go red at its next full run.
Critique: a promoted spec that this diff breaks and that no line names is an unnamed override. The design found its dependents by grepping for `Travel` and `Shared/Logic`; c0164 contains neither, it names the edited spec by path. `grep -rlF tests/acceptance/f0126/views.spec.luau pickman/tests/acceptance` finds it. The tempting fix is to put the `Travel` lines back in views.spec, but `@logic/Travel` no longer exists, so the file would not load, and c0200's own narrowed.spec pins the new text.
Consequences: the digest in c0164 must move, so a 16th promoted spec is edited. c0200's sequestered narrowed.spec and check.sh cover 15 files and must not be edited, so neither protects the 16th; the reviewed digest below does that for this raft. The `Overrides:` list is in `## Regression guard`, which is not one of the approved contract's sections (`contract.HEADS`), so naming the spec there does not void the approval. The sentences that say "15" inside `## Design` and AC4 are in the contract and stay as they are. No product decision is needed.
Recommendation: in walls.spec.luau change only the `SHA` constant, to `1d86569120dd8c67e398c256736534ba9e87ef9ca8bbae81680ebdfaab094dcd`, the digest c0200's narrowed.spec already pins for views.spec. Leave `WALLS_SHA` and the three cases alone. The whole edited walls.spec must then have the digest `596442d811581032ccfbf27e3b0fae5aec8e8b9955fe70eafb23276073c4f5a6` (SHA-256, LF, item ids masked, the same rule as narrowed.spec's `exact`), git blob `dece50d9c3aa654edece2fa56f9211f53e82854c`. Add it to the `Overrides:` list as the 16th spec with its reason, and correct the Verification log's "No deviation from the Design". Run walls.spec by name and then all of pickman's specs (`lune run tests/run` from `pickman/`, about 10 s), since the affected gate does not select it. I made this one-line edit in a scratch clone merged with origin/main: 2155 passed, 0 failed, 316 spec files.
Erred: z-design
Upstream: zz-review

### F2 [low] fakeengine still serves the deleted Travel path when a spec overrides Travel
Where: pickman/tests/lib/fakeengine.luau:92 and :99-102
Evidence: the override check accepts a name from either table, but each path lookup reads `overrides[name]` before asking which table the name belongs to. In a scratch clone, `fake.server(lobby, {}, { Travel = spy })` returned the spy for `@game/ReplicatedStorage/Shared/Logic/Travel`, and `{ Session = spy }` returned the spy for `@game/ReplicatedStorage/Arcade/Logic/Session`, a module that does not exist.
Critique: c0200's design section 5 says the shared path is matched against `LOGIC` only, so that the deleted path fails loudly. That holds only without an override. Nothing is wrong today: the one caller that overrides passes `Session` and loads a real source (f0065's sessions.spec), and place.spec resolves every adapter's require in the built places. The tempting fix, dropping the arcade overrides, would stop a later spec from spying on Travel.
Consequences: none for existing callers; `Session` is in `LOGIC` and is asked for by its shared path.
Recommendation: use an override only when the path's own table holds the name, for example `name and LOGIC[name] ~= nil and (overrides and overrides[name] or LOGIC[name])`, and the same with `ARCADE`. If it is fixed, add a non-sequestered case with the two probes above, each expecting the "no module for require" error.
Erred: pickman-test
Upstream: z-design

## Code checks
- Correctness: apart from F1, sound. The deleted `Logic/Travel` is byte for byte arcade's. `Lobby.TravelPhase` has the same three values as `Travel.Phase`, and the type check passes. No runtime line of Lobby, Flow or the four adapters changed other than the require path. Runs on the branch: `./zn check c0200` 5/5; `z-nile/check.sh --affected` passed (pickman 1890 passed, z-nile 5 passed), which does not include F1's spec. The branch merges into origin/main without a conflict, and main has not changed `pickman/` or `arcade/` since the base.
- Sequestration: the only entry is the added `acceptance/watch.txt`, the file `./zn finish` generates (lesson zz-review/finish-watch-is-generated). Its seven paths are this layer's changed sources that still exist. No spec or `check.sh` changed.
- Weak tests: none beyond F1 and F2. The specs load the real sources from the built places and have negative cases. `Continues` is not driven by adapters.spec, but c0202's arrival and offer specs and decline-during-revive.spec run its real source on arcade's Travel.
- Design adherence: the tree equals `experiments/prototype.patch` (it reverse-applies cleanly), and every design section is in the diff. The unrecorded gap is F1.
- Architecture rules: Logic requires nothing outside its home, the two Travel edges and the feature row are gone from `architecture.md`, the adapters stay thin and the server keeps its authority.
- Performance: no per-frame, tick or replication change; one duplicate module fewer in each place.
- Repository safety: no guard, hook, fence or script is touched, and nothing in the diff runs a command. `experiments/mutants.py` was reviewed in prep, is unchanged here and works in a temporary clone.
- Everything in the first round: the whole diff was judged, the watch-file edits included; those only drop deleted paths or list this layer's sources.
- Lessons: c0200's harvest entries reuse existing lessons and add no lesson file.
- ruling line: the diff adds no `shipped:` line and no ruling.
- Bounded commands: the diff starts no process. My probes and mutants ran through `./zn run`; plain spec runs used the spec runner.
- Overrides: the 15 promoted specs the diff edits are exactly the 15 named. F1 is the one it breaks without naming.
- Mutants: c0200 carries a Rules and mutants table, not `mutants.md`. E3 records that M03 to M08 were not rerun on the final prototype, so I ran all eight in a scratch clone of the finished stack. All eight were killed on assertions by the specs their rows name. M02 was also killed for each of the other three adapters.

## Design
c0200 has a passing design review (002), so no design is judged afresh here and no level is raised. Both design rounds missed F1's dependent.

## Trace
`trace.md` is filled and `./zn trace R0259 --check` prints `ok: R0259`. P3 is a lead-in line and AC6 and AC7 are the "None" lines under Judged and Observed; their cells say so. AC4's cell points at F1.

## Note, not a finding
`arcade/architecture.md:80` says "Until c0200 switches pickman and deletes its copy, a change to either copy is made to both." Once this lands, that condition has been met. The file belongs to another project and changes only by design, so the next arcade change to that section can drop the sentence. No ticket is needed.

## Judged criteria (final mode)
None: c0200 has no Judged criterion.

Verdict: changes
