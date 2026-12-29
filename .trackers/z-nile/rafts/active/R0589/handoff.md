## 2026-12-28, d0848, step

### Decided and why
- Fixed both `final-review-001.md` findings (`F1` non-deletion commit rescan/retry via `syncWithdrawnOnNonDeletionLocked`, `F2` removed dead `idx.withdrawn`/`idx.withdrawnCut` and unified `scheduleWithdrawnUnderLock`) in commit `150949638b`, with two new unit tests written red-first in `z-nile/go/internal/trackerindex/withdrawn_test.go`.
- Committed `final-refute-001.md` and ran final review round 2 (`final-review-002.md` on `gemini-4-neon-medium`); round 2 accepted both round 1 `F1` and `F2` and raised only procedural `F1 [high]` (re-run `zn finish d0848` to squash `150949638b` into the single layer finish commit and refresh `trace.md`).
- Stopped without bypassing `pickman_signal_jail` after `zn finish d0848` failed in `preflight static` `go test` with `sandbox-exec: sandbox_apply: Operation not permitted` (`zn live pool-status`: `can_sandbox: false`).

### Done and left
- Done: `150949638b` passes `gofmt`, `go vet`, `sigguard`, `go test -race -count=1 ./internal/trackerindex ./internal/livecmd` (task-37), `zn check d0848` (3/3 PASS), and `z-nile/check.sh --affected` (GATE PASSED, 139.9s).
- Done: `final-review-001.md`, `final-refute-001.md`, `final-review-002.md`, and `final-refute-002.md` are recorded on `R0589/1/d0848`.
- Left: from a host shell outside the outer macOS sandbox (or with a host `znlive` pool where `can_sandbox: true`), run `zn finish d0848`, regenerate `trace-001.md` / `trace.md` via `zn trace R0589`, verify `zn trace R0589 --check`, and run `zn done R0589`.

### Key files
- `z-nile/go/internal/trackerindex/index.go`
- `z-nile/go/internal/trackerindex/types.go`
- `z-nile/go/internal/trackerindex/withdrawn_test.go`
- `.trackers/z-nile/rafts/active/R0589/final-review-002.md`
- `.trackers/z-nile/rafts/active/R0589/final-refute-002.md`

### Tried and failed
- `zn finish d0848` inside this session's outer macOS sandbox failed in `preflight static` `go test`: `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` (also restored `.trackers/z-nile/issues/active/d0848/results.txt` deleted before failure).
