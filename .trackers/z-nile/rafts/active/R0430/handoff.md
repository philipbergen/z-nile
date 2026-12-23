## 2026-12-22, c0144, step
### Decided and why
- Built `z-nile/go/internal/termstyle/` (`mode.go`, `palette.go`, `layout.go`, `linefilter.go`, `metrics.go`, `tty_bsd.go`, `tty_linux.go`, `tty_other.go`, `termstyle_test.go`) as a zero-dependency leaf package with the gold-e palette and zero purple/magenta SGR codes.
- Plumbed `StdoutIsTTY` and `ColorMode` through `guardutil.Env`, `query.Options`, `cmd/zn/main.go` (handling both leading and command-level `--no-color`/`--color=auto|always|never`, stopping at `--`), and `wave_a3.go`, `wave_b.go`, `wave_b2.go`, `wave_c.go`, keeping host-tracker front-door runs at `ColorNever`.
- Kept the first line of `cmd/zn/main.go` usage as `usage: ./zn <command> ...` (pinned by `TestHelpPrintsTheUsage`) and documented `--no-color`/`--color` on the next line.
- Added all 9 `z-nile/go/internal/termstyle/*.go` files to `z-nile/tests/tooling/live-cli.watch.txt` to satisfy `TestLiveSpecsWatchEveryGoSource`.
- `z-nile/settings.toml` sets `mutants = "suspended"` and `lessons_harvest = "suspended"`.
### Done and left
- Done: full implementation across `internal/termstyle`, `guardutil`, `query`, `cmd/zn`, `status`, `list`, `members`, `busy`, `audit`, `workstreams`, `lessons`, `capture`, `spend`, `deliveryutil/checks.go`, `check/staged.go`, `check/promotecheck.go`, `metrics`, `zz-arch/SKILL.md`, and `live-cli.watch.txt`.
- Done: earlier `./zn check c0144` passed AC1, AC2, AC3, and AC4 (4/5); only AC5 failed on `TestLiveSpecsWatchEveryGoSource` and `TestHelpPrintsTheUsage`.
- Done: fixed both AC5 failures; verified `gofmt -l .`, `go vet ./...`, `go run ./cmd/sigguard .`, and `go test -count=1` across all 13 touched Go packages passed (24s).
- Left: re-run `./zn check c0144` once `znlive` is running outside this sandbox (or from an unsandboxed shell) to confirm 5/5 PASS under `pickman_signal_jail`, then `./zn finish c0144`, `trace.md`, final review (`zz-review --mode final`), and `./zn done R0430`.
### Key files
- `z-nile/go/internal/termstyle/` (`mode.go`, `palette.go`, `layout.go`, `linefilter.go`, `metrics.go`, `tty_*.go`, `termstyle_test.go`)
- `z-nile/go/cmd/zn/main.go`, `wave_a3.go`, `wave_b.go`, `wave_b2.go`, `wave_c.go`
- `z-nile/go/internal/cmd/guardutil/env.go`, `z-nile/go/internal/cmd/query/options.go`
- `z-nile/go/internal/cmd/status/status.go`, `query/list.go`, `query/find.go`, `query/workstreams.go`
- `z-nile/go/internal/cmd/busy/busy.go`, `audit/audit.go`, `lessons/lessons.go`, `capture/capture.go`, `spend/spend.go`, `metrics/metrics.go`
- `z-nile/go/internal/cmd/deliveryutil/checks.go`, `check/staged.go`, `check/promotecheck.go`
- `z-nile/tests/tooling/live-cli.watch.txt`, `z-nile/skills/zz-arch/SKILL.md`
### Tried and failed
- `./zn start R0430` created branch `R0430/1/c0144` but exited 1 because `/Users/philipbergen/code/pickman/.git/config` could not be locked (`Operation not permitted`) when setting upstream tracking. Switched onto `R0430/1/c0144` directly and ran `./zn focus c0144` (succeeded).
- Re-running `./zn check c0144` after fixing AC5 failed with `signal-jail: signal confinement could not be enforced on macOS` because `/Users/philipbergen/code/pickman/.cache/live/daemon.log` shows `znlive` exited (`the binary /Users/philipbergen/code/pickman/.cache/bin/znlive was replaced, exiting`) and the outer sandbox prevents nesting `/usr/bin/sandbox-exec`.
