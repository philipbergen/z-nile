## 2026-12-24, f0725, step

### Decided and why
- Implemented the full `f0725` design in Go (`internal/dream/artifact.go`, `internal/cmd/dream/artifact.go`, `internal/cmd/dream/dream.go`) and updated `z-nile/skills/zz-rules/SKILL.md`.
- Updated `z-nile/tests/tooling/live-cli.watch.txt` (required by `TestLiveSpecsWatchEveryGoSource`) and `z-nile/tests/lib/cachepaths.luau` (required by `TestZnGuardsTwin/cache-paths` for the new stdout message in `dream.go`).
- Did NOT edit sequestered `.trackers/z-nile/issues/active/f0725/acceptance/fixture_test.go` and did NOT relax `guardutil.WalkAt`, because `z-nile/tests/acceptance/f0533/model_test.go:200-207` explicitly requires `WalkAt` to reject a `.models.toml` missing `[activities.idea]`.
- Escalated via `questions.md` Q1 with 3 alternatives and recommendation to fix the sequestered `fixtureModels` constant in `f0725/acceptance/fixture_test.go`.

### Done and left
- Done: `internal/dream/artifact.go`, `internal/dream/artifact_test.go`, `internal/cmd/dream/artifact.go`, `internal/cmd/dream/artifact_test.go`, `internal/cmd/dream/dream.go`, `z-nile/skills/zz-rules/SKILL.md`, `live-cli.watch.txt`, `cachepaths.luau`.
- Green: `go test -count=1 ./internal/dream ./internal/cmd/dream ./internal/modtest` all pass; `./zn check f0725` passes AC1, AC2, AC3, AC5, AC6, AC7 (6/7).
- Verified with a temporary probe (`TestAC4FullProbe`, deleted) that using a complete `.models.toml` (`testModelsTOML`) makes AC4's spend row exact: `tokens=125`, `model=claude-sonnet-5-5-medium`, `wall=0.139`, `cpu=0.007`, `ai=0.063`, `test=""`, `cost_usd=0.0420`, `unmeasured=test`.
- Left: fix `fixtureModels` in `f0725/acceptance/fixture_test.go` (owner decision Q1), re-run `./zn check f0725` (expect 7/7), build `mutants.md`, append Verification log, `./zn finish f0725`, trace + final review, harvest, `./zn done R0479`.

### Key files
- `z-nile/go/internal/dream/artifact.go`
- `z-nile/go/internal/dream/artifact_test.go`
- `z-nile/go/internal/cmd/dream/artifact.go`
- `z-nile/go/internal/cmd/dream/artifact_test.go`
- `z-nile/go/internal/cmd/dream/dream.go`
- `z-nile/skills/zz-rules/SKILL.md`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/tests/lib/cachepaths.luau`
- `.trackers/z-nile/issues/active/f0725/acceptance/fixture_test.go` (sequestered blocker)

### Tried and failed
- `./zn check f0725` failed AC4 (`TestF0725AC4ModelMetricsAndCostUSD`): `withCost` and `noCost` rows had empty `cost_usd`, `model`, `tokens`, `cpu`, `ai` because `fixtureModels` in `f0725/acceptance/fixture_test.go` defines only `[activities.design-review]`.
- Probe confirmed `stderr=dream: doc audit skipped: .models.toml at ...: .models.toml: activities.idea has no setting for all`. Prep experiment E3 missed this because it ran a synthetic bash stub instead of compiled `./cmd/zn`.
