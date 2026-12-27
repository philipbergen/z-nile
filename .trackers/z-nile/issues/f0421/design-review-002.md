# Review 002: f0421 (design mode)
Inputs: stage `refs/zn/stage/f0421` (base `5074a89dcec25aed271ff514aca0135dbfd54c90`); `.cache/plumbing/f0421/.trackers/z-nile/issues/f0421/{f0421.md,check.sh,decisions.md,guesses.md,design-review-001.md,design-refute-001.md,acceptance/catalog_offers_test.go,acceptance/root_seed_test.go}` (`explainer.html` absent); `origin/main` `5074a89dce`: `.models.toml`, `taste.md`, `z-nile/settings.toml`, `z-nile/go/internal/cmd/guardutil/{models.go,modelpreflight.go,rotation.go,modelconsent.go}`, `z-nile/go/internal/cmd/model/model.go`, `z-nile/go/internal/cmd/deliveryutil/guesscheck.go`, `z-nile/go/internal/setup/models.go`, `z-nile/tests/lib/suspend.luau`, `.trackers/z-nile/issues/done/{c0806,c0807}/check.sh`; `./zn capture f0421`; `./zn check-design f0421`; `./zn decision check f0421`; `./zn promote-check f0421`; `./zn check f0421`; `./zn explain f0421`. Design mode on a rewritten staged issue: `git ls-tree -r origin/main -- .trackers/z-nile/issues/f0421/acceptance` is empty, so there are zero adapted existing `acceptance/` files (`acceptance/catalog_offers_test.go` and `acceptance/root_seed_test.go` are newly authored design-mode specs).

## Round 1 disposition (`design-review-001.md` / `design-refute-001.md`)
- `design-review-001.md` reviewed the 2026-11-24 Luau Slice 3 draft (`d748f32d3`); `design-refute-001.md` answered all 18 findings (`F1`–`F18`) as `fixed` / `fixed (ruled)` with zero refutations.
- Subsequent landings (`S1a` parser/guardrails in `models.go`, Go session readers, `c0801` strict preference order, `c0806`/`c0807` lineup spec updates) and the owner's 2026-12-13 / 2026-12-26 Bucket A #1 scope rulings (`ff419d4b46`: keep `[catalog]`, `offers`, strict preference order, and minimal root `.models.toml` seed in `f0421`; split `--prefer` to `f0802` and `--consent` substitutes to `f0803`) resolved or superseded all 18 Round 1 items:
  - Verified landed/carried: `F2` (`S1a` parser already on `main`; explicit CLI tables kept intact so running sessions see zero routing change), `F3` (upward refusal / downward allowance in `models.go:1557`), `F6` (root-only `[catalog]` and catalog-only explicit entries in `models.go:1553,1667`), `F8` (`IdentityOf`/`Unsplit`/`-fast` load validation in `models.go:275-296,667-680`), `F14` (`Overrides: none` verified by E1/E2 against `c0806`/`c0807`), `F15` (sequestered Go acceptance specs + `Mutants: mutants.md` + E1–E5), `F16` (`spendutil.SpendWriters`), `F17` (Problem `Scope decision` lines).
  - Superseded by Bucket A #1 owner rulings (`ff419d4b46`): `F1`, `F4`, `F5`, `F7`, `F10`, `F11`, `F12`, `F13`, `F18`.
  - Partially reversed without a superseding guess: `F9` (`guesses.md` `G5` ruled removing `MODEL_OF_CLI` with the seed, while the new draft retains `modelOfCLI` / `ofCLI` — raised below as `F5`).
- Findings `F1`–`F5` below are strictly defects in the newly written Go design, `check.sh`, `acceptance/*.go`, missing `explainer.html`, and unreconciled `guesses.md` introduced after Round 1 (`d748f32d3` could not have seen them).

