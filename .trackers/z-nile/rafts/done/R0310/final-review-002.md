# Review 002: R0310 (final mode)
Inputs: `origin/main` `2781b5bb1` (also the merge-base), branch `R0310/1/c0613` HEAD `18e69a466`, finish commit `351b85c2d` (the `Commit:` of `trace.md`); `final-review-001.md`, `final-refute-001.md`; the change between the head round 1 reviewed (`4a8b54457`) and this one (51 files, +2547/-1743; `origin/main` changed none of them in between); `c0613.md`, `guesses.md` (G5 to G7), `harvest.md`. Reviewer model `claude-fable-5-2` (`./zn model final-review --for R0310`; the builder's model is recorded only as a guess, `claude-opus-5-5`, so same-model is not reported). Round 2 of 3 (risky): this round checks the answers to round 1 and the lines they changed.

## What was run
All on 2026-12-16, in the worktree or in throwaway clones under `$TMPDIR` (removed afterwards). The worktree is unchanged (`git status` empty, HEAD `18e69a466`).

| Check | Result |
|---|---|
| `ZN_PROOF_CACHE=off ./zn check c0613` | 5/5 criteria passed (round 1: 2/5) |
| `ZN_PROOF_CACHE=off z-nile/check.sh --affected` | `GATE PASSED (affected)`, 374.6 s: every static stage, the Go suite, 38 cases in 9 executed spec files (`proof-cache` 9/9, `gate-proof-tracker` 1/1, `runner-children-env` 2/2, `repo-fence` 10/10, `architecture` 2/2, `scanning-loops` 1/1, `c0049/spec-isolation` 5/5, `c0077/cache-paths` 4/4, `d0603/signal-jail` 4/4); the rest SKIP as suspended |
| `ZN_PROOF_CACHE=off ./zn promote-check R0310` | `promote-check OK` |
| `./zn trace R0310 --check` | `ok: R0310` |
| New Go cases, `-v`, under `pickman_signal_jail --require`, with `ZN_PROOF_CACHE=off` outside | `--- PASS` for `TestProofCacheGateInputParity`, `CleanTree`, `VerifyStagedDoneTree`, `ValidateDoneInTree`, `TrackerStages`, `SpecsMissingFromResults` and `TestCheckReusesItemCheckReceipt`; none skipped |
| `tests/tooling/watch-map.spec.luau` (`ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off`) | 16 passed, 0 failed |
| The specs that copy or read `repo-fence.spec.luau`, same switches, at HEAD | **FAIL** `d0605/repo-fence-hooks` 0 passed, 5 failed; **FAIL** `c0122/wording` 3 passed, 1 failed (F1). PASS `c0184/generic` 2/2, `c0184/homes` 5/5, `c0185/library` 7/7, `c0441/real-watches` 3/3, `root-project` 13/13, `gate-engine-guards` 6/6, `light-path` 27/27, `fence-inherited-env` 8/8, `c0120/layout` 8/8, `c0059/adapt` 7/7 (`--slow`) |
| The same two specs at round 1's head `4a8b54457` (throwaway clone) | PASS `d0605/repo-fence-hooks` 5/5, `c0122/wording` 4/4 |
| `c0120/runner-home` at HEAD, at `4a8b54457` and at round 1's merge-base `a1877406e` | FAIL at all three, the same case (`runner-home.spec:150`): older than this raft, a fourth red promoted spec on main the suspension hides (round 1 named three) |
| Probe: the gate key's selection against the committed `results.txt` | 599 selected, 101 "missing", all 101 rows of `z-nile/tests/slow.tsv` (F2) |
| Probe: `light.judgeDiff` on a 3-line change to each fence file | `repo-fence.spec.luau`: "a file that protects the repository and the pipeline"; `tests/lib/fencerules.luau`: 3 lines, no reason (F3) |
| Probe: `graph.requiresOf` on eight one-line sources | three requires that were dynamic before are now neither an edge nor dynamic (F4) |
| Sequestration diff | one line, `A .../c0613/acceptance/watch.txt` (finish's capture); no spec and no `check.sh` edited |

## The answers to final-review-001
- **001 F1 (specs fail under `ZN_PROOF_CACHE=off`)**: accepted. The runner sets both cache switches to `on` in its four child environments, `runner-children-env.spec` asserts it under an outer `off`, the check is 5/5 with the switch off, and the two Go cases that reach the Luau CLI set it themselves and ran.
- **001 F2 (a receipt survives tracker-only commits)**: part 1 accepted for the gate: a hit runs `gate_tracker_stages`, and `gate-proof-tracker.spec` is the round-1 probe, green here. The same stages on `done`'s merged tree are in the code and pinned only by a name search (F5). Part 2 is guess G5 (tracker-reading specs stay reused; the net re-proves them): accepted as a recorded guess. It keeps the full reuse and cuts nothing, and it is the owner's to confirm at approval.
- **001 F3 (`done` refuses rafts the gate accepts)**: the fix is real for what it claims: computed allow-list keys are evaluated, the differential case passes over the real tree, the refusal names `ZN_PROOF_CACHE=off`. But the move it rests on broke two promoted specs (F1), took the fence's rules out of the protected files (F3), and its change to `graph.stripComments` loosened the dynamic-require check for every caller (F4).
- **001 F4 (AC4 met in part)**: accepted. The Go cases exist, run and are not skipped here; Go's selection now reads the branch's own specs through one reader.
- **001 F5 (four guards re-implemented)**: accepted. One reader per rule, and Go calls the Luau check. G6 (the two require rules the gate never had are dropped) is right: the differential case would fail with them.
- **001 F6 (two weak tests)**: accepted. The table-driven case lists every field of the four key inputs (checked against the types: 8, 7, 6, 6 and 20 shared), and both net-environment cases assert `off` under an outer `on`.
- **001 F7 (finish's hand-kept stage list)**: the one stage list is accepted. The new receipt rule is wrong in the other direction, and the wrong part is the rule round 1 recommended (F2).
- **001 F8 (Regression guard not run)**: accepted for the specs it lists. The list left out the specs that copy or read the guard this round changed (F1).
- **001 F9 (`ac.sh` fails on a cache fault)**: accepted.
- **001 F10 (Luau the day of the Go-only ruling)**: accepted as guess G7, for the owner at approval. This round added to what G7 covers: Go's `done` check now runs the Luau `validate-done`, so the cutover must port it.

### F1 [high] Moving the fence's rules turned two promoted specs red, and the ticket says `Overrides: none`
Where: `z-nile/tests/tooling/repo-fence.spec.luau:6` (the new `require("@tests/lib/fencerules")`); `z-nile/tests/acceptance/d0605/repo-fence-hooks.spec.luau:56-63` (its fixture copies `repo-fence.spec.luau` with `tests/lib/t.luau` and `tests/lib/renamed.luau` only); `z-nile/tests/acceptance/c0122/wording.spec.luau:65-74` (asserts four lines of the allow list in the text of `repo-fence.spec.luau`); `c0613.md:353` (`Overrides: none`).
Evidence: At HEAD, `ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off lune run tests/run -- tests/acceptance/d0605/repo-fence-hooks.spec.luau tests/acceptance/c0122/wording.spec.luau` gives `d0605/repo-fence-hooks` 0 passed, 5 failed (`error requiring module "@tests/lib/fencerules": could not resolve child component "fencerules"`, from the fixture's copy of `repo-fence.spec`) and `c0122/wording` 3 passed, 1 failed ("AC3: the gate scan's allowance for the two end-to-end specs is in place"). At round 1's head `4a8b54457` the same command gives 5/5 and 4/4.
Critique: The gate is green only because both specs are suspended. The net runs the suite with `ZN_LUAU_SPECS=run` after the landing, and both are red there. The refute's proof for 001 F3 is that `repo-fence.spec.luau` itself passes 10/10; nobody ran what copies it or reads its text. The selector does not find them (`lune run z-nile/affected -- z-nile/tests/tooling/repo-fence.spec.luau` lists three specs, neither of these), so only a search by file name does. The tempting fix is to keep a second copy of the moved lines in the spec so `c0122` passes, which undoes 001 F5, and it does nothing for `d0605`.
Consequences: Both are promoted specs of finished tickets, so changing them needs them on the `Overrides:` line (c0613 is a chore, so it carries its own override). `d0605`'s copy list gains a file, and `c0122`'s AC3 has to read the allow list where it now lives. Any later helper that `repo-fence.spec.luau` requires breaks `d0605` the same way, so the fix should not need repeating: copy the folder, not one more named file.
Recommendation: Name `z-nile/tests/acceptance/d0605/repo-fence-hooks.spec.luau` and `z-nile/tests/acceptance/c0122/wording.spec.luau` on the `Overrides:` line and change them in this layer: `d0605`'s fixture copies `z-nile/tests/lib/fencerules.luau` (or the helpers folder), and `c0122`'s AC3 reads its four lines from `z-nile/tests/lib/fencerules.luau`. If the build may not add an override, do not leave them red and do not keep two copies of the rules: escalate (zz-execute stop conditions). Then run, with `ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off`, every spec `grep -rl 'repo-fence' z-nile/tests` and `grep -rl 'tests/lib/renamed.luau' z-nile/tests` name (`c0059/adapt` with `--slow`), and record each count in the Verification log with the two that were red.
Erred: zz-execute
Upstream: none

### F2 [high] `finish` never earns a gate receipt when the selection holds a slow-tier spec, which the gate itself never runs
Where: `z-nile/lib/proofcache.luau:168-183` (`specsMissingFromResults`), `z-nile/engine/cmd/finish.luau:65-91` and `:445`; the Go mirror `z-nile/go/internal/proofcache/stages.go:30-49`, `z-nile/go/internal/cmd/finish/finish.go:558-574`; `z-nile/check.sh:715` (`run_specs "$h" --exclude-slow $selection`); `final-refute-001.md:10`; `c0613.md:393`.
Evidence: A probe at HEAD: `proofcache.computeGateInput(".", { "z-nile" }, nil, nil, env)` selects 599 specs, and `proofcache.specsMissingFromResults` against the committed `c0613/results.txt` names 101 of them. All 101 are rows of `z-nile/tests/slow.tsv`, and none is outside it (`comm` of the two sorted lists: 101 common, 0 left over). The affected gate passes its selection to the runner with `--exclude-slow`, so it runs none of them: the uncached gate at this commit passed without them (table above). Finish ran every spec the gate runs and still printed `proof-cache: no gate receipt` (`c0613.md:393`).
Critique: The refute says the old receipt "stood for specs nobody ran". The gate does not run them either, so the receipt stood for exactly what the gate proves. This change selects 101 of the 104 slow-tier rows, and any z-nile change that selects one gets the same answer: finish writes no `gate-affected` receipt and `./zn done` runs the whole affected gate (214 to 375 s here) on a tree finish has just proved. That is the landing cost the Problem names, and AC2's "writes ... `gate-affected` receipts on clean passes" holds in the fixture and not in this repository. The mistake is round 1's: its Recommendation for F7 said "every entry of the gate input's selected specs" without reading which tier the gate runs, and the author followed it word for word. The tempting fix is to drop the comparison, which brings 001 F7 back.
Consequences: The filter has to be the gate's own reader of the tier, `slow.keep(files, tiers, "fast")` from `z-nile/tests/lib/slow.luau` (what `z-nile/specs.luau:147-148` and the runner use), applied to z-nile's home only, since no other home has a slow tier. A spec moved into `slow.tsv` changes a file under `z-nile/tests/`, so the key changes with it and no old receipt covers the new tier. A suspended spec is already handled: finish lists it in `results.txt` with no case, as the gate skips it; say so in the comment and pin it. Go needs the same filter.
Recommendation: In `gateReceiptEarned` (Luau and Go), take the slow tier out of the gate input's selection with the gate's reader before comparing with `results.txt`. Add non-sequestered cases in both languages: a selection holding a slow-tier spec that `results.txt` lacks earns the receipt; a fast-tier spec it lacks does not; a spec listed with no case counts as passed. Then rerun `./zn finish c0613`, show in the Verification log that it writes the gate receipt (no `no gate receipt` line), and correct the sentence in the "Changed by final-review-001" note and in the next refute that says the old receipt stood for specs nobody ran.
Lesson: zz-review/run-the-evidence-you-cite
Erred: zz-review
Upstream: none

### F3 [high] The fence's rules moved to a file the pipeline does not protect
Where: `z-nile/tests/lib/fencerules.luau:13` (`NAMES`), `:78` (`ALLOWED`), `:259-264` (`EXEMPT`, which now lists the file itself); `z-nile/engine/light.luau:64` and `z-nile/go/internal/cmd/deliveryutil/readycheck.go:74` (the protected files name `z-nile/tests/tooling/repo-fence.spec.luau` and not the new module); `z-nile/skills/zz-review/SKILL.md:124` and `z-nile/skills/zz-test/SKILL.md:157` (both name the spec as the guard).
Evidence: `light.judgeDiff("3\t0\tz-nile/tests/tooling/repo-fence.spec.luau\n", homes)` answers "its diff changes z-nile/tests/tooling/repo-fence.spec.luau, a file that protects the repository and the pipeline". The same three lines in `z-nile/tests/lib/fencerules.luau` answer 3 lines and no reason. An allow-list entry is three lines. `grep -n fencerules z-nile/engine/light.luau z-nile/go/internal/cmd/deliveryutil/readycheck.go` finds nothing.
Critique: Before this round, adding a name to the fence's allow list or exempt list was never light, whatever its size. Now an easy ticket can do it on the light path, with a short note and no design review, and the reviewer's own list of guards does not name the file either. What the scan refuses today is unchanged (the move is line for line, checked by comparing the removed lines with the module); what is lost is the rule that a change to it gets the full path. AC5 of this ticket adds its two new files to the same lists, so the convention was in hand. The tempting fix is the Luau list alone.
Consequences: The Go list mirrors the Luau one and a parity case may hold them together, so both change. `light-path.spec.luau` has cases that name the spec; the new entry needs one of its own. The two skills' guard lists gain the file, or the next reviewer does not look at it.
Recommendation: Add `z-nile/tests/lib/fencerules.luau` to `light.PROTECTED.files` in Luau and Go, with a non-sequestered case that a diff touching it is not light. Name it beside `tests/tooling/repo-fence.spec.luau` in zz-review's Repository safety list (Code mode check 8) and in zz-test's "Gate spec" paragraph. Pin the old caller as the lesson says: a case that fails when `repo-fence.spec.luau` defines `NAMES`, `ALLOWED` or `EXEMPT` of its own again.
Lesson: zz-test/moved-rules-pin-the-old-caller
Erred: zz-execute
Upstream: zz-review

### F4 [medium] The graph no longer reports a backtick or long-bracket require as dynamic
Where: `z-nile/lib/graph.luau:507`, `:542`, `:547` (`stripComments`'s new `blankStrings` mode replaces every string literal with `""`), `:582` (`requiresOf` searches that text for a dynamic require); its readers `pickman/tests/meta/architecture.spec.luau:72-76` ("src has no dynamic requires"), `pickman/tests/meta/tiers.luau:95`, and `proofcache.promotedFileProblems` (`z-nile/lib/proofcache.luau:1913`).
Evidence: `graph.requiresOf("z-nile/probe.luau", src)` at HEAD, beside the rule `graph.build` had before this round (the same pattern over text with strings kept):

| source | edges | unresolved | dynamic now | dynamic before |
|---|---|---|---|---|
| ``require(`./{name}`)`` | 0 | 0 | false | true |
| ``require(`./foo`)`` | 0 | 0 | false | true |
| `require([[./foo]])` | 0 | 0 | false | true |
| `require(name)` | 0 | 0 | true | true |
| `local s = "require(name)"` | 0 | 0 | false | true |

Critique: The fix wanted the last row: a require written inside a string is not a require. Blanking the argument of the call itself goes further: an interpolated require, which is dynamic in fact, is now no edge and no finding. `graph.build` is shared, so pickman's architecture guard and the selector's graph lose the case for every project, not only the done check. No source file holds such a require today (a `grep -rnE` for `require(` followed by a backtick or `[[`, over every project's `src`, `z-nile/lib` and `z-nile/engine`, finds none), so nothing is wrong on main yet. The tempting fix is a special case for backticks.
Consequences: Keeping each literal's own delimiters when blanking (`""`, `''`, an empty backtick pair, `[[]]`) restores the old answer for the first three rows, since the pattern still sees a backtick or a bracket first, and keeps the last row fixed. A long-bracket literal with `=` signs needs its level kept or normalised to `[[]]`.
Recommendation: In `blankStrings` mode keep the delimiters and blank only the contents. Add the five rows above, plus `require("./x")` (an edge, not dynamic) and `require( (name) )` (dynamic), as cases in a spec that is not sequestered and not promoted (`z-nile/tests/tooling/proof-cache.spec.luau`, or a tooling spec for `graph`).
Erred: zz-execute
Upstream: none

### F5 [low] The tracker stages on `done`'s merged tree are pinned by a name search
Where: `z-nile/engine/cmd/done.luau:498-509`, `z-nile/go/internal/cmd/done/done.go:659-671`; `z-nile/tests/tooling/proof-cache.spec.luau:540-560`.
Evidence: The only case that reads `done`'s new loop asserts that the text `proofcache.trackerStageArgs(` is in `done.luau` (and `proofcache.TrackerStageArgs(` in `done.go`). A loop that calls it and ignores the result, or the call in a comment, passes. `gate-proof-tracker.spec` proves the gate's hit path, not `done`'s. By reading, the loop is right, and its base argument is always nil there (the branch is entered only when `curSurface == forkSurface`, where `doneNeedsBase` is false).
Critique: This is the weakness 001 F6 named, in the answer to 001 F2. A missing spec with no incident behind it is not worth a ticket; it is worth one case while the fixture is open, or a sentence saying it is left to the net.
Consequences: none
Recommendation: Either add a case that drives `./zn done` on a fixture where a tracker-only commit after the receipt turns `reach-check` red and asserts the rollback and the message, or read the two files with comments removed and strings blanked and say in the refute that the behaviour is left to the net. Drop the unused base argument at both call sites.
Lesson: zz-test/source-text-pins-read-the-code
Erred: zz-test
Upstream: none

## Code mode checks (the lines the answers changed)
1. **Correctness**: F1, F2, F4. Otherwise the changed paths read and run as answered: the gate's hit path fails closed on either tracker stage; `ac.sh` treats any failure of `check-item` but the lint's exit 3 as a miss and records nothing; `validate-done` runs from the done tree and a check that cannot start rolls `done` back.
2. **Sequestration**: unchanged from round 1; `acceptance/watch.txt` is finish's capture.
3. **Weak tests**: F5. The Go parity cases can skip when Lune or the pinned tools are missing; they ran here, and the gate needs both tools anyway.
4. **Design adherence**: the "Changed by final-review-001" note in `c0613.md` records each deviation with its guess; its sentence on F7 is wrong (F2).
5. **Architecture rules**: `z-nile/proof-cache.luau` requiring `./tests/lib/fencerules` and `./tests/lib/cachepaths` follows `z-nile/specs.luau`, which requires `./tests/lib/fence` and `./tests/lib/slow`. One reader per rule now holds.
6. **Performance**: a gate hit now costs the two tracker stages. Nothing else found.
7. **Judged criteria**: none (below).
8. **Repository safety**: F3. The move of the fence's rules is line for line; the new specs build fixtures under `.cache`, commit as `@example.invalid` and set a fixture `HOME`; the new Go cases use `gittest`; no signal call was added.
9. **Everything in the first round**: F1, F3 and F4 are defects in this round's changes; F2 is a defect in round 1's own recommendation.
10. **Lessons**: F2 repeats `zz-review/run-the-evidence-you-cite` (its note on which tiers a gate runs); F3 repeats `zz-test/moved-rules-pin-the-old-caller`; F5 repeats `zz-test/source-text-pins-read-the-code`. `harvest.md` holds seven `one-off` lines and three lines that name existing lessons, and no new lesson to judge.
11. **Ruling line**: the diff adds no `shipped:` or `Ruled (user ...)` line.
12. **Bounded commands**: the diff starts no unbounded loop or background job.
13. **Overrides**: the diff edits no promoted spec, and turns two red (F1).
14. **Mutants**: suspended on `origin/main`; no `mutants.md` is owed.
15. **Comprehension**: nothing an earlier commitment required was dropped; AC1 to AC5 pass uncached.
16. **Evidence verification**: two claims in the refute do not hold as written: that the old gate receipt stood for specs nobody ran (F2), and that the fence move was proven by `repo-fence` 10/10 (F1). The rest of its numbers matched what I ran.
17. **Code simplification**: the unused base argument in `done`'s stage loop (F5). Nothing else.

## Trace verification (`trace.md`)
`./zn trace R0310 --check` passes against `351b85c2d`. Every source file this round added or newly touched (fourteen, from `z-nile/affected.luau` to `z-nile/go/internal/watchmap/current.go`) has a row and a claim it serves. No stale line.

## Judged criteria (final mode)
- none: `c0613.md` lists `none` under `### Judged`, and the raft's `check.sh` holds no judged criterion.

Verdict: changes
