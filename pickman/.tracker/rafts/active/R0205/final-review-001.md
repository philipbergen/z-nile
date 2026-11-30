# Review 001: R0205 (final mode)
Inputs: top layer `R0205/2/c0342` at `a2af9f879` (layer 1 finish commit `a82c4952f` on `R0205/1/c0200`, layer 2 finish commit `06934384232e5c51a7b6d5ea32477dee4d52af39` on `R0205/2/c0342`, verification logs `4e4e22817`, trace skeleton `a2af9f879`; stack base `6179c5bb1`); `git diff origin/main...HEAD`; `pickman/.tracker/rafts/active/R0205/{R0205.md,check.sh,design-review-001.md,trace.md,spend.md}`; `pickman/.tracker/issues/active/c0200/{c0200.md,check.sh,guesses.md,design-review-001.md,design-refute-001.md,design-review-002.md,harvest.md,results.txt,acceptance/{place,logic,adapters,narrowed}.spec.luau}`; `pickman/.tracker/issues/active/c0342/{c0342.md,check.sh,idea-review-001.md,idea-refute-001.md,design-review-001.md,design-refute-001.md,design-review-002.md,harvest.md,results.txt,acceptance/cleaned.spec.luau}`; `./zn capture c0200` (`d7714681168f5cb981a76f9889c79f7d9906851e`) and `./zn capture c0342` (`c3b111ee31b20fb886a43b980845d1412b333aeb`).

No findings.

## Traceability (`trace.md`)
- Filled `pickman/.tracker/rafts/active/R0205/trace.md` from the committed skeleton for `Commit: 06934384232e5c51a7b6d5ea32477dee4d52af39`, covering `c0200:P1`–`c0200:P4`, `c0200:AC1`–`c0200:AC7`, `c0342:P1`–`c0342:P2`, `c0342:S1`–`c0342:S4`, `c0342:AC1`–`c0342:AC5`, and all 8 changed source files under `## Source files` (`pickman/src/lobby/client/LobbyView.luau`, `pickman/src/lobby/server/Starts.luau`, `pickman/src/server/Continues.luau`, `pickman/src/server/Returns.luau`, `pickman/src/shared/Logic/Flow/init.luau`, `pickman/src/shared/Logic/Lobby/init.luau`, `pickman/src/shared/Logic/Travel/init.luau`, and `pickman/tests/lib/fakeengine.luau`), with an HTML comment below `## Source files` accounting for all changed specs, watch files, and `pickman/.tracker/architecture.md`.
- Verified mechanically with `./zn trace R0205 --check` on stack base `6179c5bb1`: printed `ok: R0205` and exited 0. (While the gate ran, `origin/main` advanced from `6179c5bb1` to `ede0b9b10` by five unrelated z-nile tracker commits on `R0202`/`f0475`/`R0207` that touch zero pickman files; per `zz-review/not-stacked-is-main-moving`, the worker's next `./zn work next R0205` step will run `./zn restack R0205` and update `trace.md`'s `Commit:` header to the restacked top-layer finish commit before `./zn done R0205`.)
- Non-claim and vacuous cells (`zz-review/trace-cells-say-when-vacuous`, `zz-review/trace-cells-cite-their-own-proof`):
  - `c0200:P3` (`What should happen:`), `c0200:AC6` (`Judged: None`), `c0200:AC7` (`Observed: None`), `c0342:AC4` (`Judged: None.`), and `c0342:AC5` (`Observed: None.`) state in words in each cell that they are lead-in / empty-section rows derived by the tool and are vacuous for test and code.
  - `c0342` is a test-only chore that modifies no file under `pickman/src/` (only the two promoted acceptance specs `pickman/tests/acceptance/f0125/speeds.spec.luau` and `pickman/tests/acceptance/c0177/narrowed.spec.luau`, which `watch.sourceOf` excludes as `.spec.luau` files). Because `c0200` in the same raft changed 8 source files, `trace.check` refuses `none` in `code` cells and requires a stack source reference; every `c0342` code cell states in words that it is vacuous for source code and names the exact edited lines of `f0125/speeds.spec.luau` and `c0177/narrowed.spec.luau`.
