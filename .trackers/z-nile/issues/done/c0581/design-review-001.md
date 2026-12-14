# Review 001: c0581 (design mode)
Inputs: commit 27dcbf849 (`c0581.md`, `check.sh`, `guesses.md`, the five specs in `acceptance/`); capture d5bbc4c97 (`./zn capture c0581`, no marker); the owner's answers of 2026-12-09 (Q1 to Q3); `z-nile/tests/run.luau`, `z-nile/specs.luau`, `z-nile/check.sh`, `z-nile/lib/ac.sh`, `z-nile/lib/changed.luau`, `z-nile/go-parity.luau`, `z-nile/engine/watchcmd.luau`, `z-nile/engine/promoted.luau`, `z-nile/engine/preflight.luau`, `z-nile/engine/cmd/finish.luau`, `z-nile/engine/trace.luau`, `z-nile/engine/light.luau`, `z-nile/go/internal/host/settings.go`, `z-nile/go/internal/setup/setup.go`; `.cache/c0581-probe/`. No spec or gate was run for this review (another raft's gate held the machine's queue); `z-nile/check.sh --project z-nile --plan` and `lune run z-nile/affected` for each Touched path were (the counts in Affected specs are right).

### F1 [high] The one run that still runs the suite reports nothing for a red spec the map already covers
Where: Solution bullet 2, R14, Consequences named; `z-nile/engine/watchcmd.luau:927-947`, `:659-677`, `:1071-1077`
Evidence: When the net's full run is red, `runOnce` calls `applyRepairs`. For each failing spec it asks `extend` to add the landed sources to the spec's watch file, and `extend` returns false when the file already names them (`watch.render(paths) == watch.render(current)`). No defect is written, `applyRepairs` returns false, and `runOnce` prints `watch-net: nothing to do` and returns with no pass recorded. Today that path is the rare one: a spec the map covers was selected and run by the affected gate before the merge. Under the suspension it is the normal one: the affected gate selects the spec, the runner reports `SKIP`, the change lands, the net runs the spec with `ZN_LUAU_SPECS=run`, it fails, and the net says "nothing to do". Every later kick repeats that.
Critique: The capture keeps the net running so that a broken suite spec is still seen after landing. As designed, the suite runs and its red goes nowhere: no defect, no message outside the net's log, and `z-nile/watch-passed` just stops moving. The tempting fix is a sentence in zz-test telling people to read the net's log.
Consequences: A net that files a defect for a covered red spec needs a "one open defect" rule (the slow tier has one: `openDefect(dir, "slow-tier-red")`), a name per spec or one for the fast suite, and a decision on what the defect's `check.sh` runs (through `ac.sh`, so R13 makes it real). Several specs red on one commit must not file one defect each per kick.
Recommendation: Add a rule: when the net's full run is red and `applyRepairs` changed nothing, the net writes one defect naming the commit and every failing spec (the shape of `writeSlowDefect`, one open defect at a time, found by `openDefect`), commits and pushes it like the slow tier's. Spec cases in the netfix world: with a stub gate that prints a `FAIL` line for a spec whose watch file already lists the landed source files, the kick leaves a defect on the fixture's origin; a second kick with that defect open files none. Add `watch-net` defect handling to Consequences named and the zz-test paragraph. If the author holds that this is outside the capture: escalate to the user: (a) the net files the defect (about 60 lines in `watchcmd.luau`, two cases), or (b) the net stays as it is and the owner is told that a red suite spec after landing is reported only in the net's log.
Erred: z-design
Upstream: none