### F1 [high] `AC2` never calls `ResolveAlias` or `ResolveActivityAlias`, and `AC3` silently skips `Config` checks on `Parse` errors
Where: `.trackers/z-nile/issues/f0421/acceptance/catalog_offers_test.go:153-233`, `:249-263`; `f0421.md` R5 and Concrete changes item 1
Evidence: `f0421.md` R5 and Concrete changes item 1 require threading `cfg.Catalog` into five separate `specFor`/`levelOf` call sites in `z-nile/go/internal/cmd/guardutil/models.go`: `mergeNew` (line 1634), `entriesAt` (line 1901), `resolveAt` (line 1946), `ResolveActivityAlias` (line 2090), and `ResolveAlias` (line 2342, invoked directly by `./zn model <alias>` at `z-nile/go/internal/cmd/model/model.go:399`). Neither `acceptance/catalog_offers_test.go` nor `acceptance/root_seed_test.go` calls `g.ResolveAlias` or `g.ResolveActivityAlias`. An implementation that passes `nil` for `catalog` at `models.go:2090` and `models.go:2342` breaks `./zn model heavy --cli agent` on catalog-only CLIs yet passes `AC1`–`AC5`. Separately, in `TestF0421AC3_CatalogGuardrailsFailClosed` (`catalog_offers_test.go:250-263`), both the unplaced-entry check and the upward-entry check guard `g.Config` behind `if ul, uerr := g.Parse(...); uerr == nil { ... }` with no `else { t.Fatalf(...) }`; if `g.Parse` returns any error on either fixture, `g.Config` never runs and the sub-check passes vacuously.
Critique: A sequestered contract that lets two of the five specified call sites remain unwired fails `zz-review` Design mode item 2 ("Can a wrong or hard-coded implementation pass `check.sh`?"), and the `if uerr == nil` guards allow silent vacuous passes. A tempting fix is to cover `ResolveAlias` and `ResolveActivityAlias` only in editable `catalog_test.go`, which leaves the sequestered acceptance checks unable to catch the omission.
Consequences: Adding `g.ResolveAlias` and `g.ResolveActivityAlias` assertions inside `TestF0421AC2_SharedCallersAndOfferedForCLI` and unconditional `Parse` error checks inside `TestF0421AC3_CatalogGuardrailsFailClosed` keeps the 1-test-per-AC black-box cap (`c0665`), changes `acceptance/catalog_offers_test.go` (updating the contract hash for `explainer.html`), and requires re-running `./zn check f0421`, `./zn promote-check f0421`, and E4's bounded stub check.
Recommendation:
1. In `TestF0421AC2_SharedCallersAndOfferedForCLI`, assert `g.ResolveAlias(layers, "agent", "heavy")` returns `gemini-4-neon-medium` (`Entry == 1`, `Entries == 2`), `g.ResolveAlias(layers, "claude", "heavy")` returns `claude-opus-5-5` with `Effort == "high"`, `g.ResolveActivityAlias(layers, "agy", "design-review", "heavy")` resolves via catalog fallback (`gemini-4-neon-medium`), and `g.ResolveActivityAlias(layers, "agy", "design-review", "light")` preserves explicit `review.light` (`gemini-4-neon-low`, `Entries == 1`).
2. In `TestF0421AC3_CatalogGuardrailsFailClosed`, replace both `if ..., err := g.Parse(...); err == nil` guards with explicit `if err != nil { t.Fatalf("Parse ...: %v", err) }` before asserting `g.Config`'s refusal substring.
3. Re-run `./zn check f0421`, `./zn promote-check f0421`, and the bounded E4 stub-fixture check after the edit, and update E4 in `f0421.md`.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F2 [high] `check.sh` AC5 invokes promoted root lineup Luau specs without `ZN_LUAU_SPECS=run`, so all 5 skip vacuously (`0 passed, 0 failed, 0 spec files`)
Where: `.trackers/z-nile/issues/f0421/check.sh:41-53`; `f0421.md` Test plan line 183 and AC5 line 191
Evidence: Running the exact `check.sh:48-53` command `(cd z-nile && lune run tests/run -- tests/acceptance/c0494/lineup-invariants.spec.luau tests/acceptance/c0500/promoted-specs.spec.luau tests/acceptance/c0500/tooling-specs.spec.luau tests/acceptance/c0492/docs-wording.spec.luau tests/acceptance/f0612/model-defaults.spec.luau)` outputs:
```
SKIP tests/acceptance/c0492/docs-wording.spec.luau: z-nile Luau specs are suspended (origin/main:z-nile/settings.toml)
SKIP tests/acceptance/c0494/lineup-invariants.spec.luau: z-nile Luau specs are suspended (origin/main:z-nile/settings.toml)
SKIP tests/acceptance/c0500/promoted-specs.spec.luau: z-nile Luau specs are suspended (origin/main:z-nile/settings.toml)
SKIP tests/acceptance/c0500/tooling-specs.spec.luau: z-nile Luau specs are suspended (origin/main:z-nile/settings.toml)
SKIP tests/acceptance/f0612/model-defaults.spec.luau: z-nile Luau specs are suspended (origin/main:z-nile/settings.toml)
skipped 5 of 5 spec files
0 passed, 0 failed, 0 spec files
```
and exits `0`. Because `origin/main:z-nile/settings.toml` sets `luau_specs = "suspended"` and `f0421` does not modify those 5 `.spec.luau` files, `z-nile/tests/lib/suspend.luau:95-113` skips all 5 whenever `ZN_LUAU_SPECS` is unset. An edit to `.models.toml` that breaks `c0494`, `c0500`, `c0492`, or `f0612` still passes AC5 (`Go hygiene, touched package unit tests, and promoted root lineup specs pass`). Both recently landed prerequisite chores (`c0806/check.sh:39` and `c0807/check.sh:39`) explicitly invoke `env ZN_LUAU_SPECS=run lune run tests/run -- ...`. In addition, `check.sh:42-43` runs `go -C "$PWD/go" vet ./...` and `go -C "$PWD/go" run ./cmd/sigguard .` before computing `cache=$(go_cache)` and without `GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false`.
Critique: Leaving AC5 to report `0 passed, 0 failed, 0 spec files` makes the promoted lineup regression gate in `check.sh` completely vacuous (`zz-test/no-vacuous-pass`) and contradicts AC5's stated guarantee. A tempting fix is to drop the five promoted specs from AC5 and rely solely on post-merge `watch-net`, which weakens pre-merge regression enforcement for `.models.toml`.
Consequences: Setting `env ZN_LUAU_SPECS=run` causes `lune run tests/run` to execute all 5 promoted specs in `z-code` and `./zn done` (matching `c0806`/`c0807`), and adding a non-skip output check prevents silent re-suspension. Computing `cache=$(go_cache)` once at the top of `hygiene_and_root_specs()` keeps `go vet`, `sigguard`, and `go test` uniformly offline and cache-bounded.
Recommendation:
1. In `check.sh` `hygiene_and_root_specs()`, compute `cache=$(go_cache) || return 1` first and pass `GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false` to `go vet ./...` and `go run ./cmd/sigguard .`.
2. Run the 5 promoted root lineup specs with `env ZN_LUAU_SPECS=run lune run tests/run -- ...` (matching `c0806/check.sh:39` and `c0807/check.sh:39`), capturing stdout/stderr and failing if `lune` exits non-zero or reports `skipped ` or `0 passed`.
3. Update `f0421.md` Test plan line 183 to state that AC5 runs those 5 promoted specs under `ZN_LUAU_SPECS=run`.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F3 [medium] `catalogLevel` omits `!ident.Fast` before slicing effort suffixes, corrupting `{ id = "...-effort-fast", family = "..." }` catalog entries on effort-flag CLIs
Where: `f0421.md` R3 (line 63) and Concrete changes item 1 (`catalogLevel`, lines 85–90)
Evidence: `models.go:667-674` (`parseEntry`) permits a `-fast` entry in `[catalog]` whenever `family` is stated explicitly (e.g., `{ id = "grok-4.7-high-fast", family = "grok-4.7" }`), for which `IdentityOf("grok-4.7-high-fast")` returns `Identity{Family: "grok-4.7", Effort: "high", Fast: true}`. While `parseEntry` (`models.go:675`) guards effort splitting with `&& !ident.Fast`, `f0421.md` line 86 specifies `If effortFlag[cliName] && effort == "" && ident.Effort != ""` with no `!ident.Fast` check, followed by `model = id[:len(id)-len(ident.Effort)-1]`. On `"grok-4.7-high-fast"` (`len=18`, `len("high")=4`), that slices `id[:13]` = `"grok-4.7-high"` and sets `effort = "high"`, producing a corrupted double-effort `SpecID` (`"grok-4.7-high-high"`). Furthermore, `mergeNew` (`models.go:1530-1542`) rejects `-fast` entries on non-`agent` CLIs unless the exact `-fast` id is listed in `def.Offers`, whereas `catalogLevel` has no matching rule.
Critique: Because `parseEntry` accepts `-fast` catalog entries when `family` is supplied, `catalogLevel` cannot assume `ident.Fast` is false. A tempting fix is adding only `&& !ident.Fast` without matching `mergeNew:1530-1542`'s non-`agent` exact-offer guard, which would let a prefix offer like `offers = ["grok-"]` derive a `-fast` id that an explicit list would refuse.
Consequences: Aligning `catalogLevel` with `parseEntry:675` (`&& !ident.Fast`) and `mergeNew:1530-1542` (on `cliName != "agent"`, skip `ident.Fast` unless `def.Offers` contains `id` case-insensitively) keeps catalog derivation consistent with explicit-list validation and needs one unit case in `catalog_test.go`.
Recommendation: Update `f0421.md` R3 and Concrete changes item 1 (`catalogLevel`) to:
1. Skip `ident.Fast` when `cliName != "agent"` unless an element of `def.Offers` matches `id` with `strings.EqualFold` (matching `models.go:1530-1542`).
2. Guard effort splitting with `effortFlag[cliName] && effort == "" && ident.Effort != "" && !ident.Fast` (matching `models.go:675`).
3. Add a unit test case in `z-nile/go/internal/cmd/guardutil/catalog_test.go` exercising `{ id = "grok-4.7-high-fast", family = "grok-4.7" }` on both `grok` (prefix offer vs exact offer) and `agent`.
Erred: z-design
Upstream: none

