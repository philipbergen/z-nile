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

## 2026-12-24, c0733, step

### Decided and why
- Diagnosed `f0475/doctor-cli.spec.luau:260` heartbeat failure inside `testpool`: `TMPDIR` under `.cache/.tmp/zp-daf0d7f3f752/w-83/pickman-run.r187` is 105 bytes, so `nc -lU "$sock"` failed with `nc: File name too long` (macOS `sun_path` limit is 103 usable bytes). Added a fallback to `{f.base}/s` when `#sock > 100` (with cleanup `rm -f "$sock"` after `wait`), keeping the original `TMPDIR` path when it fits and preserving all heartbeat assertions.
- Committed and ran `./zn finish c0733`, which passed cleanly (4/4 ACs, all static checks, Go tests, and all 4 overridden Luau specs).
- First dispatched `zz-review R0429 --mode final` stalled at 2400s (153,749 tokens); recorded its spend row and retried. Retry succeeded (313,007 tokens) with `Verdict: approve` and zero findings.
- Stopped at `./zn done R0429 --stage` because the shared `znlive` daemon restarted mid-run (first returning `znlive pool-exec: refused error: context canceled`, then reporting `"can_sandbox": false`), so `signal-jail` refuses to run inside this outer sandbox.

### Done and left
- Done and pushed on `R0429/1/c0733`:
  - `./zn finish c0733`: PASS (4/4 ACs, `stylua --check`, `selene`, `luau-lsp`, `skills --check`, `doctor --parity`, `gofmt`, `go vet`, all Go tests, `znlive` build, all 4 edited Luau specs).
  - `./zn promote-check R0429`: PASS.
  - `trace-001.md`: filled and verified (`./zn trace R0429 --check` -> `ok: R0429`).
  - `final-review-001.md`: committed (`Verdict: approve`, 0 findings).
  - Harvest checks: `SKIP harvest` (suspended in `origin/main:z-nile/settings.toml`).
- Left:
  - Restart the shared `znlive` daemon outside the outer sandbox so `can_sandbox` is `true`, then run `./zn done R0429 --stage` and `./zn done R0429`.

### Key files
- `.trackers/z-nile/issues/active/c0733/c0733.md`
- `.trackers/z-nile/rafts/active/R0429/R0429.md`
- `.trackers/z-nile/rafts/active/R0429/trace-001.md`
- `.trackers/z-nile/rafts/active/R0429/final-review-001.md`
- `z-nile/tests/acceptance/f0475/doctor-cli.spec.luau`

### Tried and failed
- `./zn done R0429 --stage` initially refused because `origin/R0429/1/c0733` was behind local `HEAD`; pushed `R0429/1/c0733` (`4fe074d3c..2910fe5ea`).
- First `./zn done R0429 --stage` run passed every spec it executed (`c0002`, `c0003`, `c0010`, `c0015`, `c0041`, etc.) before aborting with `znlive pool-exec: refused error: context canceled`.
- Second `./zn done R0429 --stage` run passed static checks (`format`, `lint`, `types`, `skills`, `parity`, `gofmt`, `go vet`), rebuilt `znlive`, and failed `go test (z-nile/go)` with `signal-jail: signal confinement could not be enforced on macOS`. `znlive pool-status` reported `"can_sandbox": false`.
