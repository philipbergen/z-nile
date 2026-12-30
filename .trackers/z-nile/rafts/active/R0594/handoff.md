## 2026-12-30, d0854, step
### Decided and why
- Implemented the three targeted fixes exactly as designed in `d0854.md`:
  1. `scanDispatchFiles` sets `staleReason = "missing"` when `!hasMeta` (skipped by default, labeled `[stale: missing]` under `--all`).
  2. `scanTrackerDocs` sets `stale = "empty-raft"` for non-done/non-retired rafts whose frontmatter `issues:` is `""`, `"[]"`, or `"[ ]"`.
  3. `ruledBulletRe` in `internal/questions/map.go` broadened to also match `(?i)\bRULED\s+[0-9]{4}-[0-9]{2}-[0-9]{2}\b`.
- Updated `TestRunMissingDispatchDirAndUnknownDispatchID`, added `TestRunStaleEmptyBacklogRaft`, and added inline `RULED` cases to `TestParseOpenHuman` (red-first verified before implementing).
- Recorded `zn decision none d0854` and appended `Verification log` to `d0854.md`.

### Done and left
- Done and committed on `R0594/1/d0854`: implementation, unit tests, `decisions.md`, `Verification log`.
- Verified green:
  - `zn check d0854` -> `3/3 criteria passed` (on retry and inside `zn finish d0854`).
  - `cd z-nile/go && GOTELEMETRY=off go test -count=1 ./internal/cmd/questions/... ./internal/questions/...` -> PASS (`29.206s`, `1.301s`).
  - `cd z-nile/go && GOTELEMETRY=off go test -count=1 -v ../tests/acceptance/f0730/questions_test.go` -> 5/5 PASS (`3.684s`).
  - `skills`, `lessons --stale` (suspended), `hooks`, `agents parity`, `gofmt`, `go vet`, `go build (znlive)`, `go build (zn)` -> all PASS.
- Left:
  - `zn finish d0854` (blocked by `preflight static` full `go test ./...` hitting host load/memory timeouts in 14 unrelated packages).
  - Phase 3 (`R0594/check.sh`, `zn promote-check R0594`), Phase 4 (final review), Phase 5 (`zn trace`, `zn done R0594` / `Ready to merge`).

### Key files
- `z-nile/go/internal/cmd/questions/questions.go`
- `z-nile/go/internal/cmd/questions/questions_test.go`
- `z-nile/go/internal/questions/map.go`
- `z-nile/go/internal/questions/map_test.go`
- `.trackers/z-nile/issues/active/d0854/d0854.md`
- `.trackers/z-nile/issues/active/d0854/decisions.md`

### Tried and failed
- `z-nile/check.sh --affected` (777.6s): `internal/cmd/questions` and `internal/questions` passed, but unrelated Go packages timed out / hit `signal: killed` under host load (`load averages: 37.86 33.24 32.70`, `data.kalloc.1024`: 5,998,688 elements).
- `zn finish d0854` (11m20s): `d0854 check.sh` passed 3/3, then `preflight static` failed in `go test` (653.7s) with 14 unrelated packages failing (`cmd/zn`, `cmd/znlive`, `approve`, `dispatch`, `done`, `model`, `ready`, `restack`, `sync`, `watchcmd`, `work`, `eval`, `livecmd`, `publish`) from 5m timeouts, `i/o timeout`, and `context deadline exceeded`.
- First run of `zn check d0854` printed `--- PASS: TestD0854AC1_SkipsMissingDispatchItems` and `ok command-line-arguments 41.647s` yet marked AC1 FAIL; retry passed 3/3 in 13s.
- Unstaged/removed auto-generated `acceptance/watch.txt` left by the failed `zn finish d0854` (`zn finish` regenerates it on retry).

## 2026-12-30, d0854, step
### Decided and why
- Ran `GOFLAGS="-p=4" zn finish d0854` to reduce parallel Go test CPU contention (load 30+) without skipping or modifying any check; all tests passed in 122.2s and the layer finished cleanly (`3a33b326df`).
- Recorded the final verification log (`bdef89c6da`), generated `trace-001.md` (`af434cd99f`), dispatched `final-review-001` on `gemini-4-neon-medium` (`Verdict: approve`, 0 findings), committed and pushed `final-review-001.md` + filled `trace-001.md` (`ec29c225fe`), and verified `zn trace R0594 --check --file .trackers/z-nile/rafts/active/R0594/trace-001.md` -> `ok: R0594`.
- Stopping before `zn done R0594 --stage` because the host `znlive` daemon exited when `/Users/philipbergen/code/pickman/.cache/bin/znlive` was replaced (`daemon.log`), so `pickman_signal_jail` refuses inside this sandbox.

### Done and left
- Done and pushed (`ec29c225fe` on `origin/R0594/1/d0854`):
  - `GOFLAGS="-p=4" zn finish d0854` -> exit 0 (2m46s, `go test` 122.2s, all pass).
  - `zn promote-check R0594` -> exit 0 (`promote-check OK`).
  - `zn dispatch zz-review R0594 --mode final` -> `Verdict: approve`, 0 findings (`gemini-4-neon-medium`, 114,326 tokens).
  - `zn trace R0594 --check --file .trackers/z-nile/rafts/active/R0594/trace-001.md` -> `ok: R0594`.
  - `zn lessons --uncovered R0594`, `--unattributed R0594`, `--check` -> SKIP (suspended).
- Left:
  - Restart the host `znlive` daemon (`can_sandbox: true`) outside the sandbox, then run `GOFLAGS="-p=4" zn done R0594 --stage` and `zn done R0594` (land).

### Key files
- `.trackers/z-nile/rafts/active/R0594/final-review-001.md`
- `.trackers/z-nile/rafts/active/R0594/trace-001.md`
- `.trackers/z-nile/issues/active/d0854/d0854.md`

### Tried and failed
- `zn finish d0854` (default parallelism, load 32.5): 5 unrelated Go packages timed out or contended (`cmd/zn`, `cmd/znlive`, `approve`, `dispatch`, `restack`). Fixed by `GOFLAGS="-p=4"`.
- `R0594/check.sh` (default parallelism and one `GOFLAGS="-p=4"` run at load 38-43): transient Go test failure in unrelated packages (`TestWorkWaitRefreshesConsent...`).
- `GOFLAGS="-p=4" zn done R0594 --stage` (3 attempts after `final-review-001`): first hit `znlive pool-exec: refused error: context canceled`, next two hit `signal-jail: signal confinement could not be enforced on macOS` because `znlive` exited (`the binary /Users/philipbergen/.cache/bin/znlive was replaced, exiting`).