### F2 [high] The gate's forced guard specs, finish's preflight guards and promote-check's scanners stop running, and nobody ruled on that
Where: Design, `z-nile/check.sh` bullet 2 and Consequences named bullet 2; `z-nile/check.sh:398-413`; `z-nile/engine/preflight.luau:17-25` with `z-nile/engine/cmd/finish.luau:156-167`; `z-nile/engine/promoted.luau:64-92`; `z-nile/skills/zz-test/SKILL.md:146`
Evidence: Three places run guard specs whatever the watch map selects. (1) The affected gate adds `repo-fence`, `c0077/cache-paths`, `meta/architecture` and `meta/scanning-loops` when `z-nile/engine` changed. (2) `./zn finish` runs `scanning-loops`, `c0193/tree`, `c0077/cache-paths`, `repo-fence` and `gatequeue` as preflight steps through `z-nile/specs.luau`. (3) `./zn promote-check` and `./zn done` run `meta/architecture` and `c0049/spec-isolation` against the newly promoted copies. All are `tests/` paths, unchanged on the branch, so under R6 every one reports `SKIP` and exits 0. A branch that edits `z-nile/lib/fence.sh` or `z-nile/tests/lib/fence.luau` passes its gate without `repo-fence.spec.luau` running; a ticket's promoted specs land without `spec-isolation` ever reading them. zz-test says `repo-fence` "proves in every gate that the guards are on". The design names (1) and (3) and settles them with "(Q1: the whole suite)"; (2) is not mentioned. The question put to the owner described the suite as "the 8-10-minute affected run" and never said the repository guards' own specs were in it. `guesses.md` has no entry for it.
Critique: These specs are in those three places because a watch map or a selection once let a guard change through. Turning them off is a weakening of the repository guards, which the zz-review skill rates high and which is the user's call, not a reading of a ruling about run time. Their cost is not the problem the ticket solves: `repo-fence` is recorded at 3.5 s and `gatequeue` at 10.7 s in the main checkout's `z-nile/.cache/spec-durations.tsv`. The tempting answer is to quote Q1 again.
Consequences: If they keep running, three callers need the override for those specs only: `check.sh` (a second `run_specs` call for the guard list with `ZN_LUAU_SPECS=run`, so the rest of the selection still skips), `finish`'s preflight steps (the `specs.luau` call's environment), and `promoted.luau` (the architecture and isolation specs, and the cross-home isolation run). `check.sh` then has a code change, and `z-nile/engine/cmd/finish.luau` or `z-nile/specs.luau` and `z-nile/engine/promoted.luau` join Touched modules with their affected lists. If they skip, zz-test's "proves in every gate" sentence, the preflight's description and the promote-check text become false and must be restated, and AC6 must pin the new sentences.
Recommendation: escalate to the user: (a) the guard specs the gate, the finish preflight and promote-check force keep running while suspended (cost: their own run time on the runs that force them, measured by the author and quoted in the question; three callers pass the override; one AC2-style case per caller that a forced guard spec runs while a selected suite spec beside it skips); (b) they skip like the rest, recorded as a `Scope decision` line that names each list, with zz-test line 146 and the preflight text restated and pinned. Either way the Design lists the finish preflight among the runner's callers.
Lesson: z-design/accepted-risks-checked-and-decided
Erred: z-design
Upstream: none

