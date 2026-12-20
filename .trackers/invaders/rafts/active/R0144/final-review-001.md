# Review 001: R0144 (final mode)
Inputs: `origin/main` `6179c5bb1` (merge base), top layer's finish commit `430fe5c18` (`f0217: Invaders two players`), `HEAD` `376f05829` (`R0144: trace skeleton`); `git diff origin/main...HEAD` (30 files, +2,257); `invaders/src/shared/Logic/{Formation,Barriers,Mystery,Classic,TwoPlayer}/init.luau`, `Classic/Rng.luau`; `invaders/tests/unit/{Formation,Barriers,Mystery,Classic,TwoPlayer}/*`; `R0144.md`, its `check.sh`, `harvest.md`, `review-001.md`, `refute-001.md`, `design-review-001.md`; `f0216.md`, `f0217.md`, their `check.sh`, `acceptance/*.spec.luau`, `results.txt`, `design-review-001.md`, `design-refute-001.md`; `./zn capture f0216`, `./zn capture f0217`; `invaders/.tracker/game-design.md`, `invaders/.tracker/architecture.md`.

### F1 [high] The project gate fails on the stack: layer 2's unit specs break the format, lint and type stages, so the raft's RC0 is red
Where: `invaders/tests/unit/Classic/classic.spec.luau:48-60` (the "sanitizes nil, non-table, and junk inputs" case) and `:50`, `:53`; `invaders/tests/unit/TwoPlayer/twoplayer.spec.luau:58` and `:71-86`; both added in `430fe5c18` (f0217's layer). Against `R0144/check.sh:8` (RC0: `z-nile/check.sh --project invaders --affected`) and `f0217.md:401` (Implementation step 8: "`invaders/check.sh --affected` green").
Evidence: `z-nile/check.sh --project invaders --affected` on `HEAD` `376f05829` exits 1 with three stages FAILED:
- format (`stylua --check`): `twoplayer.spec.luau:71` (the `it("reports phaseOf ..."` line is over the column limit and must be split) and `classic.spec.luau:50,53` (redundant parentheses around `"junk" :: any` and `"yes" :: any`).
- lint (`selene`): `twoplayer.spec.luau:58:14: error[unused_variable]: td0 is defined, but never used`.
- types (`luau-lsp analyze`, `invaders/tests`): ten `TypeError: Expected this to be 'number', but got 'boolean'` at `classic.spec.luau(48|51|54|57|60, 18 and 37)`: `t.expect({ m1, f1 }).toEqual({ 0, false })` builds a mixed table the checker infers as `{ number }`.
The build stage passes; the spec stages do not run after a failed static stage. `./zn check f0216` (8/8) and `./zn check f0217` (7/7) pass, because they run the specs only. `f0217.md:407` records "`z-nile/check.sh --affected` (GATE PASSED)" on 2026-11-27; the static failures are in lines that record names, so either that run did not cover them or the cases were edited after it.
Critique: the raft's exit criterion RC0 is unmet, and a hand merge would land a red gate on main for every later invaders change. The tempting fix is to run `stylua` and drop `td0`, leaving the type errors, or to cast each table to `any`, which hides what the assertion compares.
Consequences: renaming or splitting a case changes the names recorded in f0217's `results.txt`, which `trace.md` cites (`twoplayer.spec.luau:6` only; the reformatted case at `:71` is not cited), so the trace's case cells must still match after `./zn finish f0217` rewrites `results.txt`; a reformat that moves lines moves the cited line numbers in `trace.md`.
Recommendation: on layer 2, run `stylua` over the two unit specs; replace the unused `td0` with `_`; compare the sanitize results field by field (`t.expect(m1).toBe(0); t.expect(f1).toBe(false)`) instead of as one mixed table; rerun `z-nile/check.sh --project invaders --affected` until every stage is green, record that run in f0217's Verification log, re-finish f0217 (`./zn finish f0217`), and refill `trace.md` on the new finish commit (`./zn trace R0144 --check` green).
Lesson: zz-execute/a-builder-runs-every-static-step-and-guard-before-reporting
Erred: zz-execute
Upstream: none

### F2 [medium] A config handed to `Classic.new` is only half used: the wave's start, the revive, the aliens' reload and the match's wave pause read `Classic.CONFIG` instead
Where: `invaders/src/shared/Logic/Classic/init.luau:107-110` (`waveDepth` reads `Classic.CONFIG`), `:113-121` (`reloadTicks` reads `Classic.CONFIG.reload`), `:127` (`startWave` calls `Classic.waveDepth(g.wave)`), `:291` (`alienFire` calls `Classic.reloadTicks(g.score)`); `invaders/src/shared/Logic/TwoPlayer/init.luau:420` (`g.timer = CLASSIC.waveClearTicks`). Against `f0217.md:73` (`Classic.new(seed, config?)`), `f0217.md:82` ("`Classic.startWave(g)` -- the wave's start, as f0216 defines it, from g.config and g.wave") and `f0217.md:187` ("the solo numbers are Classic's, read through `pair`/`lone`").
Evidence: a bounded probe (`./zn run --time 30 -- lune run <scratch>/probe1.luau`) with `cfg = table.clone(Classic.CONFIG)`, `cfg.firstDepth = 96`, `cfg.reload = { { score = 0, ticks = 5 } }`, `g = Classic.new(1, cfg)`: `g.formation.d` is 96 (`Classic.new` reads `c.firstDepth`, line 158), the first `AlienFire` comes on tick 48 (the default table's 48, not 5), and after `g.phase = "gameover"; Classic.revive(g)` the formation restarts at `d = 120`, not 96: one run, two different starting depths for wave 1. A second probe (`probe2.luau`) with a `TwoPlayer` config whose `pair.waveClearTicks` and `lone.waveClearTicks` are 30 clears the wave with `timer = 120`. Every field of `Config` that these four places read (`firstDepth`, `waveCycle`, `formation.rowStep`, `reload`, `waveClearTicks`) is silently ignored on a custom config. No spec sees it: `TwoPlayer.CONFIG.pair` and `lone` copy those numbers from `Classic.CONFIG` unchanged, and `tests/unit/Classic/classic.spec.luau:132-154` checks `startWave` against `Classic.waveDepth(2)` on the default config, where both sources agree.
Critique: the config parameter is public API that f0217 introduced so the two-player game can tune runs by data (f0217.md Maintainability); a later tuning of `pair` or `lone` (a shorter reload for the pair, a different first depth for the doubled field) would change some rules and not others, with every spec green. The tempting fix is to inline `g.config.firstDepth - ...` in `startWave` only, which leaves `reloadTicks` and the match's wave pause on the old source and keeps two public functions that answer for a config nobody passed.
Consequences: `Classic.waveDepth(wave)` and `Classic.reloadTicks(score)` are called with one argument by f0216's sequestered acceptance specs (`shots.spec.luau:221-229`, `waves.spec.luau:149,264,278,283`, `barriers.spec.luau:91`, `mystery.spec.luau:26`, `lives.spec.luau:120`), which may not change, so the one-argument form must keep answering for `Classic.CONFIG`. `TwoPlayer`'s `Config` has no `waveClearTicks` of its own, so the match must pick one of its runs' configs for the pause (both are equal today).
Recommendation: give both functions an optional config, `Classic.waveDepth(wave, config?)` and `Classic.reloadTicks(score, config?)`, defaulting to `Classic.CONFIG`; pass `g.config` from `startWave` and `alienFire`; have `Classic.new` start wave 1 through the same `waveDepth(1, c)` so the two can never disagree; read the match's pause from `g.config.pair.waveClearTicks` (or add `waveClearTicks` to `TwoPlayer.Config`, a design change to record in f0217's Design). Add unit cases in `tests/unit/Classic/classic.spec.luau` with a config whose `firstDepth`, `waveCycle`, `formation.rowStep` and `reload` all differ from `Classic.CONFIG`: wave 1's depth from `new`, from `startWave` at wave 1 and wave `waveCycle + 1`, and after `revive`, all equal to the config's; the first `AlienFire` on the config's reload tick; and a `tests/unit/TwoPlayer/twoplayer.spec.luau` case whose pair config has a different `waveClearTicks`, asserting the match's timer. Rerun `./zn check f0216` and `./zn check f0217` (the one-argument calls must stay green).
Lesson: zz-test/pin-call-site-arguments
Erred: zz-execute
Upstream: z-design

### F3 [low] `TwoPlayer.new` adds 1 to the seed before it is made a whole finite number, so some seeds give both players the same generator
Where: `invaders/src/shared/Logic/TwoPlayer/init.luau:218-227`; against `f0217.md:62` (prep choice 10: "player 2's run is seeded from the match's seed plus one") and `f0216.md:147` (a NaN or infinite seed counts as 0).
Evidence: the bounded probe above: `TwoPlayer.new(0/0)` gives `sides[1].run.rng == sides[2].run.rng == 1`; `TwoPlayer.new(2^53)` gives `8388609` for both (`2^53 + 1 == 2^53` in doubles). Both groups then pick their random columns from the same sequence, so the two halves of the match fire in lockstep. `math.huge` behaves like NaN.
Critique: the adapter (f0218) passes the seed; a bad or huge one is unlikely but not refused anywhere, and solo turns every such seed into a valid one. The tempting fix is to special-case NaN only.
Consequences: Logic may not require `Classic/Rng` (pickman-arch rule 4: a feature only through its `init`), so the normalisation is either repeated in TwoPlayer or exposed by Classic.
Recommendation: normalise in `TwoPlayer.new` before adding 1: a seed that is not a finite number with `math.abs(seed) < 2^53` counts as 0, else `math.floor(seed)`; then `s` and `s + 1` differ and stay different modulo the generator's period. Add a `tests/unit/TwoPlayer/twoplayer.spec.luau` case: for `0/0`, `math.huge`, `-math.huge` and `2^53`, `sides[1].run.rng ~= sides[2].run.rng`, and the match is the same as `TwoPlayer.new(0)` for the non-finite ones.
Erred: zz-execute
Upstream: z-design

### F4 [low] `TwoPlayer.phaseOf` throws on an unknown player, where `revive` and `retire` refuse one
Where: `invaders/src/shared/Logic/TwoPlayer/init.luau:103-106`; against `f0217.md:175` ("`revive` and `retire` refuse an unknown player (`sides[p] == nil`)") and `f0217.md:107`.
Evidence: bounded probe `probe2.luau`: `pcall(TwoPlayer.phaseOf, TwoPlayer.new(1), 3)` returns `false, "TwoPlayer:105: attempt to index nil with 'out'"`, while `revive(m, 3)` and `retire(m, 3)` return false.
Critique: f0218's adapter and f0219's boards ask `phaseOf` for each seat; a seat index from a stale or empty party crashes the server's step loop instead of answering. The tempting fix is to return `"out"`, which an adapter could read as "this player left".
Consequences: the return type `SidePhase` has no "unknown" value; adding one is a Design change.
Recommendation: answer `"out"` for `sides[p] == nil` (an unknown seat plays no part, which is what "out" means to every caller listed in f0217.md:171) and record it in f0217's Design beside the refusal line; add the case to the unit spec's "rejects unknown players" case (`phaseOf(m, 0)` and `phaseOf(m, 3)`).
Erred: zz-execute
Upstream: z-design

### F5 [low] TwoPlayer allocates fresh tables inside its per-unit shot loop and clones every event each tick
Where: `invaders/src/shared/Logic/TwoPlayer/init.luau:298` (`for _, target in { { p, shot.x, shot.d }, { o, ox, od } } do`, built at every unit of every shot), `:115-124` (`tag` clones each Classic event), `:396`, `:433`, `:452` (a new `evs` per player per step).
Evidence: with both shots in flight that is 2 shots × 4 units × 3 tables = 24 tables a tick from line 298 alone, plus one clone per event and up to six `evs` tables: a few thousand short-lived tables a second per match at 60 Hz, on a server that runs one match per pair (Code mode Performance: per-frame allocations). Solo `Classic.step` allocates only its `events` list.
Critique: E3's bench (3.8 µs a tick) shows the cost is small today, so this is a garbage-pressure trap rather than a defect. The tempting fix is to hoist one shared `targets` table, which still rebuilds its rows.
Consequences: none beyond the code; `tag` must keep setting `player` (and `shooter`) on every event, which the acceptance specs pin.
Recommendation: replace the two-element loop with a local function `hitGroup(q, x, d)` called twice; let `tag` set `player`/`shooter` on the Classic events in place (they are fresh tables made this tick) and append them, instead of cloning; reuse one `evs` buffer per step (clear with `table.clear`). Rerun f0217's E3 bench to record the new cost.
Erred: zz-execute
Upstream: none

### F6 [low] Unit specs: two unbounded loops, and three cases weaker than their names
Where: `invaders/tests/unit/Mystery/mystery.spec.luau:14` and `:22` (`while Mystery.tick(m, 10) ~= "leave" do`); `invaders/tests/unit/TwoPlayer/twoplayer.spec.luau:61-68`; `invaders/tests/unit/Classic/classic.spec.luau:101-110`.
Evidence: the two `while` loops have no bound: a ship that never leaves (a sign mistake in `Mystery.tick`) hangs the unit spec instead of failing it, where the acceptance spec's `untilChange(m, 55, 5000)` (`f0216/acceptance/mystery.spec.luau:30`) fails at its limit. The flyer "after turn" case asserts only `ad0 ~= fly.lane`, so a flyer that turns the wrong way (away from its own player) passes. "moves bombs and detects cannon hits and misses" has no miss: its first bomb leaves below the base line at `x = 0`, and no bomb passes one unit beside the cannon's half-width.
Critique: these cases are the unit tier's own record for AC8/AC7 (f0216.md:309, f0217.md:274); the acceptance specs cover the same rules, so nothing is unproven today, but the unit specs would not catch a regression on their own. The tempting fix is to add asserts only.
Consequences: none.
Recommendation: bound both loops (`for i = 1, 1000 do ... end` and assert the leave came, as `untilChange` does) and assert the crossing is `(fieldWidth + width) // speed` ticks; assert the flyer's exact `d0` one tick after the turn (`fly.lane - speed * (ticks after across)` for player 1's flyer, so the direction is pinned); add a bomb at `x = cannon + cannonHalf + 1` that must not hit, beside the one at the edge that must.
Erred: zz-test
Upstream: none

