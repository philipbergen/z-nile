## 2026-12-22, d0587, step

### Decided and why
- Kept all 8 modified implementation and unit-test files as drafted because `AC4` (`gofmt`, `go vet`, `sigguard`, and `./internal/cmd/{checkdesign,ready,status,deliveryutil}`) passes and `AC1`/`AC3` pass via `znlive pool-exec --kind signal`.
- Did not edit the sequestered `acceptance/fixture_test.go` or weaken `MainCheckoutGuards` to hide the fixture bug; escalated via `questions.md` and PR `#1568` `BLOCKED:` comment per `zz-execute` stop conditions.

### Done and left
- Done: `checkdesign.StagedItem`, `deliveryutil.cpTouchedText` / `cpPresentInPaths` / `LintCheckSnapshot`, `cmd/zn/wave_a3.go` (`checkDesignCheckPaths`), `ready.go` (`lintReadySnapshot` / `lintReadySnapshotAt` / `if !reissue`), `status.go` (`LintStagedCheck` / `LintCheckItem` after `checkdesign.RefusalAt`), and unit tests in `deliveryutil_test.go`, `ready_test.go`, `status_test.go`.
- Done (verified): `AC4` PASS via `./zn check d0587`; `TestD0587AC1_CheckDesign` PASS (13.95s) and `TestD0587AC3_StatusPrepared` PASS (9.34s) via `znlive pool-exec --kind signal`.
- Left: Fix `acceptance/fixture_test.go:66` (missing `/.trackers/*/rafts/active/*/prompt.md` in `.gitignore`), rerun `./zn check d0587` outside the outer sandbox or with `ZN_TEST_POOL=on`, build `mutants.md`, finish layer with `./zn finish d0587`, run `trace.md`, final review, harvest, and `Ready to merge`.

### Key files
- `.trackers/z-nile/issues/active/d0587/acceptance/fixture_test.go` (line 66: `.gitignore` missing `/.trackers/*/rafts/active/*/prompt.md`)
- `.trackers/z-nile/issues/active/d0587/acceptance/ac2_ready_test.go` (lines 48–53: `ready c0013` writes untracked `prompt.md`, then `ready R0012` fails `MainCheckoutGuards`)
- `z-nile/go/cmd/zn/wave_a3.go`
- `z-nile/go/internal/cmd/checkdesign/checkdesign.go`
- `z-nile/go/internal/cmd/deliveryutil/checkpaths.go`
- `z-nile/go/internal/cmd/ready/ready.go`
- `z-nile/go/internal/cmd/status/status.go`

### Tried and failed
- `./zn check d0587` failed AC1–AC3 with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` because `ac.sh` sets `ZN_LIVE=off` (disabling `znlive` pool in `z-nile/lib/fence.sh:620`) and this outer macOS sandbox denies nested `sandbox-exec`.
- Running AC1–AC3 directly via `znlive pool-exec --kind signal` ran them under real signal confinement: AC1 PASS, AC3 PASS, AC2 failed at `ready R0012` with `the main checkout is not clean: ?? .trackers/z-nile/rafts/active/R0020/prompt.md`.
