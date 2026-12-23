# Review 003: f0743 (design mode)
Inputs: stage base `98e82e92e32e8b42ddb62a8c19c863efc3053ff4`, staged `.trackers/z-nile/issues/f0743/{design-review-002.md,design-refute-002.md,f0743.md,acceptance/harness_test.go,harvest.md}`

Round 2 answers checked:
- F1: fixed and verified. `.trackers/z-nile/issues/f0743/acceptance/harness_test.go:880-882` imports `slices` (Go 1.24 stdlib) and replaces the substring check with exact slice membership and count (`len(gotPaths) != 2 || !slices.Contains(gotPaths, "custom/skills") || !slices.Contains(gotPaths, "skills")`). `gofmt -l`, `go vet`, and `go test -c` all pass cleanly, and both omission of `"skills"` and duplicate entries now fail AC4.
- F2: fixed and verified. `.trackers/z-nile/issues/f0743/f0743.md` Design item 6 and Implementation step 6 now: (1) place the `--track-harness` prompt strictly as Step 8 (after Step 7: Optional webhook URL), letting existing 6- and 7-line `strings.NewReader` fixtures in `TestWizardModes` and `TestInitRerun` hit EOF cleanly in `promptYesNo`; (2) initialize `trackDef` from `*cfg.TrackHarness` when non-nil else `cur.TrackHarness`, render `[y]`/`[n]` dynamically, and assign `upd.TrackHarness = &ans`; (3) guard `harness.PlanRepoWiringFromDisk` in `PlanApply` with `if !upd.ModelsOnly && cur.Root != ""`; and (4) add unit tests in `setup_test.go` covering interactive `WizardConfig.TrackHarness = true` with Enter accepting `true` and `PlanApply` with `cur.Root == ""`.
- `harvest.md` records `design-review-002` F1 (`erred zz-test, upstream z-design`) and F2 (`erred z-design`), matching Round 2's attributions.

No new defects found in the touched lines.

Verdict: approve
