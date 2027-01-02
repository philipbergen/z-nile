## 2027-01-01, c0258, step

### Decided and why
- Implemented unified `-h`/`--help` in `z-nile/go/cmd/zn/main.go` via `cli.WantsHelp`/`cli.UsageOf`, keeping the 14-entry `selfHelpCommands` allowlist so promoted custom `--help` specs stay intact.
- Implemented `z-nile/go/internal/cmd/land/race.go` (`PushTries = 10`, `Next`, `Touched`, `ClassifyStart`) shared by `land.go` and `staged.go`, with `publish.BrokerNoAnswer` stop, `trackerstate.CheckEach` + `Touched` regate, `alreadyLanded`, and silent-push `contains` handling.
- Added `usage.go` and `race.go` to `z-nile/tests/tooling/live-cli.watch.txt` for `TestLiveSpecsWatchEveryGoSource`, and worded the `stage` usage entry without `.cache/plumbing/` for `TestZnGuardsTwin/cache-paths`.

### Done and left
- Done: all 5 implementation steps, all unit/integration tests, `zn check c0258` (5/5 ACs PASS), full `zn finish c0258` static preflight + 100+ Go packages PASS, layer squashed locally at `bc94198484` on `R0625/1/c0258`.
- Left: push `R0625/1/c0258` with a fresh credential, post `c0258 done: 5/5 ACs PASS` on PR #1830, run per-layer code review (`review-001.md`), whole-raft `check.sh`, `trace-001.md` + `final-review-001.md`, and `Ready to merge`.

### Key files
- `z-nile/go/internal/cmd/cli/{flags,usage,usage_test}.go`
- `z-nile/go/cmd/zn/{main,help_test}.go`
- `z-nile/go/internal/cmd/{run/run,run/run_test,approve/walk,rework/rework}.go`
- `z-nile/go/internal/publish/publish.go`
- `z-nile/go/internal/cmd/land/{race,race_test,land,land_test,staged,staged_test}.go`
- `z-nile/skills/zz-rules/SKILL.md`, `z-nile/skills/z-idea/lessons/confirm-landed-before-removing.md`, `z-nile/README.md`, `z-nile/tests/tooling/live-cli.watch.txt`

### Tried and failed
- `zn finish c0258` timed out on `go test` under heavy sibling-worktree load (load 56–121) until run with `GOFLAGS=-p=4` when sibling workers were mostly idle, at which point all Go packages passed.
- Final `git push` inside `zn finish c0258` failed with `remote: Invalid username or token. Password authentication is not supported for Git operations` (credential expired after ~1h52m).
