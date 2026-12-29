# Design Review 001 — f0169

Verdict: changes

## Findings

### F1 [high] — `deploy-live.luau` and `runtime-test-live.luau` have zero acceptance test coverage, and `deploy-live.luau` leaks its `mktemp -d` directory

`f0169.md:63-65,95-96` adds two CLI entry points (`pickman/scripts/deploy-live.luau` and `pickman/scripts/runtime-test-live.luau`), but none of `acceptance/{live,runtime,workflow}.spec.luau` loads or runs either script (`live.spec.luau` calls only `Live.plan` and `Live.project`; `runtime.spec.luau` loads only `tests/runtime/live/paid-play.luau`; `workflow.spec.luau` only checks substring presence in `.github/workflows/deploy-live.yml`). In addition, `deploy-live.luau:28` (`prototype.patch:88`) creates `local tmp = sh.must("mktemp", { "-d" })` and never removes `tmp` on success or failure.

Per `zz-test/source-pins-name-what-the-design-names` and `z-design/spec-design-correspondence`:
1. Add acceptance coverage (or factor testable driver functions in `scripts/lib/live.luau` called by `deploy-live.luau` and `runtime-test-live.luau`, as `c0064` tests `deploy-beta` / `runtime-test`) verifying that `deploy-live` builds all targets before publishing any, writes `version`/`lobby_version` to `$GITHUB_OUTPUT`, cleans up its temporary build directory, and exits 0 when unconfigured; and that `runtime-test-live` selects `tests/runtime` + `tests/runtime/live` for game and `tests/runtime/lobby` + `tests/runtime/live` for `--lobby`.
2. Add corresponding rows and mutants to `### Rules and mutants` and `experiments/mutants.py`.

Erred: zz-test
Upstream: none

### F2 [medium] — Stated fail-closed rules in `Design` (`API key` redaction, `> 2^53 - 1` IDs, duplicate place IDs, `Live.project` path/attribute rewriting, and 6 `paid-play.luau` assertions) lack `Rules and mutants` rows and mutants in `experiments/mutants.py`

`f0169.md:55-73` specifies multiple fail-closed rules that have no row in `### Rules and mutants` (`f0169.md:122-130`, which lists only 6 mutants `L1`–`L3`, `R1`–`R2`, `W1`) and no mutant in `experiments/mutants.py`:
1. `f0169.md:60` states `"Never logs or includes the API key in any error"`, which is neither asserted in `acceptance/live.spec.luau` nor tested by a mutant.
2. `f0169.md:56` states that `Live.plan` fails closed on any ID `> 2^53 - 1` (`Live.MAX_ID`) or non-digits, and `f0169.md:59` states that `ROBLOX_LIVE_GAME_PLACE_ID == ROBLOX_LIVE_PLACE_ID` is refused: `live.spec.luau` does not test `> 2^53 - 1` or non-digit IDs, and neither rule has a row in `Rules and mutants` or a mutant in `mutants.py`.
3. `f0169.md:61` states that `Live.project` rewrites every `$path` to an absolute path under `dir` and merges `attributes` into `ServerScriptService.$attributes`: no mutant in `Rules and mutants` or `mutants.py` tests `Live.project`.
4. `f0169.md:70-72` states that `paid-play.luau` asserts positive whole distinct `PlayProductId`/`ContinueProductId`, `ReplicatedStorage.ArcadePaidPlay.TestPurchase`, `ReplicatedStorage.Remotes`, and `Wallet.mode("pickman") == "live"`: `mutants.py` tests only `PaidPlay == "live"` (`R1`) and `Receipts.start() == false` (`R2`), omitting mutants for product IDs, remotes, and `Wallet.mode`.

Per `z-design/prove-specs-pass-on-a-prototype` ("List one mutant per Design sentence that states a refusal or a bound, not only per rule you wrote a case for"), add the missing assertions (`> 2^53 - 1`, non-digits, API-key absence in errors) to `acceptance/live.spec.luau` and add rows and mutants for each refusal/bound to `### Rules and mutants` and `experiments/mutants.py`.

Erred: z-design
Upstream: none

### F3 [medium] — `f0169.md` omits `### Decided with the user (guesses)` and `### Existing work` (interaction with `c0210`, `f0209`, `c0188`, and `f0187`)

`pickman/.tracker/issues/f0169/guesses.md` records guesses `G1`–`G3`, but `f0169.md` omits the `### Decided with the user (guesses)` subsection under `## Design` (`z-design` step 1.3). In addition, `f0169.md` has no `### Existing work` section checking in-flight/prepared items that change Pickman's places and deploy scripts (`c0210` N-place deploy, `f0209` Portal start place, `f0187` Game over returns to portal, `c0188` Retire lobby place — e.g. `Live.plan` hard-codes `LobbyPlaceId = startNum` and `lobby.project.json`, which `f0187` and `c0188` rename/retire). Add `### Decided with the user (guesses)` and `### Existing work` quoting those items and stating how `f0169` orders against them.

Erred: z-design
Upstream: none
