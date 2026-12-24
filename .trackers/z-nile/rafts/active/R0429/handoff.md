## 2026-12-23, c0733, step

### Decided and why
- Extracted `ParseVersionCommit`, `CommitMatches`, and `isHexCommit` into `z-nile/go/internal/release/version.go` and reused them in both `cmd/zn/install.go` and `internal/cmd/doctor/doctor.go` (single reader per format).
- In `doctor.go`, ran `zn version` and `git log -1 --format=%H origin/main -- z-nile` via `exec.CommandContext` (10s timeout) instead of `proc.RunBounded` because `proc.RunBounded` invokes `sh` from `PATH` for its lifeline, which fails when `/bin` is omitted from `PATH` (as in `TestC0733AC3_DoctorChecksZnOnPath`).
- Added `z-nile/go/internal/release/version.go` to `z-nile/tests/tooling/live-cli.watch.txt` to satisfy `TestLiveSpecsWatchEveryGoSource` (`znile/internal/modtest`).
- Narrowed the 4 overridden promoted Luau specs (`c0547/audit-skills-doctor.spec.luau`, `f0475/doctor-cli.spec.luau`, `f0475/setup-doctor.spec.luau`, `c0494/doctor-models.spec.luau`) with a stub `zn` that echoes `origin/main`'s `z-nile/` commit when present (else `0123456789ab`).
- Stopped without touching `f0475/doctor-cli.spec.luau:260` (an unrelated `rework --help` Unix-socket `nc -lU` heartbeat assertion) when it failed twice under this sandbox, preventing `./zn finish c0733`.

### Done and left
- Done and committed on `R0429/1/c0733`:
  - All `c0733` code, docs (`SETUP.md`, `z-nile/setup.sh`), unit tests, `live-cli.watch.txt`, and 4 overridden Luau specs.
  - `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, `stylua --check`, `selene`, `luau-lsp analyze`, `./zn skills --check`, `./zn doctor --parity`, `go build znlive`, `go build zn`, and all 66 Go packages in `go test` pass.
  - `./zn check c0733`: 4/4 ACs PASS.
  - `c0055/setup-run.spec.luau` (8/8), `c0547/audit-skills-doctor.spec.luau` (1/1), `f0475/setup-doctor.spec.luau` (1/1), and `c0494/doctor-models.spec.luau` (3/3) pass with `ZN_LUAU_SPECS=run`.
- Left:
  - Resolve the `f0475/doctor-cli.spec.luau:260` heartbeat failure (re-run `./zn finish c0733` outside this sandbox, or file a defect if it also fails on `origin/main`).
  - Run `./zn finish c0733`, Phase 3 whole-raft checks, trace skeleton, final review, and `./zn done R0429`.

### Key files
- `SETUP.md`
- `z-nile/setup.sh`
- `z-nile/go/internal/release/version.go`
- `z-nile/go/cmd/zn/install.go`, `z-nile/go/cmd/zn/install_test.go`
- `z-nile/go/internal/cmd/doctor/doctor.go`, `z-nile/go/internal/cmd/doctor/doctor_test.go`
- `z-nile/go/internal/cmd/checkdesign/checkdesign.go`, `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go`
- `z-nile/go/internal/cmd/work/workpick.go`, `z-nile/go/internal/cmd/work/work_test.go`
- `z-nile/go/internal/boundcmd/boundcmd_test.go`, `z-nile/go/internal/cmd/guardbash/guardbash_test.go`
- `z-nile/go/internal/proofcache/stages_test.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/tests/acceptance/c0547/audit-skills-doctor.spec.luau`
- `z-nile/tests/acceptance/f0475/doctor-cli.spec.luau`
- `z-nile/tests/acceptance/f0475/setup-doctor.spec.luau`
- `z-nile/tests/acceptance/c0494/doctor-models.spec.luau`

### Tried and failed
- `proc.RunBounded` for `zn version` and `git log` in `doctor.go` failed when `/bin` was not on `PATH` because `RunBounded` starts its lifeline via `exec.Command("sh", ...)`; switched to `exec.CommandContext` with a 10s timeout.
- Hardcoded `echo "zn 0123456789ab"` stub in `f0475/doctor-cli.spec.luau`, `f0475/setup-doctor.spec.luau`, and `c0494/doctor-models.spec.luau` failed because `trackerfix.new(...)` sets `origin/main`; updated stub to read `git log -1 --format=%H origin/main -- z-nile`.
- `./zn finish c0733` passed `c0733 check.sh` (4/4), `preflight static`, and 3 of 4 edited Luau specs, but failed on `tests/acceptance/f0475/doctor-cli.spec.luau:260` (`underListener({ "rework", "--help" })` -> `t.expect(has(beats(), '"beat"')).toBe(true)` returned `false`). Re-running `f0475/doctor-cli.spec.luau` alone reproduced the same line 260 failure (44.6s–48s), while running `nc -lU` + `./zn rework --help` outside `tests/run` succeeded immediately (`{"op":"beat",...}`).
