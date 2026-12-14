# Review 001: R0203 (final mode)
Inputs: `git diff origin/main...HEAD` at 61b8e45a4 (`origin/main` 7e748a940, layer commit 7428a26e9); R0203.md, f0396.md, guesses.md, approval.md, design-review-001/002, harvest.md, check.sh, the four acceptance specs, the unit spec, `pickman/src/server/Bests.luau`, `pickman/src/lobby/server/Bests.luau`, `pickman/src/shared/Logic/Best/init.luau`, and f0207 as merged from main.

The product code is right: I found no wrong behaviour in it. The two findings that block are a sequestered spec edited during the build, which voids the owner's approval, and adapter behaviour the Design promises that no spec guards.

### F1 [high] A sequestered acceptance spec was edited during execution, so the owner's approval of f0396 no longer holds
Where: .trackers/portal/issues/active/f0396/acceptance/place.spec.luau:161 and :171; .trackers/portal/issues/active/f0396/guesses.md (G5)
Evidence: the sequestration diff (`git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/acceptance/**'`) lists `M .trackers/portal/issues/active/f0396/acceptance/place.spec.luau`. The change came in 7428a26e9 and replaces `.tracker/architecture.md` with `architecture.md` in two assertions. `approval.md` records `place.spec.luau=d8943f39...`, which is the file on `origin/main`; the branch's file hashes to `46b298eb...`. `./zn approve f0396 --check` exits 1 with "f0396's contract changed since approval: guesses, place.spec.luau. Run ./zn approve f0396 again."
Critique: the edit itself is correct. c0489 retired `portal/.tracker/`, the folder does not exist, f0205, f0206 and f0208 already name `portal/architecture.md`, and the unedited spec can't pass. But zz-execute says these files are immutable during execution and that the answer is to stop and escalate. Recording G5 as a build guess is not that escalation: the spec is what the owner approved as proof of the work. The tempting fix is to treat G5 as settled because AC4 is green, or to revert the edit, which only brings the AC4 failure back.
Consequences: a new approval covers the design, `check.sh`, the guesses and all four specs as they stand, so any later change to one of them voids it again. It should be the last step before `done`, after F2 is closed.
Recommendation: escalate to the user: show the two-line diff and G5, with these options. (a) The owner runs `./zn approve f0396` on the files as they are: one command, full scope kept, and my recommendation. (b) `./zn stop R0203`, correct the spec in prep, approve and ready again: the same two lines by the regular route, at the cost of a second prep, build and review. No more edits to `check.sh` or `acceptance/` in either case during execution.
Erred: zz-execute
Upstream: none

### F2 [medium] Adapter behaviour the Design promises has no spec: eight faults pass every f0396 and f0208 spec
Where: portal/src/server/PickmanBests.luau:25-58 and :67-69; portal/src/client/LevelPicker.luau:40-50 and :92-93; .trackers/portal/issues/active/f0396/acceptance/server.spec.luau:39 (`getFails` and `updateFails` are declared and no case sets them)
Evidence: I applied 13 single faults, one at a time, in a throwaway clone and ran the four acceptance specs, the StartLevel unit spec and f0208's server and client specs (baseline: 111 passed, 0 failed). These eight survived, each with all seven files green:
- `PickmanBests.start` without its `Players:GetPlayers()` loop. A player already in the server when `Main.server` runs never gets the attribute, so they never see the picker.
- `show` without the `pcall` around `GetAsync`.
- `show` without the `player.Parent ~= nil` check.
- `within` calling `fn()` without `pcall`. A failed `UpdateAsync` then never wakes the caller, and the play waits the full 5 seconds.
- `within` without its wake on completion. Every Pickman play whose write yields then waits the full 5 seconds, although the Design says "waking immediately on completion".
- `LevelUp` drawn at `slots.down`, so the two arrows sit on top of each other.
- The arrows' `Size` never set.
- `LevelDown` showing `▶`.
Four others were killed on assertions: no `current()` check after `choose`, arrows shown while solo is hidden, solo keeping its full width, and the attribute change not heard. The thirteenth is F3's.
Critique: the Rules and mutants table marks the join rule "(skipping left players / failed reads)" as `run`, but its mutant M08 only replaces the decoded value, so neither bracketed part was ever tested. AC3's `◀ | PLAY LEVEL n | ▶` is checked as pure slot numbers, while the arrows the client draws are checked only for visibility, `Active`, and `LevelDown`'s Y under a note. The tempting fix is to add cases to `acceptance/server.spec.luau`, which is sequestered (F1).
Consequences: the new cases need an adapter's real source on a stub engine, and a unit spec may load no helper but `@tests/lib/t`, so they can't go in `tests/unit/StartLevel/`. The place tier may load `@tests/lib/place`. The new spec needs its watch file, which `./zn finish` writes. No product code, guess or user decision changes.
Recommendation: add `portal/tests/place/start-level-adapters.spec.luau`, running the built place's `PickmanBests` and `LevelPicker` sources on a stub engine, with these cases. (1) A player present before `start()` gets the attribute. (2) A `GetAsync` that raises leaves the attribute nil and no uncaught error. (3) A player who leaves while `GetAsync` is held gets no attribute. (4) An `UpdateAsync` that raises lets `choose` return at once, with no timer advanced. (5) An `UpdateAsync` held and then released at 1 second lets `choose` return at 1 second, not 5. (6) With best 4, `LevelDown` reads `◀` and `LevelUp` reads `▶`, and each one's `Position` and `Size` equal `StartLevel.slots(noted).down` and `.up`, with and without a note. Re-run the eight faults above against it and quote the output: each must fail on an assertion.
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-test
Upstream: z-design

