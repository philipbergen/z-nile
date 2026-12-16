# Review 001: R0320 (final mode)
Inputs: 462ca1dc7b9e84bd1630681e4d0fc0c6f6d780c9 (layer c0645) and 7720f391b (trace skeleton); `git diff origin/main...HEAD`; c0645.md, R0320.md, check.sh, guesses.md, idea-review-001.md; `.models.toml`; `z-nile/go/internal/cmd/guardutil/models.go`; `z-nile/go/internal/setup/{models.go,setup.go,wizard.go}`

Level: risky

c0645 has no design review, so its short note was judged here. It is not easy: the note's central premise, that `[roles.final-review]` and `PresetBindings` decide which model runs a final review, is false. The fix has to design a final-review-only routing in the live resolver and a refusal of fallbacks, which needs a design review.

The evidence marked "probe" below comes from one Go test run through `./zn run --time 240` in a throwaway copy of `z-nile/go` under `.cache/` (since removed). It called `guardutil.WalkLayers` on this worktree at HEAD and then `guardutil.ResolveActivity(layers, cli, "final-review", level, "", "")`, parsed `setup.RenderPresetTOML(p)` and resolved that too, and called `setup.ParseModelsBindings(setup.RenderPresetTOML(p))`.

### F1 [high] The diff does not change which model runs any final review
Where: `.models.toml:90-93` and `:191-195`; `z-nile/go/internal/cmd/guardutil/models.go:1788-1800`; `z-nile/go/internal/setup/models.go:499-526`
Evidence: This `.models.toml` has `[activities]` and `[clis]`, so `cfg.Legacy` is false and `resolveIn` takes the `specFor` branch (`models.go:1799`). `[roles.final-review]` is read only in the legacy branch, so the edited pin is inert. Probe, at HEAD with the change applied: agy easy `gemini-4-neon-medium`, agy normal `gemini-4-carbon-medium`, agy risky `gemini-4-carbon-high`, claude easy `claude-sonnet-5-5`, claude normal `claude-opus-5-5`, claude risky `claude-fable-5-2`. `./zn model final-review --risk <level> --cli claude` prints the same three claude ids, and this review of an easy raft was itself routed to `claude-sonnet-5-5`. The `PresetBindings` rows do not reach a written config either: choosing a preset writes `RenderPresetTOML(preset)` (`setup.go:731`), which this diff does not touch. Probe of those files: the agy init file resolves final review to `gemini-4-neon-high` / `gemini-4-argon-high` / `gemini-4-carbon-high`, the claude init file to `claude-opus-5-5` / `claude-fable-5-2` / `claude-fable-5-2`.
Critique: The ticket's Problem (final review on claude runs Fable or another claude model) is exactly as true after the change as before, and agy easy is still neon. The tempting fix is to edit `[clis.agy.review].light` or `[clis.claude]`'s aliases, but the Non-goals forbid it: those aliases also route idea-challenge, design-review and raft-review.
Consequences: An inline per-level model under `[activities.final-review]` is still resolved against the caller's CLI, so a gemini id there has to be checked on a claude worker: it must refuse or hand the step to agy, and never start claude with a gemini id. Once final review is agy-only, `./zn model final-review --cli claude`, `./zn work next` for a claude worker, the dispatcher's CLI choice for `zz-review --mode final`, `Deliverers` and `FallbackSpecs` all change their answers, and a machine with no agy must wait with a message naming agy. The two `RenderPresetTOML` templates and the shared `activitiesTOML` constant need the same mapping if new installs are to match.
Recommendation: Redesign the mapping on the path `resolveIn` reads, scoped to `final-review` only (for example an activity-level CLI and per-level model that `Config` and `resolveIn` honour), leaving every shared alias as it is. Spec cases: load the repository's real `.models.toml` through `WalkLayers` and assert the resolved CLI and model for final-review at easy, normal and risky; assert claude is refused for all three with a message naming agy; assert idea-challenge, design-review and raft-review resolve unchanged at every level on claude and agy; assert the same for each file `RenderPresetTOML` writes, or record why init files are out. `check.sh` is sequestered: if the case it runs has to change name, the author escalates.
Erred: z-design
Upstream: z-idea

### F2 [high] "A fallback run to any other model fails the check" is not implemented
Where: c0645.md Solution (line 26) and Change 4 (line 36); `z-nile/go/internal/cmd/guardutil/models.go:2109-2175`
Evidence: The diff contains no code and no test about fallbacks. With `[activities]` present, `FallbackSpecs` sets `cliOrder = CLIs` (`models.go:2141`) and keeps every other CLI that resolves final-review, so a quota failure on agy moves the final review to claude, grok or another sibling, and nothing refuses or flags the run. The only new test never calls `FallbackSpecs`.
Critique: This is a captured outcome, stated in the Solution and repeated in the Design, and the Verification log says "Deviation: none". The tempting fix is to delete `fallbacks` from `[roles.final-review]`, which does nothing: that list is read only in legacy mode.
Consequences: Refusing fallbacks for this one activity means an agy quota outage stops every final review until quota returns. The waiting state needs a message and must not burn retries or count as a review round. Other activities must keep their quota fallback, which promoted specs under `z-nile/tests/acceptance/f0612/` cover.
Recommendation: Make `FallbackSpecs` (or the resolver it feeds) return no candidate for final-review outside the three allowed (CLI, model) pairs, and make a final-review run recorded on any other pair fail the check the Solution names. Spec cases: agy quota failure on final-review at each level yields no fallback and a wait; code and design-review still get their fallbacks; a recorded final review on a claude model is refused.
Erred: z-design
Upstream: none

