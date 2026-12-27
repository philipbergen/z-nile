## 2026-12-26, f0670, step

### Decided and why
- Replayed the 20 non-overlapping Go files from `70b3ba81e1` onto layer `R0541/1/f0670` and applied the 2-line `openWithEnv` allowlist update to `z-nile/tests/lib/cachepaths.luau` (keeping `origin/main`'s `Open(...)` line for `init.go:238`).
- Did not bypass `pickman_signal_jail` or restart the `znlive` daemon across the outer sandbox boundary after the daemon stopped during `./zn finish f0670`.
- Left draft PR #1687 open and wrote `questions.md` for the host daemon restart / finish resume.

### Done and left
- Done:
  - Removed initial untracked `handoff.md`, ran `./zn sync` and `./zn start R0541` (draft PR #1687).
  - Replayed 20 Go files from `70b3ba81e1` + 2-line `z-nile/tests/lib/cachepaths.luau` edit.
  - `go test -count=1 ./internal/znguards/...` passed (`0.016s`, `0.960s`).
  - `./zn explain f0670` passed (`contract 095b91ca... ok`).
  - `./zn check f0670` passed 4/4 ACs (exit 0, 8m17s): AC1 `gobudget --budget 140s` attempt 1 `2m51.413s` (load 13.72), attempt 2 `2m15.096s` (load 40.20, within 140s budget). AC2, AC3, AC4 PASS.
  - Committed `b1e8bd200a` and `2d9a91bb1a` (Verification log updated) and posted AC pass comment on PR #1687.
- Left:
  - Restart `znlive` live daemon on the host (stopped mid-run during `task-56` `./zn finish f0670`).
  - Run `./zn finish f0670` (once the daemon is running and machine load is reasonable).
  - Run `R0541/check.sh`, `./zn trace R0541`, `final-review-001` (`./zn dispatch zz-review R0541 --mode final`), and stage with `./zn done R0541 --stage`.

### Key files
- `.trackers/z-nile/issues/active/f0670/f0670.md` (Verification log updated)
- `z-nile/tests/lib/cachepaths.luau` (2-line `openWithEnv` allowlist update)
- `.cache/f0670-gobudget.txt` (passing AC1 report from `./zn check f0670`)
- 20 Go files replayed from `70b3ba81e1` (committed in `b1e8bd200a`)

### Tried and failed
- `./zn finish f0670` (`task-56`, 11m39s under load 40–53): AC1 failed with `znlive pool-exec: refused error: context canceled`, and AC2–AC4 then failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- `./zn live pool-status` reported `live daemon not running for /Users/philipbergen/code/pickman/.cache/live`.
- `./zn live pool-status --autostart` reported `outer sandbox prevents autostarting the default daemon`.
- Direct `pickman_signal_jail -- go run ./z-nile/go/cmd/sigguard --help` failed with the same `signal-jail` refusal because this headless session cannot nest `/usr/bin/sandbox-exec` without the host `znlive` daemon.