- Proofs not directly citable as spec-case references in `trace.md` (`zz-review/trace-cells-cite-their-own-proof`):
  - In `c0200/acceptance/narrowed.spec.luau:79-84`, the 15 per-file whole-digest cases (`it(\`{pin.path} matches the reviewed whole-file digest\`, ...)`) use an interpolated case title in source (all 15 ran green in `c0200/results.txt`), and the 15 overridden promoted specs belong to other tickets (`isSpecForIssue` in `z-nile/engine/trace.luau`); `c0200:AC4` cites `pickman/.tracker/issues/active/c0200/check.sh:15` and `pickman/.tracker/issues/active/c0200/acceptance/narrowed.spec.luau:86` and names those cases in prose.
  - In `c0342`, `pickman/.tracker/issues/active/c0342/acceptance/cleaned.spec.luau` only reads promoted specs as text (so its watch names `pickman/tests/lib/t.luau` and it is not in `c0342/results.txt`), and `tests/acceptance/f0125/speeds.spec.luau` and `tests/acceptance/c0177/narrowed.spec.luau` belong to `f0125` and `c0177` (both recorded green in `c0342/results.txt`); `c0342`'s test cells cite `pickman/.tracker/issues/active/c0342/check.sh:9`, `:10`, and `:11` and name the cases in prose.

## Code checks (`git diff origin/main...HEAD`)
1. **Correctness**:
   - `c0200`: `git diff origin/main:pickman/src/shared/Logic/Travel/init.luau HEAD:arcade/src/shared/Logic/Travel/init.luau` is empty (byte-for-byte identical, 107 lines), and `arcade/tests/unit/Travel/travel.spec.luau` covers the exact same two unit cases as the deleted `pickman/tests/unit/Travel/travel.spec.luau`. `Starts`, `LobbyView`, `Continues`, and `Returns` switch their require to `@game/ReplicatedStorage/Arcade/Logic/Travel`. `Lobby/init.luau` removes `require("./Travel")`, exports `export type TravelPhase = "idle" | "going" | "cooling"`, and types `Lobby.button(status: TravelPhase, configured: boolean, level: number?): Button`. `Flow/init.luau` removes `require("./Travel")` and types `export type Trip = { phase: Lobby.TravelPhase, configured: boolean }` over its existing declared `Flow -> Lobby` edge. `fakeengine.luau` moves `Travel` from `LOGIC` to `ARCADE = { Travel = Travel }`, resolves `^@game/ReplicatedStorage/Arcade/Logic/(%w+)$` against `ARCADE`, and continues rejecting `@game/ReplicatedStorage/Shared/Logic/Travel`.
   - `c0342`: `pickman/tests/acceptance/f0125/speeds.spec.luau` removes `(c :: any).ramp`, `Levels :: any`, `(set :: any).ramp`, `(Session.GAME_CONFIG :: any).ramp`, `levels.ghostRate or levels.ghostSpeed`, and the `if (Session.GAME_CONFIG :: any).ramp then` guard, calls `Levels.ghostSpeed` and `Levels.ghostRate` directly, and loops the player-speed case to `levelsOf(Session.GAME_CONFIG) + 1` (35 levels, matching the ramp top of 34 plus 1). `pickman/tests/acceptance/c0177/narrowed.spec.luau` updates `PIN.sha` to `827d236aeb64d618b0bcedd7fd1259d13c2d5f4db5722e07b1bdfafbcdf53402` and updates the line-76 guard count assertion from `.toBe(1)` to `.toBe(0)`.
   - Commands run by this reviewer:
     - `./zn check c0200`: 5/5 criteria passed (`AC1`–`AC5`).
     - `./zn check c0342`: 3/3 criteria passed (`AC1`–`AC3`).
     - `./zn promote-check R0205`: `12 passed, 0 failed, 1 spec files` (`promote-check OK`).
     - `z-nile/check.sh --affected`: `GATE PASSED (affected)` (`stylua --check`, `selene` 0 errors / 0 warnings, `luau-lsp analyze` Roblox + Lune, `rojo build` default + lobby, `1903 passed, 0 failed, 268 spec files` in `pickman`, `11 passed, 0 failed, 2 spec files` in `z-nile`).
     - Also spot-ran `cd pickman && lune run tests/run -- tests/acceptance/f0110/adapters.spec.luau tests/acceptance/f0143/place.spec.luau` (`13 passed, 0 failed, 2 spec files`).
