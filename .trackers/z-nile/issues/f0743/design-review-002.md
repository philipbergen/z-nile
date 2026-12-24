# Review 002: f0743 (design mode)
Inputs: stage base `98e82e92e32e8b42ddb62a8c19c863efc3053ff4`, staged `.trackers/z-nile/issues/f0743/{design-review-001.md,design-refute-001.md,f0743.md,check.sh,acceptance/harness_test.go,harvest.md}`

Round 1 answers checked: F1, F2, F4, F5, F6, F8, F9, F10, and F11 are fixed and verified (no regressions in the touched lines). Two defects remain in the lines added for F7 and F3.

### F1 [high] AC4 `.agents/skills.json` merge assertion added for Round 1 F7 uses `strings.Contains(joinedPaths, "skills")`, which passes even when `.agents/skills.json` is never modified
Where: `.trackers/z-nile/issues/f0743/acceptance/harness_test.go:862-884`
Evidence: To close Round 1 F7, Host A2 pre-seeds `.agents/skills.json` with `{"entries":[{"path":"custom/skills"}]}` and `skills/local-skill/SKILL.md`, runs `zn init`, and checks (lines 880-883):
```go
joinedPaths := strings.Join(gotPaths, ",")
if !strings.Contains(joinedPaths, "custom/skills") || !strings.Contains(joinedPaths, "skills") {
    t.Fatalf(".agents/skills.json did not preserve custom/skills and add skills: %v", gotPaths)
}
```
Because `"skills"` is a literal substring of `"custom/skills"`, if `MergeAgentsSkills` and `localDirs` discovery are deleted or never run, `.agents/skills.json` remains `{"entries":[{"path":"custom/skills"}]}`, `gotPaths` is `["custom/skills"]`, `joinedPaths` is `"custom/skills"`, and both `strings.Contains(joinedPaths, "custom/skills")` and `strings.Contains(joinedPaths, "skills")` return `true`. Combined with Host A only asserting that `.agents/skills.json` is absent, a wrong implementation that omits `.agents/skills.json` support entirely still passes AC4.
Critique: `acceptance/harness_test.go` is sequestered during execution, so a vacuous assertion cannot be repaired at build time. The author will be tempted to only rename `"custom/skills"` without switching to exact element matching.
Consequences: Any substring check on a comma-joined path list remains fragile whenever one entry's path is a substring of another (e.g. `"skills"` vs `"custom/skills"` or `"z-nile/skills"`). Checking exact slice membership (and entry count / no duplicates) closes both the vacuous pass and accidental duplicate-entry bugs.
Recommendation: In `.trackers/z-nile/issues/f0743/acceptance/harness_test.go:880-883`, replace the `strings.Join`/`strings.Contains` check with exact element membership (e.g. `hasExact(gotPaths, "custom/skills")` and `hasExact(gotPaths, "skills")` via a loop or `slices.Contains`, plus `len(gotPaths) == 2`) so Host A2 fails unless `"skills"` is actually appended alongside `"custom/skills"`. Re-run expected-red `./zn check f0743` and confirm `TestF0743AC4_InitWiresHarnessesNonDestructively` stays formatted and red only on unimplemented behavior.
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-test
Upstream: z-design

### F2 [medium] Round 1 F3's `setup/wizard.go` and `setup/setup.go` additions omit Step 8 prompt placement (risking `TestWizardModes`/`TestInitRerun` regressions), drop `cfg.TrackHarness` as the prompt default, and omit the `cur.Root != ""` guard in `PlanApply`
Where: `.trackers/z-nile/issues/f0743/f0743.md` `## Design` (`### Architecture and pure/adapter split` item 6, `setup/setup.go` and `setup/wizard.go`)
Evidence:
1. Design item 6 adds a new yes/no prompt to `setup/wizard.go` (`"Leave generated harness integration files unexcluded so you can commit them (--track-harness)? [n]: "`) without specifying where in the prompt sequence it sits. Existing promoted tests `TestWizardModes` (`z-nile/go/internal/setup/setup_test.go:505,530,562`, run by `f0483/init-modes.spec.luau`) and `TestInitRerun` (`z-nile/go/cmd/zn/init_test.go:453,476`, run by `f0483/init-rerun.spec.luau`) pass hardcoded positional `strings.NewReader` inputs for Steps 1–7 and rely on `EOF` after Step 7. Placing the prompt anywhere before Step 7 (such as after Step 4's `.git/info/exclude` prompt) shifts every subsequent stdin line and breaks both promoted specs.
2. Design item 6 passes `TrackHarness *bool` from `runInitInteractive` into `setup.WizardConfig`, yet specifies `wizard.go` as `"defaulting to cur.TrackHarness (n on first run)"` with literal `[n]: `. When a user runs interactive `zn init --track-harness` (`cfg.TrackHarness != nil && *cfg.TrackHarness == true`) and presses Enter at the prompt, defaulting to `cur.TrackHarness` (`false`) overwrites `--track-harness` back to `false`; and on re-runs when `cur.TrackHarness == true`, the hardcoded `[n]: ` misleads the user about the active default.
3. Every other filesystem check in `setup.PlanApply` (`z-nile/go/internal/setup/setup.go:579,588,608,646,675,696`) guards with `if cur.Root != ""`, but Design item 6 calls `harness.PlanRepoWiringFromDisk` in `PlanApply` without specifying `cur.Root != ""`. When `cur.Root == ""`, `filepath.Join("", ".claude", "settings.json")` resolves against the process working directory (potentially the real repository).
Critique: Leaving prompt order implicit invites a natural placement next to Step 4 that immediately breaks two promoted specs, ignoring `cfg.TrackHarness` silently breaks interactive `--track-harness`, and omitting `cur.Root != ""` breaks `PlanApply`'s empty-root contract.
Consequences: Placing the prompt strictly as Step 8 (after Step 7: Optional webhook URL) lets existing 6- and 7-line `strings.NewReader` fixtures hit `EOF` and accept the default cleanly, while matching Step 4's `ignDef` pattern (`[y]`/`[n]` from `cfg.TrackHarness` if non-nil else `cur.TrackHarness`) preserves both CLI flag override and saved re-run defaults. Checking `cur.Root != ""` in `PlanApply` keeps empty-root planning pure and side-effect-free.
Recommendation: Update Design item 6 (`setup/setup.go` and `setup/wizard.go`) and Implementation step 6 to specify: (1) place the `--track-harness` prompt strictly as **Step 8 (after Step 7: Optional webhook URL)** so `TestWizardModes` and `TestInitRerun` stay green; (2) initialize the prompt default from `*cfg.TrackHarness` when `cfg.TrackHarness != nil`, else `cur.TrackHarness`, render `[y]`/`[n]` dynamically (`fmt.Sprintf("... (--track-harness)? [%s]: ", def)`), and assign `upd.TrackHarness = &ans`; (3) guard `harness.PlanRepoWiringFromDisk` in `PlanApply` with `if !upd.ModelsOnly && cur.Root != ""`; and (4) add a unit test in `setup_test.go` covering interactive `WizardConfig.TrackHarness = true` with Enter accepting `true` and `PlanApply` with `cur.Root == ""`.
Erred: z-design
Upstream: none

Verdict: changes
