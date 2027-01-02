## 2026-12-31, c0517, step

### Decided and why
- Implemented `./zn lessons --stats` in `z-nile/go/internal/cmd/lessons/stats.go` (same package as `lessons.go`) using `gitx.SessionReader` (`Walk("HEAD")`) and batched `git log --diff-filter=A --no-renames` as designed.
- Adapted `acceptance/stats_test.go` line 162 (`initFixtureRepo`) from `[projects.z-nile]` to valid `[[project]]` syntax (`G3`, `D3`) so real `projects.AtEnv` accepts the fixture without altering any assertion or invariant.
- Added `z-nile/go/internal/cmd/lessons/stats.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest` (`TestLiveSpecsWatchEveryGoSource`) passes.
- Ran `./zn finish c0517` with `GOFLAGS="-p=4" GOMAXPROCS=6` so all ~95 affected Go packages passed cleanly on a loaded host.

### Done and left
- Done: `c0517` implementation, unit tests (`stats_test.go`), CLI wiring, docs (`zz-rules/SKILL.md`), `guesses.md` (`G3`), `decisions.md` (`D3`), `Verification log`, `./zn check c0517` (2/2 PASS), and full `zn finish` preflight (all 95 Go packages PASS) squashed locally into `9aab485d35`.
- Left: push `R0624/1/c0517` once GitHub credentials are restored, complete `zn finish c0517` push, run Phase 3 (`R0624/check.sh`, `zn promote-check R0624`), commit `trace.md`, run final review (`zz-review --mode final`, including `Acceptance audit:` for `G3`), and finish Phase 5 (`Ready to merge` / `zn approve c0517`).

### Key files
- `z-nile/go/internal/cmd/lessons/stats.go`
- `z-nile/go/internal/cmd/lessons/stats_test.go`
- `z-nile/go/internal/cmd/lessons/lessons.go`
- `z-nile/go/cmd/zn/wave_a3.go`
- `z-nile/go/cmd/zn/main.go`
- `z-nile/skills/zz-rules/SKILL.md`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/c0517/acceptance/stats_test.go`

### Tried and failed
- Default `go test` parallelism during `zn finish` hit `signal: killed` and 5m package timeouts under heavy host load (`load averages: 30.76`); running with `GOFLAGS="-p=4" GOMAXPROCS=6` passed all 95 packages.
- Final `git push` inside `zn finish c0517` failed with `Invalid username or token` / `Authentication failed for 'https://github.com/philipbergen/z-nile.git/'` (stopped immediately per missing-credential rule).

## 2027-01-01, c0517, step

### Decided and why
- Stopped immediately on missing/invalid GitHub credentials in the re-run dispatch environment (`zz-execute` Stop conditions) rather than bypassing `GH_TOKEN`/`GIT_CONFIG_*` or holding review state locally without pushing.

### Done and left
- Done: verified `R0624/1/c0517` state (`f3afa7bebb` on top of `9aab485d35`), confirmed `origin/R0624/1/c0517` is still at `73e0cf08f0`, and confirmed `./zn work next R0624` is ready for `trace` (`trace-001.md`).
- Left: push `R0624/1/c0517` once `zn dispatch` injects a valid GitHub credential (or run interactively with the host `gho_` keyring token), run Phase 3 (`R0624/check.sh`, `zn promote-check R0624`), commit `trace-001.md`, run final review (`zz-review --mode final` with `Acceptance audit:` for `G3`), and finish Phase 5 (`Ready to merge`).

### Key files
- `.trackers/z-nile/rafts/active/R0624/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0624/questions.md`

### Tried and failed
- At T+0 of this fresh re-run, `git push --dry-run --force-with-lease origin R0624/1/c0517` failed with `remote: Invalid username or token. Password authentication is not supported for Git operations. fatal: Authentication failed for 'https://github.com/philipbergen/z-nile.git/'`, and `gh auth status` failed with `The token in GH_TOKEN is invalid` (HTTP 401 `Bad credentials`). The injected dispatch token is invalid immediately at launch, not expired after 60m.
