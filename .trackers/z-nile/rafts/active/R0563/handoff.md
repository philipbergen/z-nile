## 2026-12-27, f0815, step
### Decided and why
- Added shared pure validation module `z-nile/go/internal/trackerfmt/ownership.go` (`ValidateISODate`, `ValidatePOC`, `ValidateAssignees`, `SanitizeAssignees`, `ParseAssignees`) and wired optional ownership fields through `query`, `audit`, `livefacts`, `board`, `trackerindex` (using `tomlx.Parse`), and `web`, matching `f0815.md`.
- Checked `hasControlChar(raw)` before `strings.TrimSpace(raw)` in `ValidateAssignees` and `SanitizeAssignees` so trailing control characters (`"bad\n"`, `"\t"`) are rejected/dropped rather than trimmed silently (recorded as `D4` in `f0815/decisions.md`).
- Added `z-nile/go/internal/trackerfmt/ownership.go` and `ownership_test.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `TestLiveSpecsWatchEveryGoSource` in `internal/modtest` passes.

### Done and left
- Done: all production edits and unit tests for `f0815` implemented and committed on `R0563/1/f0815`; `f0815` `Verification log` and `decisions.md` (`D4`) updated; `acceptance/watch.txt` committed; `./zn check f0815` passed 5/5 ACs (AC1–AC5).
- Done: `origin/main:z-nile/settings.toml` has `mutants = "suspended"` and `lessons_harvest = "suspended"`.
- Done in `preflight static`: `types`, `skills`, `lessons`, `hooks`, `agents parity`, `go format`, `go vet`, `go build (znlive)`, and `go build (zn)` all passed.
- Left: `./zn finish f0815` needs `go test (z-nile/go)` to run under `pickman_signal_jail`, then Phase 3 whole-raft checks, `trace.md`, final adversarial review (`R0563` is `layers: reviewed` / `risk: normal`), and `./zn done R0563`.

### Key files
- `z-nile/go/internal/trackerfmt/ownership.go`, `ownership_test.go`
- `z-nile/go/internal/cmd/query/tributaries.go`, `tributaryfacts.go`, `list_test.go`, `tributaryfacts_test.go`
- `z-nile/go/internal/cmd/audit/audit.go`, `audit_test.go`
- `z-nile/go/internal/cmd/livefacts/approvalfacts.go`, `themefacts.go`, `model.go`, `unitsfacts.go`, `livefacts_test.go`
- `z-nile/go/internal/cmd/board/model.go`, `collect.go`, `board_test.go`
- `z-nile/go/internal/trackerindex/types.go`, `parse.go`, `index.go`, `webviews.go`, `itemview.go`, `trackerindex_test.go`
- `z-nile/go/internal/web/themes.go`, `units.go`, `themes_test.go`, `units_test.go`
- `z-nile/tests/tooling/live-cli.watch.txt`

### Tried and failed
- `./zn finish f0815` run 1: `go test (z-nile/go)` ran in `znlive pool-exec` and failed after 249.0s with `znlive pool-exec: refused error: context canceled`.
- `./zn finish f0815` runs 2 and 3: `go test (z-nile/go)` failed in 1.5s/8.6s with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- Checked `.cache/bin/znlive pool-status --dir /Users/philipbergen/code/pickman/.cache/live`: reports `"can_sandbox":false` (`workers:[]`), so the host `znlive` daemon with sandbox capability is no longer reachable from inside this sandbox.
