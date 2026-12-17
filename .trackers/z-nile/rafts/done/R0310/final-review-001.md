# Review 001: R0310 (final mode)
Inputs: `origin/main` `5c9353371` (merge-base `a1877406e`), branch `R0310/1/c0613` HEAD `4a8b54457`, finish commit `842bdbc96` (the `Commit:` of `trace.md`); `git diff origin/main...HEAD` (36 files, +7832/-219), `c0613.md`, its `check.sh`, its five acceptance specs, `guesses.md`, `harvest.md`, `design-review-003.md` and `design-refute-003.md`, `R0310.md` and its `check.sh`, `./zn capture c0613`. Reviewer model `claude-fable-5-2` (`./zn model final-review --for R0310`; the builder's model is recorded only as a guess, `claude-opus-5-5`, so same-model is not reported). Round 1 of 3 (risky).

## What was run
All on 2026-12-15, 22:55 to 23:35 PST, in the worktree or in throwaway clones under `$TMPDIR`.

| Check | Result |
|---|---|
| `./zn check c0613` (clean tree, default environment) | `proof-cache: hit item-check c0613 (a609e0149d7a)`, 2.0 s: nothing executed |
| `ZN_PROOF_CACHE=off ./zn check c0613` | **2/5**: AC1, AC2 and AC3 FAIL, AC4 and AC5 PASS (F1) |
| The five acceptance specs by name, `ZN_SPEC_CACHE=off lune run tests/run -- ...`, no proof variable set | 8 passed, 0 failed, 5 files, 1:19 wall |
| `./zn check R0310` | `proof-cache: hit item-check R0310 (7ed8e5276905)`, 1.0 s |
| `ZN_PROOF_CACHE=off z-nile/check.sh --affected` (the gate, uncached) | `GATE PASSED (affected)`, 287.7 s: static stages, every Go package `ok`, 7 spec files executed, 31 passed, 471 skipped as suspended |
| Regression specs with the suspension lifted (`ZN_LUAU_SPECS=run`): `c0114/gate-cover`, `c0120/check-paths`, `c0193/tree`, `c0322/wiring`, `c0545/concurrency`, `d0331/done-push`, `d0331/done-moved`, `d0603/gate-wiring` | all PASS (33 cases) |
| `c0120/gate-homes` at HEAD | **FAIL** (1 of 7 cases, `gate-homes.spec:240`): the fixture's full gate fails its `go test` stage ("no Lune that matches cmd/zn/lune.sum was found") |
| `c0120/gate-homes` at the merge-base `a1877406e` (throwaway clone) | the same `go test` stage fails for the same reason: the red is older than this diff (F8) |
| Slow tier at HEAD, `c0034/locator` and `c0058/fence` (`--slow`, suspension lifted) | **FAIL** both: `locator` 7 of 8 (`locator.spec:113`, "without AC_LIST the spec runs"); `fence` 1 of 26 (its fixture copy of the runner cannot resolve `../../lib/settings`, which `tests/lib/suspend.luau` requires) |
| `c0034/locator` at the merge-base `a1877406e` (throwaway clone) | the same case fails at the same line, 7 of 8: older than this diff (F8) |
| Probe: gate receipt across a tracker-only commit (throwaway clone) | `check-gate` answers `HIT` with the same key at a commit where `reach-check` exits 1 (F2) |
| Probe: `validate-done` on a promoted spec the real `repo-fence` allows | refused: `repo-fence banned token PICKMAN_TEST_FENCE` (F3) |
| Sequestration diff (`git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'`) | one line, `A .../c0613/acceptance/watch.txt` (written by `./zn finish`; no spec and no `check.sh` edited) |
| `./zn trace R0310 --check` after filling the table | `ok: R0310`, exit 0 |

## Trace verification (`trace.md`)
The skeleton's eleven claim rows and twenty-two source-file rows are filled, against commit `842bdbc96`, and `./zn trace R0310 --check` passes. Every source file the diff changes maps to a claim; none is unexplained. Two notes for whoever reads the table:
- The test cells cite `check.sh:10` to `check.sh:14` (the lines that run each spec) and not spec cases. The checker reads a case name up to the first comma, and every case name of this ticket contains commas and sits on the line after `it(`, so no spec reference can validate. The limit is the checker's and older than this raft.
- `AC6: none` and `AC7: none` are rows the tracer derives from the `none` under `### Judged` and `### Observed`. They are not criteria; their cells say so and cite `check.sh:16`.

The table shows every claim has code and a test that runs. It does not show the tests are strong enough: F1, F4 and F6 are about that.

### F1 [high] The ticket's own specs fail whenever `ZN_PROOF_CACHE=off` is in the environment, which this diff makes the net export
Where: `.trackers/z-nile/issues/active/c0613/acceptance/gate-proof-cache.spec.luau:189-196`, `check-and-finish-reuse.spec.luau:138` and `:326`, `done-proof-reuse.spec.luau:313` and `:622` (each fixture environment sets `ZN_PROOF_CACHE_DIR` and never sets `ZN_PROOF_CACHE`); `z-nile/engine/watchcmd.luau:1139` and `:1185`, `z-nile/go/internal/cmd/watchcmd/net.go:250` (the net's export).
Evidence: `ZN_PROOF_CACHE=off ./zn check c0613` gives 2/5: AC1 fails at `gate-proof-cache.spec:218` ("expected 1, got 0" receipts) and `:301`, AC2 at `check-and-finish-reuse.spec:158` and `:343` (`expected "MISS", got nil`), AC3 at `done-proof-reuse.spec:114` (`bad check-gate line: SKIP`, twice). The same five specs run by name with the variable unset pass 8 of 8. The fixture gates inherit the outer `off`, so they write and read no receipt.
Critique: After `./zn done` promotes these specs to `z-nile/tests/acceptance/c0613/`, the net runs them with `ZN_LUAU_SPECS=run ZN_PROOF_CACHE=off check.sh --full` on every pass, and three of them are red: a suite-red defect filed against main by the first net pass after the landing. The documented way out is broken the same way: `ZN_PROOF_CACHE=off ./zn done R0310` runs the raft's `check.sh`, which runs `./zn check c0613`, which is the 2/5 above, so the opt-out cannot land the raft that introduces it. The tempting fix is to add `ZN_PROOF_CACHE = "on"` to each fixture environment, but the specs are sequestered, and c0614's promoted `home-static-cache.spec.luau:135-140` has the same shape with `ZN_STATIC_CACHE` (set `_DIR`, never the switch), so the next cache switch will repeat it.
Consequences: Fixing it in the runner brings one rule: a cache switch the net exports is reset for the specs a run starts, and a case that wants it off sets it itself (these specs already do: `offEnv.ZN_PROOF_CACHE = "off"`). Specs still cannot reuse a real receipt: a jailed process without an explicit `ZN_PROOF_CACHE_DIR` gets no proof directory (`proofcache.luau:238-266`, `ac.sh:74`). Removing the net's export instead is not open: AC5 and the guards spec require it.
Recommendation: In the spec runner, give every spec process `ZN_PROOF_CACHE=on` the way c0581 R12 gives each `ZN_LUAU_SPECS=run` (an assignment, since a Lune child cannot have a variable taken away), and pin it in a spec that is not sequestered, beside `tests/tooling/runner-children-env.spec.luau`: an outer run started with `ZN_PROOF_CACHE=off` whose fixture spec asserts it sees `on`. Then show `ZN_PROOF_CACHE=off ./zn check c0613` at 5/5 in the Verification log. Do not edit the sequestered specs; if the runner cannot carry it, that is an escalation (a wrong spec is a chore). Say in the answer whether `ZN_STATIC_CACHE` gets the same reset here or is left to its own ticket: it is the same defect, already on main, and I did not probe it.
Lesson: z-design/a-changed-runner-is-run-nested-in-prep
Erred: zz-test
Upstream: z-design

### F2 [high] A receipt survives tracker-only commits that change what the skipped gate stages decide
Where: `z-nile/lib/proofcache.luau:839-867` (the tracker digest keeps only `*.luau`, `:858`), `z-nile/check.sh:451-459` (a hit prints `GATE PASSED` and exits before `watch-check` and `reach-check` at `:645-652`), `z-nile/engine/goreach.luau:767-838` (reach-check reads `status`, `design`, `depends_on` and `### Touched modules` from item documents), `z-nile/engine/cmd/done.luau:438-501` (the fast path runs neither stage on the done tree); design `c0613.md:163-187`.
Evidence: In a throwaway clone, commit A adds an open `design: ready` item whose spec requires `@znile/lib/notyet`, listed under its Touched modules: `reach-check` exits 0, `check-gate` answers `MISS cc0724a2c817...`, and a receipt is recorded for that key. Commit B changes only that item's `.md` (the Touched bullet): `reach-check` now exits 1 ("reaches undeclared missing engine Luau z-nile/lib/notyet.luau") and `check-gate` answers `HIT cc0724a2c817...`, the same key. The gate would print `GATE PASSED (affected)` at a commit whose real gate fails.
Critique: The key treats every non-Luau tracker file as metadata no check reads. That is false for at least `reach-check` (item documents), and by reading, not probed, for three more: `watch-check` reads `watch.txt` files under the tracker roots; the selected specs the spec cache scopes `tracker` or `repo` (`z-nile/tests/lib/speccache.luau:104-135`, `:321-369`, for example `repo-fence`'s "every allow-list key names a file, or an unfinished item's spec where done will promote it") read item folders and re-run in a real gate when the tracker changes; and an item `check.sh` line that reads a tracker document is covered by an `item-check` key that hashes only `check.sh` and `acceptance/`. The common tracker-only commits are exactly the ones that change those inputs: a status stamp, a rework of Touched modules, a move between lifecycle folders. The tempting fix, hashing every tracker file into the key, ends the reuse the ticket exists for.
Consequences: Running the two cheap stages on every hit costs wall time on each reuse (here `watch-check` 1.9 s and `reach-check` 17 s cold, 3.5 s of CPU) and contradicts no sequestered case: AC1 and AC3 count `luau-lsp`, `rojo`, `stylua` and `tests/run` starts only. AC2's text says finish skips `watch-check` on a gate hit, so the finish path needs the person's word or stays as designed. The tracker-reading specs are a scope question: re-running them on a hit re-invokes the spec runner, which Solution S2 says a reuse does not do.
Recommendation: (1) Run `watch-check` and `reach-check` on every `gate-affected` hit in `check.sh`, and on the merged done tree in `done`'s fast path before the push, failing the gate or rolling back as a miss would; add a non-sequestered case built from the probe above (a tracker-only commit that turns `reach-check` red must fail the gate despite a valid receipt). (2) escalate to the user: for selected specs of `tracker` or `repo` scope, and for `finish` skipping `watch-check`, the options are (a) keep the full reuse and state in zz-test that tracker-reading specs are re-proved only by the net after the merge; (b) on a hit, re-run only those specs through the runner's own cache, which costs seconds per reuse and narrows S2's "without re-invoking the spec runner"; (c) add the spec cache's tracker digest to the key whenever such a spec is selected, which is nearly always (`repo-fence` is selected by most z-nile changes) and so removes most of the reuse. Record the choice as a ruling in `c0613.md`.
Erred: z-design
Upstream: zz-review

### F3 [high] `./zn done`'s fast validation refuses rafts the real gate accepts, and does not fall back
Where: `z-nile/lib/proofcache.luau:1924-1940` (`parseRepoFenceSpec` reads only `["literal"] = {...}` keys inside the `ALLOWED` table constructor), `z-nile/tests/tooling/repo-fence.spec.luau:383-399` (entries for promoted specs are assigned afterwards with computed keys, `` ALLOWED[`z-nile/tests/acceptance/{C0610}/...`] ``, fifteen such assignments today), `z-nile/engine/cmd/done.luau:494` (`done fast validation failed (rolled back)`), the Go mirror `z-nile/go/internal/proofcache/donevalidate.go:675`.
Evidence: `lune run z-nile/proof-cache -- validate-done` on a minimal valid done tree whose promoted spec is the real `z-nile/tests/acceptance/c0610/cleanup-and-scratch.spec.luau`, with the real `repo-fence.spec.luau` (allow entry at its line 397), exits 1 with exactly `z-nile/tests/acceptance/c0610/cleanup-and-scratch.spec.luau: repo-fence banned token PICKMAN_TEST_FENCE`. The real `repo-fence` spec passes that file.
Critique: Every allow entry for a promoted acceptance spec must use a computed key, because compaction renames ids (`renamed.id`). So any raft whose spec legitimately holds a guarded token (d0603, d0605 and c0610 did) passes finish and the gate, then is rolled back at `done` with a message that reads as a real fence violation and does not name `ZN_PROOF_CACHE=off`. The tempting fix is to teach the regex the backtick form; the next shape (a helper call, a loop, a second table) breaks it again. R0310's own specs hold none of the thirty names, so this raft is not blocked by it.
Consequences: Falling back to the real gate when the fast validation finds a problem is the robust answer, but the sequestered AC3 case "validateDoneFast and zn done reject and roll back on every fast-validation fault" pins rejection, so the two must be told apart: a fault the real gate would also raise still rejects, and a fault only the re-implementation raises must not. That distinction is the subject of F5.
Recommendation: Make the fence rule one reader: have `validateDoneFast` take the names and the allow list from the same code `repo-fence.spec.luau` uses (a shared module under `z-nile/tests/lib/` that both require, evaluated, not parsed by pattern), so a computed key is seen. Add non-sequestered cases: a promoted spec allowed through a `renamed.id` key validates, and the same spec without its entry is refused. Name `ZN_PROOF_CACHE=off` in the failure text of `done.luau:494`. If the shared module cannot be made without changing what AC3's sequestered case asserts, do not edit the spec: escalate.
Erred: zz-execute
Upstream: z-design

### F4 [high] AC4 is met only in part, and a wrong Go mirror passes it
Where: `z-nile/go/internal/proofcache/proofcache_test.go:42-224` (four tests), `.trackers/z-nile/issues/active/c0613/acceptance/go-parity.spec.luau:237-252`, `c0613.md:358`.
Evidence: AC4 requires Go unit tests for "dirty-tree rejection, and fast done-tree validation". No Go test calls `IsCleanTree` or `IsCleanExcept` (`proofcache.go:677`, `:683`). `TestProofCacheValidateDoneFast` (`:200-224`) asserts one thing: an empty directory yields at least one problem, which a function that returns `[]string{"x"}` always passes. No test calls `VerifyStagedDoneTree` or any `Compute*Input`. `TestProofCacheParityVector` compares one fixed vector per kind, with every environment override empty, against the pure key functions only. No `_test.go` outside the package mentions `proofcache`, so the roughly 580 lines of wiring added to `internal/cmd/{done,finish,check,deliveryutil}` run in no test. The acceptance spec greps for `--- PASS: TestProofCache` and for test names that existed before this ticket.
Critique: The parity claim holds for hashing a given input, not for building it: Go's `selectSpecsFor` (`proofcache.go:1247`) has no counterpart of Luau's `ownAcceptance` and `currentSpecsAt` (`proofcache.luau:1188`, `:1275-1284`), so the two can disagree on the selected-spec field and so on the key for the same tree. The Go commands are not the live engine yet, which is why nothing fails today; the cutover will make them live with this untested. The tempting fix is one more grep in the spec, which is sequestered and would prove no more.
Consequences: Real Go tests for the input builders need a git fixture, which must follow the shared helper for Go tests that run git (fixture `HOME`, `GIT_CONFIG_GLOBAL`, no session variables) or they become the next repository-safety finding.
Recommendation: Add Go tests in `internal/proofcache`: `IsCleanTree` and `IsCleanExcept` on a clean, a modified, an untracked and an allowed-path tree; `ValidateDoneFast` accepting a valid done tree and refusing one fault per rule it enforces; `VerifyStagedDoneTree` accepting a 1-to-1 promotion and refusing a changed blob; and a both-form parity case that runs Luau `computeGateInput` and Go `ComputeGateInput` on one fixture repository and compares the keys, including an issue with its own acceptance specs and non-empty overrides. Add one test per touched command package that drives a hit and a miss. If the Luau and Go inputs differ, fix Go to match.
Lesson: zz-test/no-vacuous-pass
Erred: zz-execute
Upstream: z-design

### F5 [medium] `validateDoneFast` re-implements four guards by pattern over source text, in two languages
Where: `z-nile/lib/proofcache.luau:1902-1942` and `:2111-2437`, `z-nile/go/internal/proofcache/donevalidate.go` (954 lines).
Evidence: The function re-derives, by `string.match` over spec and helper source, the rules of `repo-fence` (names, allow list, identities), `spec-isolation` (`.cache/<dir>` uniqueness), the require graph (strict, aliases, no dynamic require) and `cachepaths`, each of which already has one owner under `z-nile/tests/`. F3 is the first place the copy is stricter than its owner; nothing checks the copy is not looser elsewhere.
Critique: zz-arch rule 5 is one reader per format. Eight copies of four rules will drift, and each drift is either a raft refused at `done` (F3) or a raft landed that the gate would refuse. The tempting fix is to patch each mismatch as it is found.
Consequences: Sharing the owners' modules means the fast path requires test-library code from engine code; the require direction has to be allowed by zz-arch, or the shared part moves to `z-nile/lib/`.
Recommendation: Move each rule's reader into one module both its guard spec and `validateDoneFast` call, and add a differential case: for every promoted spec in the real tree, the fast validation and the owning guard agree. For Go, either port the same shared readers once or drop the Go copy of the validation until the cutover ports the guards themselves; say which in the answer.
Erred: z-design
Upstream: zz-review

### F6 [medium] Two tests pass with a wrong implementation
Where: `.trackers/z-nile/issues/active/c0613/acceptance/guards-and-docs.spec.luau:40-41`; `z-nile/tests/tooling/proof-cache.spec.luau:134`.
Evidence: The net check is `has(readFile(watchcmd.luau), "ZN_PROOF_CACHE")` and the same for `net.go`: it passes with `ZN_PROOF_CACHE = "on"`, with one of the two call sites, or with the name in a comment. The unit case named "sensitive to every input" varies the blast digest, the Luau scope digest, the base engine digest and `ZN_LUAU_SPECS`; it never varies the tracker digest, a tool pin, the Go-checks flag, the app-page flag, the picked projects or the other four gate overrides, so dropping any of them from the canonical text passes. Mutants are suspended on `origin/main`, so nothing else audits either.
Critique: S3 (the net always verifies uncached) rests on the first; every invalidation in AC1 rests on the second. The acceptance spec is sequestered, so the fix belongs in specs the author owns.
Consequences: none
Recommendation: In `tests/tooling/proof-cache.spec.luau`, make the sensitivity case table-driven over every field of each key input (change one field, expect a different key). Add a non-sequestered case that reads the environment the net builds for its `--full` and its `--slow` run (Luau and Go) and asserts `ZN_PROOF_CACHE=off` in both.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F7 [medium] `./zn finish` writes a gate receipt from its own hand-kept copy of the gate's stage list
Where: `z-nile/engine/cmd/finish.luau:61-114` (`extraGateChecksPass`), `:459-479`.
Evidence: Finish never runs `check.sh --affected`. It runs `check.sh --static`, `watch-check`, its own affected specs, then `extraGateChecksPass` re-creates what the affected gate does after its static stages: `reach-check`, the architecture spec if the gate's selection holds it and `results.txt` does not, and five app checks listed by file name. For this raft the two agree: `results.txt` shows the same seven executed spec files the uncached gate ran, and that gate passes. Nothing asserts they agree in general.
Critique: A stage added to the gate's affected mode is silently absent from every receipt finish writes, and `done` then lands on that receipt. The architecture special case shows the selections already differed once.
Consequences: A general check makes finish's receipt depend on `results.txt` naming every selected spec, so a spec satisfied by preflight must be merged in before the comparison (it is, at `:381-386`).
Recommendation: Replace the special case with the general rule: write the gate receipt only when every entry of the gate input's selected specs is in `results.txt` as passed, and keep the post-static stage list in one place that `check.sh` and finish both run (a `check.sh` mode or a shared script), with a case that fails when the two lists differ.
Erred: zz-execute
Upstream: z-design

### F8 [medium] The Regression guard names specs nobody ran, and three of them are red before this change
Where: `c0613.md:339-341` (Regression guard), `c0613.md:377-380` (Verification log).
Evidence: The guard lists `c0049/spec-isolation`, `c0114/gate-cover`, `c0120/gate-homes`, `c0322/wiring`, `c0545/concurrency`, `d0331/done-push`, `d0331/done-moved` and `d0603/gate-wiring` as guarded, and names `c0034/locator` and `c0058/fence` to rerun during the build. The log shows none of them run; the gate skips all but the first as suspended. I ran them (table above). Eight pass. Three are red, none through this diff: `c0120/gate-homes` and `c0034/locator` fail the same case for the same reason at the merge-base, and `c0058/fence` fails in setup on a require of `z-nile/lib/settings` from `tests/lib/suspend.luau`, two files and a spec the diff does not touch (`git diff --stat origin/main...HEAD` on them is empty). Two more log lines no longer hold: "Sequestration check -> empty output" (the diff now lists `acceptance/watch.txt`, which finish wrote after that line), and `z-nile/check.sh --affected` at the finished commit, which was a 1.6 s hit on a receipt finish itself had written, not a gate run.
Critique: With the suite suspended, the Regression guard is the only place a regression in `done`, `finish` or the gate's wiring would show before the merge, and this ticket rewires all three. A guard that was not run guards nothing, and a guard that is red before the change cannot tell: `c0034/locator` and `c0058/fence` are the specs that cover `ac.sh`, which this diff changes, and the `fence` case "ac.sh gives check.sh files the same guards" cannot run at all. By reading, the new lookup in `ac.sh` sits after the fence (`ac.sh:37`, then `:74`) and is skipped in list mode.
Consequences: `c0120/gate-homes`, `c0034/locator` and `c0058/fence` are red promoted specs on main, hidden by the suspension. They are not this raft's defects; the net or the person has to see them.
Recommendation: Run the listed specs with `ZN_LUAU_SPECS=run` and append the results to the Verification log, with one uncached `ZN_PROOF_CACHE=off z-nile/check.sh --affected` at the final commit. Record the three specs that are red before this ticket with the evidence above, say how `ac.sh`'s change is covered while its two guards are red (a non-sequestered case that runs a `check.sh` under the fence with and without a receipt would do), and correct the sequestration line to name `watch.txt`. Dates in the log are UTC; the repository's convention for a person is Pacific time.
Erred: zz-execute
Upstream: none

### F9 [low] `ac.sh` gains a way for every `check.sh` to fail, and a hit prints no result line
Where: `z-nile/lib/ac.sh:74-89`.
Evidence: When `lune run z-nile/proof-cache -- check-item` exits non-zero for any reason, `ac.sh` exits with that code before any criterion runs (`:77-79`). On a hit it prints `proof-cache: hit item-check (<key>)` and exits 0 without the `---- n/n criteria passed` line every other run ends with. I found no engine reader of that line.
Critique: A fault in the cache now reads as a failed check, where the design's rule elsewhere is fail closed to a miss.
Consequences: none
Recommendation: Treat a failing `check-item` as a miss (run the criteria), and say in the hit line how many criteria the receipt stands for, or state in zz-test that a hit prints no count.
Erred: zz-execute
Upstream: none

### F10 [low] The work is about 2,850 new lines of engine Luau the day the owner ruled z-nile work is Go only
Where: `z-nile/lib/proofcache.luau` (2,439 lines), `z-nile/proof-cache.luau` (407), `z-nile/tests/tooling/proof-cache.spec.luau`, five Luau acceptance specs; guess G2 in `guesses.md`.
Evidence: The reviewer's standing notes record an owner ruling of 2026-12-15: new z-nile commands, engine and tooling checks are written in Go, Luau built now is thrown away at the cutover (c0557, then c0524), and a ticket whose Go home is missing waits for c0524. The repository does not carry that ruling: zz-arch still says the tooling is strict Luau on Lune, the live `./zn` is the Luau engine, and c0613 was captured the same day. So the diff bends no rule the repository states.
Critique: The capture's Solution hooks commands that are live only in Luau, so a Go-only build could not deliver it today. Whether to land Luau that the cutover deletes, or to hold the ticket behind c0524, is the owner's call, and G2 chose without naming the ruling.
Consequences: Holding the ticket delays the saving the Problem asks for; landing it means the Go mirror (F4) is what survives, so F4's tests matter more than their severity suggests.
Recommendation: escalate to the user: (a) land as built, Luau live now and the Go mirror carried through the cutover; (b) hold R0310 behind c0524 and deliver in Go only. Record the answer as a ruling beside G2.
Erred: none
Upstream: none

## Code mode checks
1. **Correctness**: F2 (a hit at a commit the gate fails), F3 (`done` refuses a valid raft). Otherwise the paths read and run as designed: keys are computed before finish mutates the tree; receipts are written by exclusive create and rename, refused through symlinks, bounded in size; a dirty tree, `--static`, `--full`, `--slow` and `--base` never read a default receipt. `check.sh:444` now downloads the Roblox definitions only when a Roblox `src` is picked; `$defs` is used only by that stage, so the change is harmless.
2. **Sequestration**: no sequestered spec or `check.sh` is edited. The one listed path, `acceptance/watch.txt`, is finish's own capture (zz-test, Capture). F8 notes the log line that says the diff is empty.
3. **Weak tests**: F1, F4, F6.
4. **Design adherence**: the build follows `c0613.md` section by section (module layout, four kinds, call sites, guard registrations, docs). F7 is where the build added a stage list the design did not specify.
5. **Architecture rules** (zz-arch): every new Luau file is `--!strict`; no `while` or `repeat` in the new library, CLI or specs; the CLI is registered in `boundcmd` `TOOLING` and the two files in `light.PROTECTED.files`, in Luau and Go; `cachepaths.ALLOWED` is updated; reads are at the edge and the key functions are pure. Bent: one reader per format (F5).
6. **Performance**: a hit costs 1 to 2 s (`./zn check`), against 80 s for the item's specs and 288 s for the uncached gate here. The three new fixture specs take 34 to 76 s each, in line with their neighbours. Nothing found.
7. **Judged criteria**: none (below).
8. **Repository safety**: receipts are written only under the user's cache directory or `ZN_PROOF_CACHE_DIR`; a jailed spec process gets no proof directory unless it names one; the specs build fixtures under `.cache`, commit as `@example.invalid`, set a fixture `HOME`, and switch no guard off. Receipts are plain local files and `record-gate` and `record-item` accept any key, so anyone with a shell can mint a pass; that is the same trust as the spec cache and the static cache, and the net's uncached run after the merge is the backstop. Nothing found.
9. **Everything in the first round**: this round covers the whole diff, the specs, the design and the trace.
10. **Lessons**: F1 repeats `z-design/a-changed-runner-is-run-nested-in-prep` (and `zz-test/runner-knobs-are-flags`); F4 and F6 repeat `zz-test/no-vacuous-pass`. The diff adds no lesson file (`lessons_harvest` is suspended on `origin/main`); `harvest.md` holds eight `one-off` lines and five references to existing lessons, with nothing new to judge.
11. **Ruling line**: the diff adds no `shipped:` or `Ruled (user ...)` line.
12. **Bounded commands**: the diff starts no unbounded loop or background job; the Go test line in the acceptance spec runs under `pickman_signal_jail`.
13. **Overrides**: `Overrides: none`, and the diff changes no promoted spec under `tests/acceptance/`.
14. **Mutants**: `mutants = "suspended"` in `origin/main:z-nile/settings.toml`; no `mutants.md` is owed. F6 names what the missing audit would have caught.

## Unreviewed design check (`c0613`, `risk: risky`, no passing design review)
`design-review-003.md` ended `Verdict: changes` at the round maximum with two highs, both answered `fixed` in `design-refute-003.md` and recorded as guess G4; no reviewer saw the fixes. Judged here with design mode's checks:
- **The two round-3 fixes are real**: the done spec's fixture now carries the watch files, the `.rokit` link and `z-nile/projects.toml`, and `validateDoneFast` lints with `state = "active"`; the AC3 spec passes both cases (75.8 s).
- **Scope fidelity and guesses**: Problem, Solution and Non-goals in `c0613.md` are the capture's (`./zn capture c0613`, `b9e998a8`) word for word; every Solution point has criteria; G1 to G4 are recorded. G2 did not weigh the Go-only ruling (F10).
- **Rules, unknowns, completeness**: the key's inputs are a design hole (F2): the design lists what invalidates a receipt and never asks what the skipped stages read. The fast validation's design copies four guards instead of sharing them (F5).
- **Acceptance criteria and tests**: AC4's wording is stronger than its spec (F4); the fixture environments miss the inherited switch (F1); AC5's net check is a name search (F6).
- **Architecture, scalability, executability, repository safety**: nothing beyond F5 and the notes in checks 5 and 8.
- **Risk level**: `risky` is right and already the highest; no `Level:` line is needed.

## Judged criteria (final mode)
- none: `c0613.md` lists `none` under `### Judged`, and the raft's `check.sh` holds no judged criterion.

Verdict: changes
