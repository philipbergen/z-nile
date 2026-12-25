## 2026-12-24, f0743, step

### Decided and why
- Imported `znile/internal/projects` in `z-nile/go/internal/harness/repo_fs.go` (edge adapter only) so `z-nile/projects.toml` keeps one shared reader (`zz-arch` rule 5) instead of duplicating a TOML parser; `skills_sync.go`, `skills_fs.go`, and `repo_merge.go` remain stdlib-only.
- Updated `TestWaveB3SyncRefresh` in `z-nile/go/cmd/zn/wave_b3_test.go` to mock `f.d.refreshSkills` (its mock `rebuildZn` does not create an executable at `userBin`, matching the update to `TestInstallFromACheckoutBuildsOriginMain`).
- Did not touch sequestered `.trackers/z-nile/issues/active/f0743/acceptance/harness_test.go` or weaken `znguards` / `DetectHarnesses`; escalated two test-fixture defects in `harness_test.go` via `questions.md` and a `BLOCKED:` PR comment.

### Done and left
- Done: all 8 implementation steps except `mutants.md` and `./zn finish f0743` — `znbuild.sh`, `internal/assets`, `internal/boundcmd`, new `internal/harness` package + unit tests, `internal/host/settings.go`, `internal/setup`, `cmd/zn/{main,install,init}.go` + tests, `zz-arch/SKILL.md`, `live-cli.watch.txt`.
- Verified passing: AC1, AC2, AC5 in `./zn check f0743` (`task-93`); `gofmt -l .`, `go vet ./...`, `go run ./cmd/sigguard .`, `go test ./internal/assets ./internal/boundcmd ./internal/harness ./internal/setup ./internal/cmd/hook ./cmd/zn ./internal/modtest`, `TestLiveSpecsWatchEveryGoSource`, and `repoguards` (`TestArchitecture`, `TestCachePaths`, `TestRepoFence`, `TestScanningLoops`, `TestSpecIsolation`).
- Left: fix the two sequestered defects in `acceptance/harness_test.go` (AC3 line 575, AC4 line 787) once the owner rules, re-run `./zn check f0743` (to confirm 6/6 PASS inside `check.sh`, including AC5/AC6 via the pool), record `mutants.md`, finish layer `f0743`, run final review and `trace.md`, and land `R0449`.

