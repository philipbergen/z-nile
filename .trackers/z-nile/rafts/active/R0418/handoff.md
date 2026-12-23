## 2026-12-22, f0670, step

### Decided and why
- Kept commit `24b4dd2b47` untouched on `R0418/1/f0670` (it already implements Steps 1–5 across all five packages and the two optional env seams `host.InitOptions.Env` and `proofcache.lookPathInEnv`).
- Did not edit `z-nile/lib/fence.sh` or `.trackers/z-nile/issues/active/f0670/check.sh` because both are outside this raft's scope (repository guard and sequestered check file).
- Stopped and escalated via `questions.md` and a `BLOCKED:` PR comment because headless `agy` runs inside an outer macOS sandbox that forbids nested `sandbox-exec` (`Operation not permitted`, exit 71), and `pickman_signal_jail` does not route `go run` through the `znlive` pre-jailed worker pool.

### Done and left
- Done: Code changes for `f0670` are committed and pushed in `24b4dd2b47`. `AC4` passes (`ac4_parallel_splits_test.go`). In `AC2`, `ac2_tests_preserved_test.go`, `cmd/zn`, `internal/host`, `internal/cmd/done`, `internal/cmd/proofcache`, and `internal/modtest` all passed. `gofmt -l` is empty and `go vet ./...` passed (AC3 reached `sigguard`).
- Left:
  - `AC1` (`pickman_signal_jail -- go run ./cmd/gobudget --budget 45s`) — blocked by nested `sandbox-exec` refusal in `agy` and also needs a quiet machine (load average was `56.51` to `98.57` during this run).
  - `AC2` (`internal/cmd/dispatch`) — `TestRunGateLandingLimit/bound:_it_is_finished` timed out under load (`./zn done exited 124 ()` instead of `exited 1 (train: pushing)`). Re-run on a quiet machine.
  - `AC3` (`pickman_signal_jail -- go run ./cmd/sigguard`) — blocked by nested `sandbox-exec` refusal in `agy`.
  - After all 4 ACs pass: append Verification log to `f0670.md`, `./zn finish f0670`, Phase 3 checks, `trace.md`, final review, and `./zn done R0418`.

### Key files
- `.trackers/z-nile/issues/active/f0670/check.sh`
- `z-nile/lib/fence.sh` (lines 629–670: `pickman_signal_jail` routes `go test` and `*.test` to `znlive`, not `go run`)
- `z-nile/go/internal/cmd/dispatch/run_test.go` (line 747: `TestRunGateLandingLimit/bound:_it_is_finished` load-sensitive 10s timeout)

### Tried and failed
- `./zn check f0670`: AC1 failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`; AC2 failed only on `TestRunGateLandingLimit/bound:_it_is_finished` (exit 124 under load 56+); AC3 failed on the same `signal-jail` refusal at `go run ./cmd/sigguard`; AC4 passed.
- Direct `/usr/bin/sandbox-exec -p '(version 1)(allow default)' /usr/bin/true`: failed with `sandbox-exec: sandbox_apply: Operation not permitted` (exit 71).
- Re-running `TestRunGateLandingLimit/bound:_it_is_finished` solo via `pickman_signal_jail -- go test ...`: failed with the same `signal-jail` refusal when the `znlive` pool was saturated (all 8 workers busy / fallback to nested `sandbox-exec` denied).
