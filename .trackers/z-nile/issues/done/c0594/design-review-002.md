# Review 002: c0594 (design mode)
Inputs: prep commit 25120de1c (round 1 answered): `design-review-001.md`, `design-refute-001.md`, and what the answers changed in `c0594.md`, `check.sh`, `guesses.md`, `harvest.md`, `acceptance/port_golden_test.go`, `port_cases_test.go`, `port_cases_run_test.go`, `acceptance/folded-specs.txt` and the 74 goldens. Also read: the 22 folded specs' pinned files, `z-nile/lib/fence.sh`, `z-nile/lib/ac.sh`, `z-nile/lib/git-hooks/reference-transaction`, `z-nile/lib/cpu.sh`, `zn`, and the option reads of each Luau original.

This round only checks the answers. What I ran:
- `./zn run --time 1500 -- env ZN_PORT_AGAIN=1 ZN_PORT_CAPTURE=<checkout> ZN_PORT_GOLDEN=<acceptance> go test -count=1 -timeout 1500s -v -run '^TestPortGolden$' port_golden_test.go port_cases_test.go port_cases_run_test.go` (E2's command): 74 of 74 cases pass against the Luau original in 39.6 s, none skipped, and `git status --short` of this checkout is empty afterwards.
- The same files with `-run 'TestPortGolden/every'` and no capture: the option-coverage subtest passes on the 74 goldens. `gofmt -l` and `go vet` on the three files are clean.
- The 22 lines of `folded-specs.txt` against the files where they lie today (`active/c0553`, `c0554`, `c0555`, `c0556`): 22 match, 0 differ.
- `./zn lessons --check`: ok.

I did not run `./zn check c0594`: today's tree has no Go form of 20 commands, so it is red by design (E3), and its AC7 cannot be green before the build (E7).

## Round 1 answers
- F1: accepted. `portWords` holds every option the originals read from their own command line: I compared it with each original's `opts[...]` reads and argument loops and with the usage text in `engine/main.luau`, and found none missing. The options `dispatch` passes to itself inside a chain (`--description`, `--for`, `--before`) are not in the usage text and are rightly left out. The goldens run each listed word, most with exit 0. AC7 runs the 22 folded specs, pinned by checksum, and promotion moves them with `git mv`, so the checksums hold after `c0553` lands. A closed ticket keeps its folder (zz-rules, Paths), so `folded()` still finds the specs of `c0554` and `c0555` after G9. I read the hygiene and front-door specs of the four tickets for a case this design contradicts and found none; E7 says honestly that their agreement is not shown until they run, and A6 tells the builder to stop if two disagree.
- F2: accepted. Option (a) is in A1, and `sync-land.spec.luau` uses exactly the names A1 keeps, plus `KickOptions`, `CPUSpecDefault` and `NoPassLimitSeconds`, which AC7 holds because the spec is a gate now. `Overrides: none` is true.
- F3: accepted. `TestPortBothForms` passes `-O`, puts the recording `open` and `xdg-open` first on `PATH` and fails when their log exists.
- F4: accepted, the partial refutation too. `env()` passes the fence's `GIT_CONFIG_*` through when `PICKMAN_FENCE_HOOKS` is set, and the hook those entries name refuses every ref update in the real repository except a fetch under `refs/remotes/`. That hook is the guard, so a before-and-after comparison of every ref would add only a flaky failure when another worktree moves a branch. The reason the answer and the Design give for it is wrong, though (F2 below).
- F5: accepted. G9 and G10 are in `guesses.md`; the close order (`c0555`, then `c0554`) is the one `./zn close` allows, since `c0555` depends on `c0554`. Step 1's command does not show what it is asked to check (F1 below).
- F6: accepted. `watch-kick/starts-nothing` runs under a 600 s limit and holds the original's answer; `./zn` lowers the limit to 1800 s, so `off-and-on` runs under `./zn check`; the two causes of the lost failure are named and fixed, and my run of E2's command passed.
- F7: accepted. R13 to R20 are sentences, each of R1 to R19 has a named test in the Test plan, and the 28 names in `check.sh` are the 28 of the Test plan. R20 is the front door, which the goldens and AC2 run from outside.
- F8: accepted.
- F9: accepted. The command in the document is the one I ran.

### F1 [low] Step 1 asks whether two tickets are closed with a command that does not say
Where: Implementation steps, step 1; Chore checklist, Existing work (G9).
Evidence: `./zn find c0556` prints `.trackers/z-nile/issues/c0556` for a closed ticket, and `./zn find c0554` prints `.trackers/z-nile/issues/c0554` for a prepared one: a closed issue stays in its backlog folder (zz-rules, Paths). `./zn status c0556` prints `closed` and `./zn status c0554` prints `prepared`. Round 1's Recommendation for F5 named `./zn find`, and the answer copied it.
Critique: The stop that prevents a double build rests on output that is the same in both cases. A builder will most likely read the `status:` line itself, which is why this is low.
Consequences: none
Recommendation: In step 1, write `./zn status c0554` and `./zn status c0555`, and stop unless each prints `closed`.
Erred: zz-review
Upstream: none

### F2 [low] The Design says `ac.sh` has a tripwire that watches the shared refs; it has none
Where: Design section 4, the `TestPortBothForms` bullet ("`ac.sh`'s own tripwire watches the shared refs"); `design-refute-001.md`, F4.
Evidence: `grep -n tripwire z-nile/lib/ac.sh z-nile/lib/fence.sh` prints nothing. The tripwire is the spec runner's (`z-nile/tests/run.luau`, `tests/lib/fence.luau`), and a `check.sh` is not run by it. What protects the shared refs while the Go binary runs in this checkout is `z-nile/lib/git-hooks/reference-transaction`, which `fence.sh` sets through `core.hooksPath` and which `env()` now passes on.
Critique: Section 4 is written for whoever reviews a later change to the three Go files, which the gate's scans do not read. That reader is told a guard exists that does not, and is not told that the hook's pass-through in `env()` is the one thing between a wrong Go command and a moved branch.
Consequences: none
Recommendation: Replace the clause with the real guard: other branches are not compared because another worktree may move one meanwhile, and the fence's `reference-transaction` hook, which `env()` passes to every command, refuses a ref update in this repository.
Erred: z-design
Upstream: none

### F3 [low] Two guesses the owner reads at approval no longer say what the Design does
Where: `guesses.md`, G2 and G5; Design A2 and section 3.
Evidence: G5 says the commands "are wired in cmd/zn through one file, wave_rest.go". After the answer to F1 the Design has three files (`wave_b4.go`, `wave_d1.go`, `wave_d2.go`) and no `wave_rest.go`. G2 says "57 goldens"; there are 74. G7 and G8 record what replaced G3 and G4; nothing records the change to G5.
Critique: The approval walk shows the guesses, so the owner is asked to approve a file name the builder will not write.
Consequences: none
Recommendation: Record one more guess with `./zn guess` that changes G5 (the folded designs' three front-door files are kept, for the reason G7 gives) and gives the present count of goldens.
Erred: z-design
Upstream: none

Verdict: approve