### F4 [medium] Missing `<issue-dir>/explainer.html` (`./zn explain f0421` fails)
Where: `.trackers/z-nile/issues/f0421/explainer.html` (absent in stage `/Users/philipbergen/code/pickman/.cache/plumbing/f0421/.trackers/z-nile/issues/f0421/`)
Evidence: Running `ZN_STAGE_DIR=/Users/philipbergen/code/pickman/.cache/plumbing/f0421 ./zn explain f0421` prints:
```
explainer .trackers/z-nile/issues/f0421/explainer.html
contract 263321e5e2db461bff3730a4a1ecce8acddb3d399b6810780dc630c39756830e
- .trackers/z-nile/issues/f0421/explainer.html: has no explainer page; copy z-nile/templates/explainer.html there and explain contract 263321e5e2db461bff3730a4a1ecce8acddb3d399b6810780dc630c39756830e
```
Critique: `zz-review` Design mode item 13 requires verifying that `<issue-dir>/explainer.html` exists, accurately explains the contract in plain words with distinct Before/After inline SVG diagrams, lists every touched module, presents pros/cons for key choices, uses zero purple (`taste.md`), and passes `./zn explain f0421`. Without it, the page cannot be audited during design review and `./zn approve f0421` will refuse.
Consequences: Because fixing F1–F3 and F5 updates `f0421.md`, `check.sh`, `acceptance/catalog_offers_test.go`, and `guesses.md`, `explainer.html` must be generated after those edits so `<meta name="zn-contract">` matches the final contract hash.
Recommendation: After applying the fixes for F1–F3 and F5, copy `z-nile/templates/explainer.html` to `.trackers/z-nile/issues/f0421/explainer.html`, fill every `zn-fill` section in plain words with distinct Before/After inline SVG diagrams (explicit-only resolution vs `[catalog]` + `offers` fallback in strict preference order plus minimal root seed), list all four `Touched modules`, include pros/cons for `D1`–`D3`, follow `taste.md`'s palette with zero purple, set `<meta name="zn-contract">` to the contract hash printed by `./zn explain f0421`, and confirm `./zn explain f0421` exits 0.
Erred: z-design
Upstream: none