### F3 [high] `lune run z-nile/go-parity` passes without running a spec
Where: Design, Facts the design rests on (the list of the runner's callers); `z-nile/go-parity.luau:331-360`; `z-nile/skills/zz-test/SKILL.md:21`
Evidence: `go-parity` starts `lune run tests/run -- <specs>` from home `z-nile` twice (the Luau form and the Go form), with only `ZN_SPEC_CACHE` and `ZN_GO_BIN` in the environment, and judges each form by its exit code. Every spec it is given is a `tests/` path. Under R6 each one reports `SKIP`, both runs exit 0, and it prints `go-parity: luau pass, go pass`. zz-test calls this command the "required pre-switch" check that a command behaves the same in Go as in Luau, which is the proof the port this suspension waits for is built on. It sets `ZN_SPEC_CACHE=off` so that nothing is reused, which shows the run is meant to be real. Run through a ticket's `check.sh` it is real (R13); run as zz-test writes it, it is empty. The design's list of who starts the runner does not name it, and `z-nile/go-parity.luau` is not in Touched modules.
Critique: A wrong Go port of a command passes its parity check for the whole length of the suspension. The tempting fix is a line in zz-test saying to prefix the command with `ZN_LUAU_SPECS=run`.
Consequences: Making `go-parity` real is a third case of "an explicit ask runs" beside G1 and G2, so it is decided with them (F4). The caller list must be a search someone can rerun, or the next caller is missed the same way: `grep -rn 'tests/run' z-nile zn scripts --include='*.luau' --include='*.sh' | grep -v '^z-nile/tests/'` gives `check.sh`, `specs.luau`, `watch-trace.luau`, `go-parity.luau` and `promoted.luau`, and `specs.luau` is started by `finish.luau` twice (preflight and the selection).
Recommendation: A new rule: both of `go-parity`'s runs start with `ZN_LUAU_SPECS=run` (its `runForm` environments). Add `z-nile/go-parity.luau` to Touched modules, run `lune run z-nile/affected` and the `tests/acceptance` grep for it, and add a case: in a fixture whose `origin/main` suspends, `go-parity` given a spec that fails when run exits non-zero (c0447's `go-parity.spec.luau` has the fixture). Replace the prose caller list in the Design with the search above and one line per caller saying whether it skips or runs.
Lesson: zz-test/no-vacuous-pass
Erred: z-design
Upstream: none

### F4 [high] G1 and G2 shrink the captured skip past the owner's ruling, as guesses
Where: `guesses.md` G1 and G2; Solution bullet 3; R7, R13
Evidence: The capture says the runner "reports each selected z-nile spec as `SKIP`". The owner's ruling narrowed that once: "Skip the whole z-nile suite under z-nile/tests/, but always run a ticket's own specs under .trackers/**/acceptance/ and .trackers/**/experiments/." R7 then runs suite specs under `z-nile/tests/` that the branch changed, and R13 runs every suite spec any ticket's `check.sh` names. Both are specs the ruling says skip. G2's cost is stated as "what those checks cost before the suspension" with no number, and `./zn finish` runs the ticket's `check.sh` at every layer.
Critique: Both guesses are reasoned and I think both are right, but a guess that makes a captured outcome smaller is not the designer's to make, and the owner answered this very question hours earlier without being shown these two cases. Leaving them for the approval walk means the specs are sequestered around a choice the owner may reverse.
Consequences: If the owner refuses G1, a ticket's edited suite spec skips, its trace row cannot be green, and the design needs another way for a branch to prove a changed spec (the override by hand, with the result recorded where `trace --check` reads it). If the owner refuses G2, AC3 and R13 go, and open tickets whose `check.sh` names suite specs pass those lines without running them, which the design must then say.
Recommendation: escalate to the user: put G1, G2 and F3's `go-parity` to the owner as one question with the measured cost of each (for G2, the run time of the suite specs named by the open tickets' `check.sh` files the guess lists), and record the answers as `Decided with the user` lines in Problem. Keep the rules and cases as they are if the answers match.
Erred: z-design
Upstream: none

### F5 [medium] R7 compares with the tip of `origin/main`, so a branch behind main runs specs it never touched
Where: R7; E2; `z-nile/lib/changed.luau:13-38`
Evidence: `git diff --name-only --no-renames origin/main -- z-nile/tests` lists every file that differs between the working tree and the tip of `origin/main`. On a branch one fetch behind a main that changed `tests/tooling/a.spec.luau`, that file differs, so the runner runs the branch's old copy of a spec the branch never edited. After a landing that touches many specs, every branch that has fetched and not yet synced runs all of them. The gate's own reader of "what the branch changed", `changed.files`, uses the merge base with `origin/main`, then the uncommitted changes, then the untracked files.
Critique: G1 promises "costs only the specs the branch touched". The rule as written costs whatever main changed since the branch forked, which is the queueing the ticket exists to remove, and it gives the repository two definitions of a branch's change set.
Consequences: With the merge base, a checkout with no merge base (a shallow clone, an unrelated history) has no readable change set, which R7's "unreadable runs everything" already covers but must name. The main checkout on `main` has an empty set, as today.
Recommendation: R7 reads the change set as `changed.files` does (the diff against `git merge-base HEAD origin/main`, the diff against `HEAD`, the untracked files), through that function if zz-arch allows the runner's library to require it, otherwise with the same three commands and a sentence saying they are the same rule. A failed `merge-base` makes the set unreadable. Add an AC2 case: after the fixture's `origin/main` gains a commit that edits `tests/old.spec.luau` and the branch does not have it, `old` still reports `SKIP`.
Lesson: z-design/exact-checks-compare-against-the-merge-base
Erred: z-design
Upstream: none