### F7 [low] Clarity: a doubled comment, an unused exported type, a spec with no header
Where: `invaders/src/shared/Logic/Classic/init.luau:223-225` (two comments for `moveBombs`, the first a stale copy of the second); `:14` (`export type Slot = "aimed" | "random"`, used nowhere: slots are numbers, line 15); `invaders/tests/unit/TwoPlayer/twoplayer.spec.luau:1-2` (no header comment saying what it covers, which the four other unit specs carry).
Evidence: `grep -rnw 'Slot' invaders/src invaders/tests` finds only the declaration.
Critique: the unused type suggests slots are strings to a reader of the public API.
Consequences: none.
Recommendation: delete line 223 and the `Slot` type; add the one-line header to `twoplayer.spec.luau`.
Erred: none
Upstream: none

### F8 [low] f0216's Verification log records a "Ruled (user, 2026-11-29)" decision with no source the reviewer can check
Where: `invaders/.tracker/issues/active/f0216/f0216.md:427`.
Evidence: the line says "Ruled (user, 2026-11-29): drop the six replayed main commits; the layer was set to main plus f0216's own two commits ..."; it is not a quotation, it is not under `## Open to the human`, and PR #789's body and comments (`gh pr view 789`) do not say where the owner said it. Code mode 11a's guard is for `shipped:` lines, which this diff has none of; the same reasoning applies: nothing in the tooling tells an owner's ruling from an agent's paraphrase. The history itself checks out: the layer is `origin/main` (`6179c5bb1`) plus f0216's commits, and the six dropped commits were main's own.
Critique: a ruling line written as the owner's, with nothing pointing at the owner's words, is a record a later reader will trust.
Consequences: none.
Recommendation: name, in the PR, where the owner gave that ruling (the session or the comment), or reword the line as the author's own action ("Restacked onto main plus f0216's two commits; the six replayed main commits were dropped").
Erred: zz-execute
Upstream: none

