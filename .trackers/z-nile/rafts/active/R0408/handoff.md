## 2026-12-22, c0324, step

### Decided and why
- Removed leftover staged `.trackers/z-nile/issues/active/c0324/acceptance/watch.txt` and empty untracked `results.txt` from an interrupted earlier `./zn finish c0324` run (`finish.go:244` regenerates both).
- Added `t.Parallel()` to all three subtests of `TestIdeaPreservesProblemLinesEndToEnd` in `z-nile/go/internal/cmd/idea/idea_test.go` after `preflight static` failed only on `TestEveryTestIsParallelOrSaysWhy`.
- Stopped with `questions.md` rather than editing sequestered `check.sh` or out-of-scope `z-nile/lib/fence.sh` when AC3 hit macOS nested-sandbox refusal (`sandbox_apply: Operation not permitted`) inside this headless session.

### Done and left
- Done: `c0324` implementation committed (`03dbaf37aa`) and parallel-subtest fix committed on `R0408/1/c0324`.
- Done: Verified directly that `internal/modtest`, `internal/cmd/idea`, `internal/cmd/land`, `gofmt`, `go vet`, and `go run ./cmd/sigguard` all pass; `./zn finish c0324` also reported AC1 PASS and AC2 PASS via the `znlive` pool.
- Left: Run `./zn finish c0324` in an environment where `/usr/bin/sandbox-exec` is permitted (or after widening `fence.sh`'s `znlive` pool eligibility for `go vet` / `go run ./cmd/sigguard`), then complete Phase 4 final review and Phase 5 `done`.

### Key files
- `z-nile/go/internal/cmd/idea/idea_test.go` (added `t.Parallel()` to three subtests in `TestIdeaPreservesProblemLinesEndToEnd`)
- `z-nile/lib/fence.sh:639-644` (`znlive` pool fast path only matches `go test` / `*.test`, not `go vet` or `go run ./cmd/sigguard`)
- `.trackers/z-nile/issues/active/c0324/check.sh` (sequestered; AC3 wraps `go vet` and `go run ./cmd/sigguard` in `pickman_signal_jail`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0408/questions.md` (records Q1 with three options)

### Tried and failed
- `./zn finish c0324` (run 1, before parallel fix): hit item-check proof cache, passed `skills`, `agents parity`, `gofmt`, `go vet`, and all Go packages except `znile/internal/modtest` (`TestEveryTestIsParallelOrSaysWhy` on the three subtests). Fixed by adding `t.Parallel()`.
- `./zn finish c0324` (run 2, after parallel fix): invalidated proof cache, passed AC1 and AC2 via `znlive` pool, failed AC3 with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`. Confirmed `/usr/bin/sandbox-exec` exits 71 (`sandbox_apply: Operation not permitted`) in this session.

## 2026-12-22, c0324, step

### Decided and why
- Confirmed `d0749` (`7d80843922`) already landed on `origin/main` and widened `z-nile/lib/fence.sh:639` to match `go vet` and `go run` for the `znlive` pool, so the previous handoff's AC3 pool-matching blocker is resolved in code.
- Re-ran `./zn check c0324` (passed via proof cache `73fc1e2b8e76`) and `./zn finish c0324`, which failed in `preflight static` at `== go test (z-nile/go)` because both `/usr/bin/sandbox-exec` (exit 71, `sandbox_apply: Operation not permitted`) and the running `znlive` daemon (`pool-status` reports `"can_sandbox":false`) cannot apply macOS signal confinement in this environment.
- Removed the leftover staged `.trackers/z-nile/issues/active/c0324/acceptance/watch.txt` from the failed `./zn finish c0324` run and stopped with `questions.md` without modifying `fence.sh`, `check.sh`, or restarting `znlive`.

### Done and left
- Done: `c0324` implementation, tests, parallel-subtest fix, and `./zn check c0324` proof cache (`73fc1e2b8e76`) are all green on `R0408/1/c0324`.
- Left: Run `./zn finish c0324` once a `znlive` pool daemon with `"can_sandbox":true` is running (or from an environment where `/usr/bin/sandbox-exec` is permitted), then complete Phase 4 final review and Phase 5 `done`.

### Key files
- `.trackers/z-nile/rafts/active/R0408/handoff.md` (appended this entry)
- `z-nile/lib/fence.sh:639` (`go test`, `go vet`, and `go run` already eligible for `znlive` pool after `d0749`)
- `z-nile/check.sh:702-710` (`go test (z-nile/go)` wraps `go test` in `pickman_signal_jail`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0408/questions.md` (updated Q1)

### Tried and failed
- `./zn work next R0408`: reported `R0408 layer 1 c0324: finish c0324`.
- `./zn check c0324`: exit 0 (`proof-cache: hit item-check c0324 (73fc1e2b8e76)`).
- `./zn finish c0324`: exit 1 in `preflight static` — `skills`, `agents parity`, `go format`, `go vet`, `go build (znlive)`, and `go build (zn)` all passed; `== go test (z-nile/go)` failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- `/usr/bin/sandbox-exec -p '(version 1) (allow default)' /usr/bin/true`: exit 71 (`sandbox_apply: Operation not permitted`).
- `znlive pool-status` (both main checkout and worktree binaries): exit 0, returned `{"can_sandbox":false,"cpu_limit":1800,"goos":"darwin","seq":6852,"total_requests":0,...}`.