2. **Sequestration**:
   - `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` lists only `A pickman/.tracker/issues/active/c0200/acceptance/watch.txt` and `A pickman/.tracker/issues/active/c0342/acceptance/watch.txt`, the watch files generated by `./zn finish` (`zz-review/finish-watch-is-generated`). No sequestered `check.sh` or `.spec.luau` file was modified.
3. **Weak tests**:
   - `c0200/acceptance/{place,logic,adapters,narrowed}.spec.luau` and `c0342/acceptance/cleaned.spec.luau` assert on public outputs, built Rojo DataModels (`place.load()`, `place.load("lobby.project.json")`), real adapter execution in `fakeengine`, negative cases (`Shared/Logic/Travel` rejection, comment-stripped source scans), and whole-file SHA-256 digests (`exact()`, preserving line breaks against comment-join and assertion-deletion mutants), with no wall-clock or random dependencies.
4. **Design adherence**:
   - Both layers match `c0200.md`, `c0342.md`, `R0205.md`, `c0200/experiments/prototype.patch`, and `c0342/experiments/prototype.patch` with zero deviations and no dropped or narrowed outcomes.
5. **Architecture rules**:
   - `--!strict` is line 1 of every Luau file; `Lobby` and `Flow` remain pure and engine-free with no cross-home requires (`pickman-arch` rules 2 and 5, `arcade-arch` rule 1); adapters (`Starts`, `LobbyView`, `Continues`, `Returns`) are thin, keep server authority over destination place attributes, and use string-literal `@game/ReplicatedStorage/Arcade/Logic/Travel` requires; `pickman/.tracker/architecture.md` removes `| Travel |`, `Flow -> Travel`, and `Lobby -> Travel` and documents arcade Travel since `c0200`; `tests/unit/Lobby/layout.spec.luau` loads no helper other than `@tests/lib/t`.
6. **Performance**:
   - Zero per-frame, per-tick, memory, or replication cost added; deleting `pickman/src/shared/Logic/Travel/init.luau` removes a duplicate `ModuleScript` from `ReplicatedStorage`.
7. **Judged criteria**:
   - None (`c0200.md` and `c0342.md` have `### Judged: None`).
8. **Repository safety**:
   - No guard file (`tests/lib/fence.luau`, `z-nile/lib/fence.sh`, `z-nile/lib/git-hooks/`, `z-nile/lib/ac.sh`, `tests/tooling/repo-fence.spec.luau`) was touched. Audited against every item in `zz-test` "Caught only by review": all specs and `check.sh` files are read-only or in-memory under `tests/run`, run no unjailed repository mutations, start no model CLI or detached process, and set no `PICKMAN_TEST_*` or `PICKMAN_FENCE_*` variables.
9. **Everything in the first round**:
   - Audited the full 118-file diff across both layers, all 5 sequestered specs, all 17 overridden promoted specs, watch files, and tracker documents.
10. **Lessons**:
    - `./zn lessons --check` (`656 lessons, 4676 harvest entries, ok`), `./zn lessons --uncovered R0205` (`harvest: every finding is covered`), and `./zn lessons --unattributed R0205` (`harvest: every entry names its step`) all pass.
11a. **A ruling line in the diff**:
    - No `shipped:` key or `Ruled (user, ...)` line was added in the diff.
11. **Bounded commands**:
    - No script, spec, or `check.sh` in the diff starts an unbounded process; prep mutation and prototype runs in `c0200.md`, `c0342.md`, and `R0205.md` ran under `./zn run --time 240`, `./zn run --time 120`, and `./zn run --time 900`.
12. **Regressions and the Overrides check**:
    - Every promoted acceptance spec modified in `git diff origin/main...HEAD` is listed on its ticket's `Overrides:` line (`15` on `c0200.md:168-183` and `2` on `c0342.md:95-97`), both tickets are chores, and all 17 overridden promoted specs are pinned whole by SHA-256 in `c0200/acceptance/narrowed.spec.luau` and `c0342/acceptance/cleaned.spec.luau` and pass.

## Designs and Level check
- Both member tickets (`c0200` and `c0342`, both `risk: normal`) have passing design reviews (`c0200/design-review-002.md` and `c0342/design-review-002.md`, both `Verdict: approve`), and `R0205` has a passing raft coherence review (`R0205/design-review-001.md`, `Verdict: approve`). Scope fidelity holds against `./zn capture c0200` and `./zn capture c0342`. No ticket lacks a passing design review and no `Level:` raise is warranted.

## Judged criteria (final mode)
none

Verdict: approve
