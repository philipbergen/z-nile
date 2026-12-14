# Review 001: R0287 (final mode)
Inputs: ddbbd27ad (layer commit 4c064dc63), `git diff origin/main...HEAD` (53 files), c0549.md, its check.sh, acceptance specs, guesses.md, mutants.md, the captures of c0549 and c0548, trace.md (filled; `./zn trace R0287 --check` passes)

### F1 [low] AC5's PASS ran only two of its six spec files, and the verification log does not say so
Where: .trackers/z-nile/issues/active/c0549/c0549.md:146, .trackers/z-nile/issues/active/c0549/check.sh:77
Evidence: AC5's own command prints `SKIP tests/acceptance/c0111/skill-docs.spec.luau: z-nile Luau specs are suspended`, the same for `c0114/docs`, `c0120/docs` and `tooling/light-path`, then `skipped 4 of 6 spec files`; only the two overridden specs run. So six of the eight cases AC5 names did not run, and `./zn check c0549` still says 9/9. The log says suspended specs "were skipped" in general, and not that AC5's evidence is among them. The claim itself is true: I ran the four with `ZN_LUAU_SPECS=run`, and they pass (skill-docs 5, c0114/docs 6, c0120/docs 7, light-path 27, 0 failed).
Critique: a reader of the log takes AC5 as proven by the run it cites. The tempting fix is to set `ZN_LUAU_SPECS=run` in check.sh, which is sequestered and may not be edited here.
Consequences: none for the code. The suspension is the owner's setting (c0581) and stays; a missing skill or home check.sh is also caught by AC4 and AC1, which do run.
Recommendation: add one line to the Verification log: AC5's four suspended files, run with `ZN_LUAU_SPECS=run`, with the counts. No spec or check.sh change.
Erred: zz-execute
Upstream: z-design

### F2 [low] Three of the added list entries have no test that fails without them, and mutants.md does not say so; the Go choice has no guess
Where: z-nile/go/internal/cmd/deliveryutil/recording.go:116, z-nile/go/internal/cmd/deliveryutil/checkpaths.go:56, z-nile/tests/lib/speccache.luau:83, .trackers/z-nile/issues/active/c0549/mutants.md:3
Evidence: in a scratch clone I deleted all three entries at once. `go test ./internal/cmd/deliveryutil/` stayed ok, and the three acceptance specs and `tooling/speccache-regressions.spec.luau` stayed green (12 passed, 0 failed). mutants.md lists 11 of 11 killed and no survivor. Adding the two Go entries is a judgement call made after the design (which says in E7 that the Go engine has no such list); it is recorded in the Verification log, but not in guesses.md, and the Go files are not under Touched modules.
Critique: the entries are right, and none is live today: `nativeGoCommands` has neither `check` nor the watch commands, and the speccache list is only the fallback when no registry is read. The gap matters when the port goes live: G6 promises that the next registered game fails the gate until it joins the lists, and that holds for the Luau lists only.
Consequences: a Go test that reads z-nile/projects.toml and requires each game home in both maps would extend G6's rule to the port. It needs the same definition of a game home as the acceptance specs (a registered project with a game-design.md or default.project.json), and it goes red for the next game, as intended.
Recommendation: record the Go entries with `./zn guess c0549`, and add the three surviving mutants to mutants.md with the reason (not live, fallback only). Either add the small Go test described above in this layer, or say in that mutants.md row that the port's own cutover proves parity.
Erred: zz-execute
Upstream: none

## Code checks
- **Correctness**: pass. I ran `./zn check c0549` (9/9), `z-nile/check.sh --affected` (GATE PASSED, 85.6 s), and 28 z-nile spec files with `ZN_LUAU_SPECS=run`: 180 passed, 2 failed. Both failures are `c0114/classified.spec.luau`, "two rafts share the slug switch-to-arcade-travel: R0259, R0205": two pickman rafts that this branch does not touch. Not a finding here.
- **Sequestration**: pass. The only entry is `A acceptance/watch.txt`, which `./zn finish` generates from the layer's sources (lesson zz-review/finish-watch-is-generated). No check.sh or acceptance spec changed.
- **Weak tests**: the pathlint and watchmap specs read the homes from the real registry and assert a positive and a negative per home; the registry spec reads text. See F1 and F2 for what is not exercised.
- **Design adherence**: Design 0 to 5 are all in the diff. The home's files are asteroids's renamed (I diffed each one); the skills differ from asteroids's only where G5 says. Both deviations are in the Verification log.
- **Scope**: every captured outcome of c0549 and c0548 is delivered, and the one-layer form is the user's quoted Scope decision. `artillery/game-design.md` matches the approved copy byte for byte.
- **Architecture rules**: pass. Logic is empty, the deps block has no edge, the place maps the library as its siblings do, and the fog sentence agrees with the design.
- **Performance**: nothing runs per frame or per tick.
- **Repository safety**: pass. The specs that write do so in `trackerfix` fixtures; the new check.sh only calls the gate; no guard file changed. The lint's new prefix makes it report more, never less.
- **Everything in the first round**: the whole diff was read.
- **Lessons**: the raft added none. Neither finding repeats one that the searches returned.
- **ruling line**: the diff adds no `shipped:` line.
- **Bounded commands**: no script in the diff starts an unbounded process. Experiments E2, E3, E6 and E7 are recorded as run through `./zn run`; E1 is a short copy script and E5 a `./zn` command.
- **Overrides**: pass. The two promoted specs changed, `c0114/registry` and `c0120/old-roots`, are the two named, each with its marker. The narrowing is sound: artillery never had a `<name>/.tracker` root.
- **Mutants**: I re-ran five rows in a scratch clone (GAME_HOME, PREFIXES, deploy paths-ignore, `artillery/.tracker` added to retired, `snake/.tracker` dropped) and all were killed on the named case. See F2 for the rows that are missing.
- **Simplification**: nothing to remove.

## Design judged here
c0549 is `normal` and has no design review, so I judged its design. It is enough for the ticket: the scaffold and the lists were prototyped, the overrides are named and each guess has its reason. E7's "the Go engine has none" was true when written and c0523 made it stale; the builder caught that. The app mock's project list (z-nile/app/index.html:3752) also leaves artillery out, but it is mock data, and f0482's design replaces it with the registry's projects. No higher level is needed.

## Judged criteria (final mode)
none: the ticket has no Judged criterion.

Verdict: approve