### Key files
- `z-nile/lib/znbuild.sh`
- `z-nile/go/internal/assets/{assets,assets_embed,assets_test}.go`
- `z-nile/go/internal/boundcmd/{hook,boundcmd_test}.go`
- `z-nile/go/internal/harness/{skills_sync,skills_fs,repo_merge,repo_fs,harness_test}.go`
- `z-nile/go/internal/host/settings.go`
- `z-nile/go/internal/setup/{setup,wizard,setup_test}.go`
- `z-nile/go/cmd/zn/{main,install,init,install_test,init_test,wave_b3_test}.go`
- `z-nile/skills/zz-arch/SKILL.md`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0743/acceptance/harness_test.go` (sequestered; do not edit during execution)

### Tried and failed
- AC3 in `./zn check f0743` failed at `harness_test.go:686` (`finish f0001`): `scanning-loops: read z-nile/tests/lib/loops.luau: no such file or directory` because `harness_test.go:575` skips all of `z-nile/tests` when copying the fixture, while `c0720` (`7978d3778`) moved `scanning-loops`, `cache-paths`, and `repo-fence` into Go preflight (`z-nile/go/internal/cmd/preflight/preflight.go:140-145`) reading `z-nile/tests/lib/*.luau`.
- AC4 in `./zn check f0743` failed at `harness_test.go:933` (`hostB should not have created .agents`): `harness_test.go:787` appends `stripWrapperBins(os.Getenv("PATH"))` to `claudeEnv`, which includes `/Users/philipbergen/.local/bin` where real `agy` and `agent` binaries exist on this machine.
- Second `./zn check f0743` run hit a transient `znlive pool-exec: refused error: context canceled` on AC5 and `signal-jail` nested-sandbox refusal on AC6; direct `go test` on all AC6 packages passed right after.

## 2026-12-24, f0743, step

### Decided and why
- Kept sequestered `.trackers/z-nile/issues/active/f0743/acceptance/harness_test.go` untouched and did not weaken `znguards` or `finish.go` (`zz-arch` rule 7, fail-closed guards).
- Did not pass `PICKMAN_FENCE_SPECS=1` around `./zn check` or `./zn finish` as a workaround, because `./zn finish f0743` and `./zn done R0449` invoke `check.sh` directly without it.
- Noted `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"` and `lessons_harvest = "suspended"`.
- Escalated the remaining AC3 fixture defect in `harness_test.go` via `questions.md` and a `BLOCKED:` comment on draft PR #1593.

### Done and left
- Done: `./zn check f0743` now passes **5/6** (AC1, AC2, AC4, AC5, AC6 all PASS in `task-24`, 7m35s).
- Left: fix AC3's slim fixture env in sequestered `acceptance/harness_test.go:554-558` (add `"PICKMAN_FENCE_SPECS=1"`, `"ZN_LIVE=off"`, `"PICKMAN_WATCH_NET=off"` so `finish f0001` skips repo-wide preflight like all other Go fixture tests), re-run `./zn check f0743`, run `./zn finish f0743`, run the per-layer review (`layers: reviewed`, `risk: risky`), write `trace.md`, run final review, and run `./zn done R0449 --stage` / mark ready.

### Key files
- `.trackers/z-nile/issues/active/f0743/acceptance/harness_test.go` (lines 554-558, 575, 686; sequestered)
- `z-nile/go/internal/cmd/preflight/preflight.go` (lines 29-37: ordered preflight steps)
- `z-nile/go/internal/cmd/deliveryutil/guesscheck.go` (lines 584-597: `DoneGate` / `PreflightGate`)
- `z-nile/go/internal/znguards/{scanningloops,cachepaths,repofence}.go`
- `.trackers/z-nile/issues/active/f0743/f0743.md` (Verification log updated)

### Tried and failed
- `./zn check f0743` (`task-24`): AC1, AC2, AC4, AC5, AC6 PASS; AC3 failed at `harness_test.go:686` (`finish f0001`) in `preflight scanning-loops` because `loops.ALLOWED` lists `portal/scripts/cicd.luau`, `portal/scripts/lib/lease.luau`, `portal/scripts/lib/opencloud.luau`, and `z-nile/tests/run.luau`, none of which exist in the slim fixture repo. Even past `scanning-loops`, `preflight.go:29-37` also runs `c0193-tree` (missing `tests/run.luau` and `c0193/tree.spec.luau`), `c0077-cache-paths` (requires `scripts/` entries in `cachepaths.ALLOWED`), and `repo-fence` (requires all `fencerules.ALLOWED` test files when `z-nile/check.sh` exists).
- Probing `TestF0743AC3_SyncAndDoneRefreshUserSkills` with `PICKMAN_FENCE_SPECS=1` under `./zn run --time 180` + `pickman_signal_jail` failed immediately with `signal-jail: signal confinement could not be enforced on macOS` (nested sandbox refusal inside `./zn run`), so that probe was not run.

## 2026-12-24, f0743, step

### Decided and why
- Kept sequestered `.trackers/z-nile/issues/active/f0743/acceptance/harness_test.go` untouched and did not change `trace.IsSourcePath` (it intentionally matches `watch.sourceOf` by excluding `.md` and `/skills/` across the whole repo).
- Escalated the single remaining AC3 fixture defect (`harness_test.go:715` writing `z-nile/skills/z-idea/SKILL.md:1` instead of `none` in the generated `trace.md` `code` cell) via `questions.md` and a `BLOCKED:` comment on draft PR #1593.

### Done and left
- Done: `./zn check f0743` passes **5/6** (AC1, AC2, AC4, AC5, AC6 all PASS in 4m32s). Inside AC3, all three `sync` sub-checks, `start R0001`, `finish f0001`, `trace R0001`, and `R0001/check.sh` (`1/1 criteria passed`) now pass.
- Left: change `z-nile/skills/z-idea/SKILL.md:1` to `none` at `harness_test.go:715` via owner prep, re-run `./zn check f0743` (expected 6/6 PASS), run `./zn finish f0743`, review, `trace.md`, and `./zn done R0449 --stage` / ready to land.

### Key files
- `.trackers/z-nile/issues/active/f0743/acceptance/harness_test.go` (lines 715, 729; sequestered)
- `z-nile/go/internal/cmd/trace/trace.go` (lines 1031-1033, 1114-1127: `IsSourcePath`)
- `.trackers/z-nile/issues/active/f0743/f0743.md` (Verification log updated)

### Tried and failed
- `./zn check f0743` (`task-25`, 4m32s): AC1, AC2, AC4, AC5, AC6 PASS; AC3 failed at `harness_test.go:729` (`done R0001`) because `trace --check` reported `row f0001:P1|S1|S2|AC1, code: stack changed no source file (expected "none")`.