## Judged criteria
- f0216 and f0217 have no Judged criteria (`### Judged`: "None: every rule is a number or an order a spec checks.", f0216.md:413, f0217.md:388); nothing to rule on. Both Observed sections are "None in this issue: it has no view" (f0216.md:416, f0217.md:391), which holds: the diff adds no adapter.

## Trace (Final mode steps 1 to 3)
- `trace.md` filled: every claim row of the skeleton (f0216 P1 to P4, AC1 to AC10; f0217 P1 to P5, AC1 to AC9; neither capture has a Solution, so no S rows) cites its ticket's document, a check line or named acceptance or unit case recorded green in that ticket's `results.txt`, and source lines; every changed source file names its claims. `Commit:` (`430fe5c18`) and the row set are the skeleton's.
- `./zn trace R0144 --check`: `ok: R0144`.
- Substance: each cited Design section states the rule its claim needs; each cited case asserts it (read in full for the ones cited); each cited source line implements it. Nothing in the diff is unaccounted for: the six source files serve the claims named, the unit specs serve AC8 (f0216) and AC7 (f0217), and the tracker files are the layers' records.

## Designs with no passing design review (Final mode step 5)
Both tickets had one design round, `Verdict: changes`, answered in `design-refute-001.md` and never re-reviewed, so I applied Design mode's checks to both against the diff:
- Rules and mutants: every behavioural rule has a row; E2 records 83 (f0216) and 92 (f0217) mutants killed on assertions, 0 survivors. The mutant nobody listed is F2's (a run's numbers read from `Classic.CONFIG` instead of its config); E2 could not see it because `pair` and `lone` copy those numbers unchanged.
- Unknowns: E1 to E4 each have a pass/fail question and a recorded, bounded command (`./zn run --time ...`).
- Acceptance criteria: each Checked criterion is one `check` line; the specs drive the public API with hand-set states and exact numbers, so a hard-coded implementation would not pass. I spot-read the answers to the round's highs (f0216 F1/F2: `waves.spec.luau:239`, `lives.spec.luau:110`, `barriers.spec.luau:198`; f0217 F1: `flyin.spec.luau:257` and `:295` loop over both shooters and both groups) and they hold.
- Completeness: F3 (non-finite seeds in the match) and F4 (an unknown seat in `phaseOf`) are the two edges neither Design covers.
- Regressions and Overrides: `invaders/tests/acceptance/` is empty and no home's promoted spec requires these features (`grep -rl '@logic/(Classic|TwoPlayer|Formation|Barriers|Mystery)'` over every home's `tests/`, unit tier aside, finds nothing), so `Overrides: none` on both is right.
- Architecture: every edge used is in the `deps` block (`Classic -> Formation, Barriers, Mystery`; `TwoPlayer -> Classic, Formation, Barriers, Mystery`), acyclic; Logic is pure; the server-authority split is stated for f0218 and f0219.
- Scope fidelity: both Problems equal their captures word for word; the captured Solutions were empty templates, filled in prep; the Non-goals added in prep (shots never collide, no score table in Logic, no countdown, no seat choice) are things the capture and `game-design.md` do not ask for. Every captured outcome has a Design and a Checked criterion.
- Executability, repository safety, bounded commands: no finding.
- No `Level:` line: neither ticket touches a guard, the gate or a data move, and the diff stays within the Touched modules both documents name.