### F6 [medium] R7's fail-safe is pinned only on the pure function
Where: Test plan, `acceptance/suspend.spec.luau` "runs everything when the changed files could not be read"; `acceptance/runner-suspended.spec.luau`
Evidence: The only case for "either command failing makes the set unreadable: nothing is skipped" hands `changed = false` to `suspend.partition`. No case makes git fail in the runner. A runner that reads a failed `git diff` as an empty list passes AC1 and AC2 and, when the diff cannot be read, skips the branch's own changed specs with exit 0. R1's and R2's fail-safes do have end-to-end cases (no `origin/main`, a value it cannot read).
Critique: This is the fail-safe that keeps a ticket's own tests real, and it is decided at the runner's edge, where no case looks.
Consequences: The case has to break the diff while `git show origin/main:...` still works, in the fixture only, and put the fixture back for the cases after it.
Recommendation: Add an AC2 case in the `$TMPDIR` fixture: save `.git/index`, overwrite it with a few bytes of text (checked for this review in a throwaway repository: `git show origin/main:<file>` still exits 0 and `git diff` fails with `index file smaller than expected`), run `tests/old.spec.luau`, expect `ran old` and the stderr line `could not read which z-nile specs changed`, then write the saved index back. Name the case in the Test plan and in AC2.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: z-design
Upstream: none

### F7 [medium] AC6's first case pins the switch's exact text in a spec that is promoted into the suite
Where: `acceptance/docs.spec.luau:19-22`; AC6; R15; `z-nile/go/internal/setup/setup.go:545-551`, `z-nile/go/internal/host/settings.go:118-135`
Evidence: The case expects `z-nile/settings.toml` to be exactly `[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\n`. After `./zn done` it lives in `z-nile/tests/acceptance/c0581/`. Two supported events turn it red. (1) The owner removes the line, which is the capture's way to end the suspension: the removal's own gate skips the spec (main still suspends), it merges, the suite is on again, and the next full run and the net fail on this case. (2) Anyone re-runs `zn init`, the flow R15 exists to keep safe: `PlanApply` writes the file from `FormatSettings`, which adds `project`, `gitignore` and `[test] command`, so the text differs while the switch is still on.
Critique: The spec pins a state the owner is meant to change, so ending the suspension breaks main. The tempting fix is to loosen the match to "contains the `[gate]` line", which still fails at (1).
Consequences: The proof that this ticket commits the switch has to live where it is not promoted, and the promoted case has to hold whatever the switch says. The zz-test phrases AC6 pins ("only the owner removes") also describe the suspended state, so the end of the suspension needs a chore that rewrites them and names this spec on its `Overrides:` line; zz-test should say so where it says who ends it.
Recommendation: Split the criterion. A `check.sh`-only line (not a spec) compares the committed file with the exact text. The promoted case asserts what stays true in both states: the file, when present, gives no error from `suspend.parse` and says `mode = "in-repo"`. Add to the zz-test paragraph that ending the suspension is the line's removal plus a chore for the texts, naming `tests/acceptance/c0581/docs.spec.luau`.
Erred: z-design
Upstream: none