### F3 [low] The notify at the end of `LevelPicker.start` can never change anything
Where: portal/src/client/LevelPicker.luau:132-134
Evidence: `Main.client` calls `PlayButtons.start()` and then `LevelPicker.start()` with no yield between them (`PlayButtons.start` does its `WaitForChild` calls inside `task.spawn`). `PlayButtons.start` has just run `draw()`, which reads the attribute directly through `LevelPicker.level` and calls `LevelPicker.sync`. The `render()` on line 131 then draws the new arrows. Removing the block leaves all 111 cases green.
Critique: a reader takes it for a rule about an attribute that arrives early, which is already handled by `best()` reading the attribute each time.
Consequences: none
Recommendation: delete the three lines and keep the `render()` above them.
Erred: none
Upstream: none

## Code checks
- **Correctness**: `./zn check f0396` passed 5/5, `z-nile/check.sh --affected` ended `GATE PASSED (affected)`, and `./zn promote-check R0203` ended `promote-check OK`, all run by me on 61b8e45a4. By reading: `decode`, `valid`, `choose`, `picker` and `step` give the same answers as Pickman's `Best` for every input their callers pass, and the game place's `Best.claim` accepts the record the portal writes. `slot.level` survives the wallet read and the purchase. `proceed` sets `going` before `choose` yields, so a second press or grant does nothing, and the flight is checked again before the teleport. The 5 second wait ends before `Travel` is asked, so it doesn't use up Travel's 60 seconds. `Receipts` spawns its `granted` handler, so the wait doesn't hold up `ProcessReceipt`.
- **Sequestration**: fails, F1. The added `acceptance/watch.txt` is the watch map `./zn finish` writes.
- **Weak tests**: F2. The unit spec mostly repeats the acceptance cases, which is harmless.
- **Design adherence**: the code matches the Design. G5 is the only recorded deviation (F1).
- **Architecture rules**: `StartLevel` is a leaf with no requires, both adapters are thin, no client module requires a server module, and the server validates against the stored best inside `UpdateAsync`.
- **Performance**: no per-frame work, one `GetAsync` per join, one `UpdateAsync` per Pickman play.
- **Repository safety**: nothing in the diff writes outside a fixture or touches a guard.
- **Everything in the first round**: the whole diff was read, including its meeting with f0207, which came in with the merge of main after the layer was finished. f0207 changes `Card`, `CarouselView` and `Cards`, leaves the `Buttons` region alone, and its specs pass with this layer.
- **Lessons**: `harvest.md` files both design findings under existing lessons and adds no new lesson file.
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, …)` line.
- **Bounded commands**: the diff starts no process, and the design's mutation run is recorded under `./zn run --time 240`. My own mutation run used `./zn run --time 900`.
- **Regressions and the Overrides check**: the diff changes no promoted spec, so `Overrides: none` is right.
- **Mutants**: the ticket carries the older Rules and mutants table rather than `mutants.md`, and design-review-002 audited it. Its gap is F2.
- **Comprehension goldfish**: every captured outcome has code and a criterion, and c0188 names f0396 in its `depends_on`. `./zn trace R0203 --check` passes on the filled table.
- **Evidence verification**: the 2026-12-11 log line (place spec 6/6, finish 5/5) agrees with my runs. OC1, the Studio check, has not been run by a person, and the trace says so.
- **Code simplification**: F3. `PickmanBests.within` repeats `Plays.within`. Leave it: moving it to a shared module would give `Plays` a require that f0208's promoted server spec answers with an inert stand-in.

## Judged criteria (final mode)
None: f0396 has no Judged criterion.

Verdict: changes