### F3 [high] AC1 passes on an implementation that changes nothing at runtime
Where: `z-nile/go/internal/setup/finalreview_test.go:12-38`; `.trackers/z-nile/issues/active/c0645/check.sh:14-27`
Evidence: The test's only input is `setup.PresetBindings(preset)`, a Go literal. It never loads `.models.toml`, never calls the resolver, and never renders a preset file. `./zn check c0645` exits 0 at HEAD while every claude level and agy easy resolve to a non-Carbon model (F1). Reverting the whole `.models.toml` hunk would leave it green.
Critique: AC1 says "final review resolves to ... and to no other model or CLI", and the check that stands for it asserts two tables that do not perform resolution. The green check and green gate are why this looked finished. The tempting fix is one more assertion on the `[roles.final-review]` text, which would pin the inert key.
Consequences: A test that reads the repository's `.models.toml` will fail on any later deliberate model change, which is the intended pin here. It must read it from the test's worktree and write nothing.
Recommendation: The acceptance case must resolve through `WalkLayers` + `ResolveActivity` on the real config and include the negative cases of F1 and F2. The command in `check.sh` selects `TestC0645FinalReviewCarbon` by name, so those cases can go in that test with no edit to the sequestered file.
Erred: z-design
Upstream: none

### F4 [medium] Setup now reports Carbon for config files that run claude, neon or argon
Where: `z-nile/go/internal/setup/models.go:499-501,522-526,808-813`; `models.go:531-554`
Evidence: `ParseModelsBindings` returns `PresetBindings(p)` whenever the file equals `RenderPresetTOML(p)`. Only the first was edited. Probe: for an unmodified claude init file it returns final-review agy `gemini-4-carbon-medium` / `gemini-4-carbon-medium` / `gemini-4-carbon-high`, while that same file resolves to `claude-opus-5-5` / `claude-fable-5-2` / `claude-fable-5-2`. For the agy init file it returns Carbon medium at easy and normal, while the file resolves to `gemini-4-neon-high` and `gemini-4-argon-high`.
Critique: This is new in this diff: setup's state (`setup.go:298`) feeds the displayed bindings and the same-family warnings, so both now describe a reviewer that will not run. The tempting fix is to revert the preset rows, which contradicts the Solution, which names them.
Consequences: Once the rendered templates agree with the rows, the claude preset becomes a two-CLI file, so it needs a `[clis.agy]` section and the exact-match and `detectPresetName` paths must still recognise it. The custom wizard seeds from these rows and renders mixed-CLI bindings through `RenderModelsTOML`, which fills all four aliases of each CLI from that CLI's first row, so its output for this shape needs a case too.
Recommendation: Keep each preset's rows and its rendered file as one truth. Spec case, for both presets and all three levels: resolve `RenderPresetTOML(p)` and assert it equals the final-review rows of `PresetBindings(p)`, CLI and model.
Erred: z-design
Upstream: none

## Code checks
- Correctness: fails, F1, F2, F4. `./zn check c0645` exit 0. `z-nile/check.sh --affected` printed `GATE PASSED (affected)` (proof-cache hit 1ef4c86345fc, 5.0s, so a cached result and not a fresh run).
- Sequestration: clean. After `./zn sync --fetch`, the three-dot diff over tracker `check.sh` and acceptance paths lists nothing.
- Weak tests: F3.
- Design adherence: the code follows the short note's edits, but the note's premise is false (F1) and its fallback rule is not implemented (F2).
- Architecture rules: no new dependency or module edge. No game code.
- Performance: nothing on a hot path.
- Judged criteria: the ticket has none.
- Repository safety: no finding. The new test is read-only; `check.sh` writes only under `.cache`; no guard, fence or signal path is touched.
- Everything in the first round: the whole diff was judged. This is the only round an easy raft allows.
- Lessons: searched with `./zn lessons` (roles/activities/pin, inert config, preset resolution test, resolver fallback, test asserts table). No existing lesson matches these defects, so no finding carries a `Lesson:` line.
- Ruling line: the diff adds no `shipped:` or `Ruled (user, ...)` line.
- Bounded commands: the diff starts no unbounded process; the check's `go test` has `-timeout 300s`.
- Regressions and Overrides: `Overrides: none`, and the diff changes no promoted spec.
- Mutants: not applicable (easy ticket, no `Mutants: mutants.md` line).
- Comprehension goldfish: the captured fallback rule was lost between Solution and code (F2). The Non-goals held: no shared alias moved.
- Evidence verification: the Verification log's claims about the check and the preset rows are true, but none of them observes resolution, and "Deviation: none" is contradicted by F2.
- Code simplification: nothing beyond F1. The `[roles.final-review]` edit is dead configuration in this repository.
- Trace: filled, and `./zn trace R0320 --check` printed `ok: R0320`. The P1 and S1 rows cite the delivered lines and point at F1-F3 where those lines do not satisfy the claim.

## Judged criteria (final mode)
none

Verdict: changes