### F8 [medium] The Test plan names a case the spec does not have
Where: Test plan, the `runner-suspended.spec.luau` line; `acceptance/runner-suspended.spec.luau:346`
Evidence: The Test plan lists `AC2: only origin/main's switch suspends: not the working tree's, not a missing origin/main`. The spec's case is `"AC3: only origin/main's switch suspends: not the working tree's, not a missing origin/main"` (the `it(` call is wrapped over two lines; the other eight cases say AC2). `./zn check-design c0581` exits 0 and prints nothing, so it does not catch this.
Critique: `./zn trace --check` matches a row's case by its exact title in `results.txt`, so a row written from the Test plan fails "did not run green", and the title credits the case to the `ac.sh` criterion. The spec is sequestered once prep merges.
Consequences: none
Recommendation: Rename the case to `AC2: ...` in the spec now, and compare every Test plan case name with the specs' `it(` titles (wrapped calls included) before the next round.
Erred: z-design
Upstream: none

### F9 [medium] E4 is marked `run` and did not run, and its leftover switch file sits untracked in the prep worktree
Where: Unknowns & experiments E4; Chore checklist "Confirmed overrides"; `## Verification log`; `.cache/c0581-probe/e-settings.log`; `git status` in the prep worktree
Evidence: E4 says "Result: see the Verification log entry of prep". The Verification log holds only its template comment. The probe's log holds ten lines, all `gate: waiting for another gate on this machine` up to `still waiting 540 s`, and no spec line: the run never started. The checklist still says the five specs "were run with the file present (E4)". `git status --short` shows `?? z-nile/settings.toml` with the switch in it. The method also could not answer the question: the f0483 `init-*` specs build fresh `git init` repositories and a copy of `z-nile/go` (`init-modes.spec.luau:163-178`), and the two `cmd-dispatch` specs write their own fixture file, so none reads the checkout's copy.
Critique: `Overrides: none` rests partly on a run that did not happen. The untracked file is worse: a prep commit made with `git add -A` puts the owner's switch on main from the prep pull request, before the ticket is approved, while Go's `ParseSettings` still refuses `[gate]` (`settings.go:51`), so `zn init` in this repository would fail at `LoadStateContext` (`setup.go:311-313`).
Consequences: The question worth answering is who reads the committed file once it is on main: Go's setup, `front.go:256` (only when `main.luau` is missing), and every fixture that clones or copies the tree, whose `origin/main` then carries the switch (covered by R12 only while the variable is inherited).
Recommendation: Delete the untracked `z-nile/settings.toml` from the worktree before any commit. Restate E4 as `read` with the lines above as its evidence, or run it in a fixture and record the output, and correct the checklist line. Add a `Phase 1` entry: the specs that clone the real tree and start a runner in the clone (found by a search the entry quotes) are green under `ZN_LUAU_SPECS=run` once `origin/main` carries the switch.
Erred: z-design
Upstream: none

### F10 [medium] No recorded guard-scan dry run of the specs at their promoted place, and no recorded `./zn check` or `promote-check`
Where: Unknowns & experiments (E1 to E7); `acceptance/runner-suspended.spec.luau:77-98`, `acceptance/go-settings-gate.spec.luau:15-135`
Evidence: The Unknowns record no run of `tests/tooling/repo-fence.spec.luau` with the five specs copied to `z-nile/tests/acceptance/c0581/`. The specs carry the kinds of text the scan reads: literal `--git-dir` and `--work-tree` strings, a `user.email=` setting, an embedded Go test file, and an environment table with `HOME`, `GOFLAGS` and `XDG_CONFIG_HOME`. Nor does the document record that `./zn check c0581` fails for the right reasons (assertions and the missing `@tests/lib/suspend`, not bash errors) or what `./zn promote-check c0581` said. E6 says "prep checks it fails for the right reason" with no command or output.
Critique: A name the scan refuses turns the gate red only when `done` promotes the spec, after the build is finished and the spec can no longer be edited.
Consequences: Under the suspension the scan itself would be skipped at that point (F2), so the dry run in prep is the only time it reads these files before the net does.
Recommendation: Run the dry run as the lesson describes (a throwaway clone under `$TMPDIR`, the specs copied to the promoted folder, `repo-fence.spec.luau` green, then red with a guarded name put back), and `./zn check c0581` and `./zn promote-check c0581`, each through the gate queue, and record the commands and results as `run` entries. Repeat after the spec edits this review asks for.
Lesson: zz-test/dry-run-promoted-specs-under-the-guard-scan
Erred: z-design
Upstream: none