### F5 [medium] `guesses.md` retains 22 superseded November guesses (`G1`–`G22`) contradicting the rewritten design, including the unrecorded reversal of `G5` (`modelOfCLI`)
Where: `.trackers/z-nile/issues/f0421/guesses.md` (`G1`–`G22`), `f0421.md` Non-goals line 45 & R1 line 61, `decisions.md`
Evidence: `guesses.md` still ends at `G22` (2026-11-27). Several active entries directly contradict the rewritten design and the 2026-12-26 Bucket A #1 rulings (`ff419d4b46`): `G5` states `MODEL_OF_CLI goes with the seed` (contradicted by `f0421.md` Non-goals line 45 "No removal of ... `modelOfCLI` regex guards in this ticket" and R1 "accepted by `ofCLI`", a judgement call not ruled in `ff419d4b46`); `G10`/`G11`/`G21`/`G22` describe a different seed that removes `[clis.agent]`'s explicit table and drops non-medium Gemini entries (contradicted by R6's 16-entry minimal seed keeping explicit tables intact); and `G14` chooses "any distance" substitutes (contradicted by Bucket A #1 Q2=Option B one-level-down substitutes split to `f0803`). `decisions.md` lists `Ref: none` on `D1`–`D3`.
Critique: Leaving `G1`–`G22` unsuperseded leaves contradictory rules in `guesses.md` that `./zn approve f0421` surfaces to the owner and leaves the reversal of `G5` (keeping `modelOfCLI` guards) as an unrecorded judgement call in the design. A tempting fix is deleting or editing `G1`–`G22` in place, which `deliveryutil.GuessesKept` (`z-nile/go/internal/cmd/deliveryutil/guesscheck.go:93`) refuses (`a guess is never removed or changed (add a new one that names it)`).
Consequences: Appending a superseding guess via `./zn guess f0421 --step design` keeps `G1`–`G22` intact for `GuessesKept`, clearly reconciles `G1`–`G22` against the 2026-12-26 rulings for `./zn approve f0421`, and records the judgement call to retain `modelOfCLI` regex guards (`ofCLI`) in `f0421`.
Recommendation: Without editing or removing `G1`–`G22`, append a new design guess (`G23` via `./zn guess f0421 --step design`) that names `G1`–`G22` as superseded/split by the 2026-12-26 Bucket A #1 rulings (`f0802`, `f0803`, minimal root seed in `f0421`) and explicitly records the judgement call reversing `G5` (retaining `modelOfCLI` / `ofCLI` regex guards in `f0421` rather than removing them with the seed); link `G23` in `decisions.md` (`Ref: G23` on the relevant decision entry).
Lesson: z-design/decided-guesses-rewrite-their-body
Erred: z-design
Upstream: none

Verdict: changes
