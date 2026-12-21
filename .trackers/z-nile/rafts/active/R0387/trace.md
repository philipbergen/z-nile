# Trace: R0387

Commit: 7978d377893de336400d52ab3ce0a37a1b1162d0

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0720:P1: Port active z-nile guard/meta Luau specs to Go and require Go acceptance tests for new/redesigned z-nile issues (games stay Luau) | .trackers/z-nile/issues/active/c0720/c0720.md:41 | .trackers/z-nile/issues/active/c0720/check.sh:60, .trackers/z-nile/issues/active/c0720/check.sh:61 | z-nile/go/internal/znguards/repofence.go:23, z-nile/check.sh:767 |
| c0720:AC1: `z-nile/skills/zz-test/SKILL.md` and `z-nile/skills/z-design/SKILL.md` require Go (`*_test.go`) acceptance tests for every new or redesigned z-nile issue while keeping Roblox projects on `.spec.luau` and noting the `risk: easy` `EasyNote` boundary. | .trackers/z-nile/issues/active/c0720/c0720.md:164 | .trackers/z-nile/issues/active/c0720/check.sh:59 | z-nile/tests/lib/suspend.luau:40 (doc rule in z-nile/skills/z-design/SKILL.md and z-nile/skills/zz-test/SKILL.md) |
| c0720:AC2: Native Go tests under `z-nile/go/internal/znguards/...` cover all six suites (`RepoFence`, `SpecIsolation`, `Architecture`, `CachePaths`, `ScanningLoops`, `SignalJail`), reject planted violations in a `go test -overlay` probe, and pass with zero Lune invocations on `PATH` and zero skips or failures. | .trackers/z-nile/issues/active/c0720/c0720.md:65 | .trackers/z-nile/issues/active/c0720/check.sh:60 | z-nile/go/internal/znguards/repofence.go:23, z-nile/go/internal/znguards/specisolation.go:71, z-nile/go/internal/znguards/architecture.go:17, z-nile/go/internal/znguards/cachepaths.go:128, z-nile/go/internal/znguards/scanningloops.go:295, z-nile/go/internal/znguards/signaljail.go:54 |
| c0720:AC3: Core z-nile gate callers (`z-nile/check.sh`, `zn preflight`, `zn finish`, `deliveryutil/promoted.go`, `check/staged.go`) and `suspend.GUARDS` execute Go guards with zero Lune calls for the six ported specs (verified structurally and behaviourally using a freshly built standalone `zn` binary against scratch fixtures with `ZN_LAUNCHER_TOP`/`ZN_STAGE_*` stripped and a logging trap `lune`). | .trackers/z-nile/issues/active/c0720/c0720.md:141 | .trackers/z-nile/issues/active/c0720/check.sh:61 | z-nile/check.sh:767, z-nile/go/internal/cmd/preflight/preflight.go:33, z-nile/go/internal/cmd/finish/finish.go:315, z-nile/go/internal/cmd/deliveryutil/promoted.go:97, z-nile/go/internal/cmd/check/staged.go:192, z-nile/tests/lib/suspend.luau:40 |
| c0720:AC4: `cmd/goaffected` selects `./internal/znguards/repoguards` for guard-watched paths without cascading into `./cmd/zn` or `./internal/porttest` on paths outside the existing `z-nile/lib` row (`z-nile/tests/tooling/sample.spec.luau`, `scripts/hooks/pre-bash.sh`), while keeping `AlwaysOn()` at `["internal/modtest"]`. | .trackers/z-nile/issues/active/c0720/c0720.md:123 | .trackers/z-nile/issues/active/c0720/check.sh:62 | z-nile/go/internal/goaffected/goaffected.go:58, z-nile/go/internal/modtest/znguards_twin_test.go:13 |
| c0720:AC5: Go hygiene checks (`gofmt`, `go vet`, `sigguard`, `internal/modtest`, `internal/goaffected`, `internal/watchmap`, `internal/web`, `internal/cmd/preflight`, `internal/cmd/finish`, `internal/cmd/deliveryutil`, `internal/cmd/check`, `internal/proofcache`) pass and no Roblox project `tests/` tree or legacy z-nile `.spec.luau` file is modified/deleted. | .trackers/z-nile/issues/active/c0720/c0720.md:189 | .trackers/z-nile/issues/active/c0720/check.sh:63 | z-nile/go/internal/modtest/znguards_twin_test.go:13, z-nile/go/internal/proofcache/proofcache.go:147 |
| c0720:AC6: The five overridden promoted specs (pinned whole byte-for-byte against `merge-base` + exact reviewed hunks by `acceptance/pin_overrides.py`), updated `gate-engine-guards.spec.luau`, preserved skill-doc specs (`c0460`, `c0493/select-isolation`), and unedited related guard specs pass under `ZN_LUAU_SPECS=run`, and `z-nile/check.sh --affected` passes. | .trackers/z-nile/issues/active/c0720/c0720.md:276 | .trackers/z-nile/issues/active/c0720/check.sh:64 | z-nile/tests/lib/suspend.luau:40, z-nile/tests/lib/cachepaths.luau:419, z-nile/tests/lib/fencerules.luau:182 |
| c0720:AC7: (none) | .trackers/z-nile/issues/active/c0720/c0720.md:302 | .trackers/z-nile/issues/active/c0720/check.sh:64 | z-nile/go/internal/znguards/luautables.go:1 (no Judged criteria) |
| c0720:AC8: (none) | .trackers/z-nile/issues/active/c0720/c0720.md:305 | .trackers/z-nile/issues/active/c0720/check.sh:64 | z-nile/go/internal/znguards/luautables.go:1 (no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0720:P1, c0720:AC3, c0720:AC6 |
| z-nile/go/internal/cmd/check/staged.go | c0720:P1, c0720:AC3, c0720:AC5 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0720:P1, c0720:AC3, c0720:AC5 |
| z-nile/go/internal/cmd/deliveryutil/promoted.go | c0720:P1, c0720:AC3, c0720:AC5, c0720:AC6 |
| z-nile/go/internal/cmd/finish/finish.go | c0720:P1, c0720:AC3, c0720:AC5, c0720:AC6 |
| z-nile/go/internal/cmd/finish/guards_test.go | c0720:AC3, c0720:AC5 |
| z-nile/go/internal/cmd/preflight/preflight.go | c0720:P1, c0720:AC3, c0720:AC5, c0720:AC6 |
| z-nile/go/internal/cmd/preflight/preflight_test.go | c0720:AC3, c0720:AC5 |
| z-nile/go/internal/goaffected/goaffected.go | c0720:AC4, c0720:AC5 |
| z-nile/go/internal/goaffected/goaffected_test.go | c0720:AC4, c0720:AC5 |
| z-nile/go/internal/modtest/znguards_twin_test.go | c0720:AC4, c0720:AC5 |
| z-nile/go/internal/proofcache/proofcache.go | c0720:AC3, c0720:AC5, c0720:AC6 |
| z-nile/go/internal/znguards/architecture.go | c0720:P1, c0720:AC2, c0720:AC3 |
| z-nile/go/internal/znguards/cachepaths.go | c0720:P1, c0720:AC2, c0720:AC3 |
| z-nile/go/internal/znguards/fencerules.go | c0720:P1, c0720:AC2, c0720:AC3 |
| z-nile/go/internal/znguards/luautables.go | c0720:P1, c0720:AC2, c0720:AC3, c0720:AC7, c0720:AC8 |
| z-nile/go/internal/znguards/luautables_test.go | c0720:AC2, c0720:AC5 |
| z-nile/go/internal/znguards/repofence.go | c0720:P1, c0720:AC2, c0720:AC3 |
| z-nile/go/internal/znguards/repoguards/architecture_test.go | c0720:AC2, c0720:AC4 |
| z-nile/go/internal/znguards/repoguards/cachepaths_test.go | c0720:AC2, c0720:AC4 |
| z-nile/go/internal/znguards/repoguards/repo_test.go | c0720:AC2, c0720:AC4 |
| z-nile/go/internal/znguards/repoguards/repofence_test.go | c0720:AC2, c0720:AC4 |
| z-nile/go/internal/znguards/repoguards/scanningloops_test.go | c0720:AC2, c0720:AC4 |
| z-nile/go/internal/znguards/repoguards/signaljail_test.go | c0720:AC2, c0720:AC4, c0720:AC6 |
| z-nile/go/internal/znguards/repoguards/specisolation_test.go | c0720:AC2, c0720:AC4 |
| z-nile/go/internal/znguards/scanningloops.go | c0720:P1, c0720:AC2, c0720:AC3 |
| z-nile/go/internal/znguards/signaljail.go | c0720:P1, c0720:AC2, c0720:AC6 |
| z-nile/go/internal/znguards/specisolation.go | c0720:P1, c0720:AC2, c0720:AC3 |
| z-nile/go/internal/znguards/znguards_test.go | c0720:AC2, c0720:AC5 |
| z-nile/tests/lib/cachepaths.luau | c0720:AC2, c0720:AC5, c0720:AC6 |
| z-nile/tests/lib/fencerules.luau | c0720:AC2, c0720:AC5, c0720:AC6 |
| z-nile/tests/lib/suspend.luau | c0720:P1, c0720:AC1, c0720:AC3, c0720:AC6 |