## Code mode checks applied
- **Correctness**: read all six source files and every unit spec line by line, and the acceptance specs the trace cites. Bounded probes: `probe1.luau` (custom config, huge and non-finite seeds: F2, F3; `Rng.seed` gives a valid state for `1e300`, `2^53`, `2^60`, `-1e300`, `1e17`), `probe2.luau` (`phaseOf` on an unknown seat, the match's wave pause on a custom config: F4, F2), `fuzz.luau` (20 solo runs × 20,000 ticks and 2 × 10 matches × 20,000 ticks of random input, with `shotsHitPlayers` false and true, reviving or retiring at game over: no error, never more than 3 bombs, every per-player event tagged with `player`, no fly-in longer than 400 ticks). `./zn check f0216`: 8/8 PASS. `./zn check f0217`: 7/7 PASS. `z-nile/check.sh --project invaders --affected`: exit 1, format, lint and types (tests) FAILED, build passed (F1).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` lists only `A .../f0216/acceptance/watch.txt` and `A .../f0217/acceptance/watch.txt`, the files `./zn finish` generates from each layer's sources (zz-review/finish-watch-is-generated); no `check.sh` or spec changed. No `Prep reference:` line: no check here judges the items' sequestered files against a prep commit.
- **Weak tests**: F6. The acceptance specs are strong (exact numbers, both shooters and both groups, events filtered to the known kinds); no spec reads the wall clock; randomness is the seeded generator.
- **Design adherence**: F2 (`startWave` not "from g.config"); otherwise the tick orders, the events tables, the frames, the fly-in path, the wave's start lists, `revive` and `retire` match f0216.md and f0217.md. `review-001.md` (the earlier per-layer round) and its answers: review-001 F1's unit cases are present on the layers that own them (`results.txt` of each), review-001 F2's Verification logs are written.
- **Architecture rules**: `--!strict` first on all 11 Luau files; no engine word in Logic (no lowercase `game`, comments included); requires are `./X` across features and `@self/Rng` inside Classic; each feature is required through its `init`; unit specs require only `@logic/<Feature>` and `@tests/lib/t`. `any` appears in TwoPlayer's private helpers and the untrusted `inputs` reader, as pickman's Logic does for raw intents.
- **Performance**: F5. Formation's erase stays O(55 × 4 × 48) on step ticks only, as designed.
- **Judged criteria**: none (above).
- **Repository safety**: the diff adds no script, no `check.sh` change and no spec that touches the file system, git or a process; the unit specs are pure calls into Logic. No guard file is touched.
- **Everything in the first round**: every finding above is raised now.
- **Lessons**: searched `./zn lessons` for config, seeds, unbounded loops, allocation, generated watch files, the static gate; F1 repeats `zz-execute/a-builder-runs-every-static-step-and-guard-before-reporting`, F2 repeats `zz-test/pin-call-site-arguments`. `harvest.md`'s two lines point at an existing lesson and an existing rule, with `erred` steps that match `review-001.md`.
- **A ruling line in the diff**: no `shipped:` or `Ruled (user, …), shipped: no:` line; F8 covers the one `Ruled (user, …)` line the diff adds.
- **Bounded commands**: the diff starts no process; every probe I ran went through `./zn run --time`.
- **Regressions and the Overrides check**: above (step 5); f0216's acceptance specs pass on the split Classic (f0216's check runs them on the top layer).

## Lesson candidates (for the lead)
- F2: when an issue adds a config parameter to a module whose helpers read a module-level default table, every helper that reads the default must take the config too, because a spec on a config that copies the defaults can never tell the two sources apart. Check: does any function reached from a configurable entry point still read the module's default table, and is there a spec with a config that differs from the default in every field read?

Verdict: changes