### F11 [medium] The switch and its reader can be changed by an easy ticket
Where: Solution bullet 1 ("which no agent or check does"); Chore checklist "Guards"; `z-nile/engine/light.luau:31-60`
Evidence: The only thing that keeps an agent's pull request from adding or removing the line is the Tier 3 sentence in zz-rules. The repository has a list for exactly this, `light.PROTECTED` ("the files that protect the repository and the pipeline: a change to any of them is never light"), which names `.models.toml`, `z-nile/check.sh`, `z-nile/tests/run.luau` and `z-nile/lib/ac.sh`. Neither `z-nile/settings.toml` nor the new `z-nile/tests/lib/suspend.luau` is on it, so a ticket marked easy can edit the file that decides whether main's specs run, or the module that reads it.
Critique: Reading the switch from `origin/main` stops a branch suspending itself; it does nothing once the branch merges. A sentence in a skill is the weakest guard the repository has for a file the capture says only the owner changes.
Consequences: Adding two paths to `light.PROTECTED` puts `z-nile/engine/light.luau` in Touched modules, and a promoted spec may pin that list (f0507's AC7 reads `light.PROTECTED`): run `lune run z-nile/affected -- z-nile/engine/light.luau` and the `tests/acceptance` grep, and name any spec that turns red on `Overrides:`.
Recommendation: Add `z-nile/settings.toml` and `z-nile/tests/lib/suspend.luau` to `light.PROTECTED.files`, with a case that a change set holding either is not light, and the override check above.
Erred: z-design
Upstream: none

### F12 [low] AC6's gate case is titled for the Go stages and asserts none
Where: `acceptance/docs.spec.luau:24-34`; AC6; Solution bullet 2
Evidence: The case "the gate still plans its format, lint, type and Go build stages for z-nile" looks for `format: `, `lint: `, `types (Lune): ` and `specs: z-nile, from z-nile`. `z-nile/check.sh --project z-nile --plan` prints `go build: znlive` today, and `--full` adds the `go format`, `go vet` and `go test` lines; the case reads neither. The captured "still runs and blocks on ... go build/go vet/go test" has no check of its own.
Critique: The title promises more than the assertions hold.
Consequences: none (AC5 already needs a usable Go on the machine)
Recommendation: Assert `go build: znlive` in the affected plan, and the three Go lines in `--full --project z-nile --plan`.
Erred: z-design
Upstream: none

### F13 [low] R15 does not say what `zn init` does with the line when the tracker mode changes
Where: R15; `z-nile/go/internal/setup/setup.go:590-640`
Evidence: For the separate and local modes `PlanApply` deletes `z-nile/settings.toml` and writes `.trackers/settings.toml` from the same body. With "copies `cur.LuauSpecs` into the file it writes", the `[gate]` line moves to a file the runner never reads and leaves the one it does. AC5 covers the in-repo mode only.
Critique: That is a second way the suspension ends, which the capture does not name.
Consequences: none
Recommendation: State the rule per mode (the line is written only to `z-nile/settings.toml`; a plan that deletes that file while `LuauSpecs` is set says so in its steps) and add one Go case for a mode change.
Erred: z-design
Upstream: none

### F14 [low] R10's child is never a full run, which is right and unsaid
Where: R10; `z-nile/tests/run.luau:320`, `:1166-1173`
Evidence: The child gets the left files as arguments, so `fastFull` is false and a full run under the suspension never drops duration lines. That is the correct result (dropping by the files left would erase the duration of every skipped spec), but the design does not say it.
Critique: An executor who notices that a full run stopped pruning may "restore" it.
Consequences: none
Recommendation: One sentence under R10: a run with skipped files never prunes `spec-durations.tsv`.
Erred: none
Upstream: none

Verdict: changes
