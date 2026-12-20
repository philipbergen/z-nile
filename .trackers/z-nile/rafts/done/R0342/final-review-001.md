# Review 001: R0342 (final mode)
Inputs: fbf75ca266 (`git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0342/R0342.md`, `.trackers/z-nile/rafts/active/R0342/trace.md`, `.trackers/z-nile/issues/active/c0669/c0669.md`, `.trackers/z-nile/issues/active/c0669/guesses.md`, `.trackers/z-nile/issues/active/c0669/check.sh`, `./zn capture c0669`

### F1 [high] `PresetBindings("agy")` disagrees with `RenderPresetTOML("agy")` on `review.light` (`easy` review activities)
Where: `z-nile/go/internal/setup/models.go:487,493,499` vs `z-nile/go/internal/setup/models.go:539`
Evidence: `RenderPresetTOML("agy")` sets `[clis.agy.review]` `light = { model = "gemini-helium-high" }` (line 539), which with `activitiesTOML` (lines 439, 449, 459) binds `design-review/easy`, `raft-review/easy`, and `final-review/easy` to `gemini-helium-high`. `PresetBindings("agy")` still leaves those three rows on `"gemini-4-neon-high"` (`models.go:487,493,499`).
Critique: `zn init --models` and the setup wizard display `PresetBindings("agy")` (`wizard.go:292`, `setup.go:274,302,711,723`), so the UI tells the user easy reviews use `gemini-4-neon-high` while writing `gemini-helium-high` to `.models.toml`. In addition, `ParseModelsBindings` (`models.go:808`) only returns `PresetBindings("agy")` on an exact-string fast path; once `.models.toml` has any comment or edit, `ParseModelsBindings` resolves `[clis.agy.review].light` to `gemini-helium-high`, causing `equalBindings(bindings, PresetBindings("agy"))` (`models.go:657`) to return `false`, and customizing one unrelated binding from `PresetBindings("agy")` silently reverts easy reviews to `gemini-4-neon-high`. The tempted fix is editing the three strings without adding a parity test.
Consequences: Updating `design-review/easy`, `raft-review/easy`, and `final-review/easy` to `"gemini-helium-high"` pairs them against `design/easy`, `raft/easy`, and `code/easy` (`gemini-3.8-flash-high`), which is a different model family so `CheckSameFamily` emits no new warnings. No existing Go test asserts `gemini-4-neon-high` in `PresetBindings("agy")`.
Recommendation: Change `Model` to `"gemini-helium-high"` on `design-review/easy`, `raft-review/easy`, and `final-review/easy` in `PresetBindings("agy")` (`z-nile/go/internal/setup/models.go:487,493,499`), and add a test in `z-nile/go/internal/setup/setup_test.go` that passes `"# comment\n" + setup.RenderPresetTOML("agy")` to `setup.ParseModelsBindings` (bypassing the exact-string fast path) and asserts the result matches `setup.PresetBindings("agy")`.
Erred: zz-execute
Upstream: z-design

### F2 [high] Promoted acceptance spec `z-nile/tests/acceptance/f0483/init-models.spec.luau` modified while `## Regression guard` says `Overrides: none`
Where: `.trackers/z-nile/issues/active/c0669/c0669.md:44` (and `:38`) vs `z-nile/tests/acceptance/f0483/init-models.spec.luau:126,232,257,268`
Evidence: The branch diff modifies `z-nile/tests/acceptance/f0483/init-models.spec.luau` in four hunks to replace `gemini-4-hydrogen-high` / `gemini-4-neon-high` with `gemini-helium-high`, while `.trackers/z-nile/issues/active/c0669/c0669.md:44` under `## Regression guard` states `Overrides: none` (contradicting the separate prose line in `### Short note` at line 38).
Critique: Every promoted acceptance spec modified by a diff must be named on the ticket's `Overrides:` line in `## Regression guard`; `Overrides: none` means the diff modifies none. Leaving `Overrides: none` violates the regression guard rule even though `c0669` is a chore allowed to update the spec in its own raft.
Consequences: none
Recommendation: Set `## Regression guard` in `.trackers/z-nile/issues/active/c0669/c0669.md:44` to `Overrides: z-nile/tests/acceptance/f0483/init-models.spec.luau (this chore)` and remove the duplicate prose `Overrides:` line from `### Short note` (`c0669.md:38`).
Erred: z-design
Upstream: none

### F3 [medium] `z-nile/tests/tooling/helium-defaults.spec.luau` uses unscoped text checks and omits most `PresetBindings("agy")` rows
Where: `z-nile/tests/tooling/helium-defaults.spec.luau:21-32`
Evidence: Lines 28-29 check `has(models, 'light = { model = "gemini-helium-high" }')` and `has(models, 'heavy = { model = "gemini-helium-high" }')` against the entire `models.go` file rather than `section(models, "[clis.agy]")`, so `[clis.agy]` `light` could hold a different model and still pass via `[clis.agy.review]` `light`. Lines 24-27 check only `code/normal` and `idea/all`, omitting `design/normal`, `design/risky`, `raft/normal`, `raft/risky`, `code/risky`, and the three `easy` review rows (allowing F1 to pass).
Critique: A weak grep test that does not scope `[clis.agy]` and only checks two of ten preset rows can pass with broken preset bindings. The tempted fix is adding one or two more unscoped substring checks, which still misses section scoping and `PresetBindings`/`RenderPresetTOML` drift.
Consequences: Scoping the `[clis.agy]` check and asserting all ten `gemini-helium-high` bindings in `PresetBindings("agy")` keeps the spec fast, deterministic, and read-only while closing the coverage gap.
Recommendation: In `z-nile/tests/tooling/helium-defaults.spec.luau`, scope the `light` and `heavy` assertions to `section(models, "[clis.agy]")` and assert all ten `gemini-helium-high` rows in `PresetBindings("agy")` (`idea/all`, `design/normal`, `design/risky`, `raft/normal`, `raft/risky`, `code/normal`, `code/risky`, `design-review/easy`, `raft-review/easy`, `final-review/easy`), alongside the Go round-trip parity test in F1.
Erred: zz-execute
Upstream: none

### F4 [low] Stale comments in `.models.toml` still say `gemini-4-neon` for `agent` light and `agy` `review.light`
Where: `.models.toml:122,138`
Evidence: Line 122 reads `# agent (Cursor) runs xlight on grok-4.7, light and heavy on gemini-4-neon, and ultra on gemini-4-carbon.` while line 130 sets `light = { model = "gemini-helium" }`; line 138 reads `... and reviews with Gemini 4 Neon medium (review.light) and Gemini 4 Carbon high` while line 162 sets `light = { model = "gemini-helium-medium" }`.
Critique: Line 143 was updated to `gemini-helium-medium`, but the two summary comments above `[clis.agent]` and `[clis.agy]` were left naming Neon, contradicting the active bindings.
Consequences: none
Recommendation: Update `.models.toml:122` to state `light on gemini-helium, heavy on gemini-4-neon` and `.models.toml:138` to state `Gemini Helium medium (review.light)`.
Erred: none
Upstream: none

## Checks summary
- **Trace**: `.trackers/z-nile/rafts/active/R0342/trace.md` filled and verified (`./zn trace R0342 --check` -> `ok: R0342`).
- **Correctness**: `z-nile/check.sh --affected` passed (132.9s) and `./zn check c0669` passed (1/1); F1 found `PresetBindings("agy")` / `RenderPresetTOML("agy")` mismatch.
- **Sequestration**: pass (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...` empty).
- **Weak tests**: F3.
- **Design adherence & unreviewed design**: `c0669` is `risk: easy` (short note, no `design-review-NNN.md`); scope matches `./zn capture c0669`, `guesses.md` G1 is backed by `f0661.md:27`, and no `Level:` raise is needed.
- **Architecture rules / Performance / Repository safety / Bounded commands / Ruling lines / Mutants / Simplification**: pass (`c0669` is `risk: easy`, so `mutants.md` is not required; no repo-mutating test paths, no unbounded commands, no ruling lines).
- **Overrides**: F2.

## Judged criteria (final mode)
- none

Verdict: changes
