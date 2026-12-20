## 2026-12-20, c0716, step

### Decided and why
- Applied all 16 exact hunks from `.trackers/z-nile/issues/active/c0716/acceptance/narrowed.spec.luau` to the 6 promoted specs and synced `z-nile/go/internal/porttest/port_golden_test.go` byte-for-byte.
- Stopped and escalated (wrote `questions.md` and left PR #1519 in draft) because AC1 and AC2 are mutually unsatisfiable inside `.worktree/R0381`:
  - Sequestered `AC1` pins `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau` byte-for-byte with `ZN_LIVE_SOCKDIR = tmp` (where `tmp = {fixture.physical(".")}/.cache/c0546-cli-basic/tmp`) and forbids modifying any Go file except `z-nile/go/internal/porttest/port_golden_test.go`.
  - In `/Users/philipbergen/code/pickman/.worktree/R0381`, `len("/Users/philipbergen/code/pickman/.worktree/R0381/z-nile/.cache/c0546-cli-basic/tmp/zl-501-d567911642cb.sock") == 107 > 100`.
  - `where.SocketPathIn` (`z-nile/go/internal/where/where.go:115`) falls back to `/tmp/zl-501-d567911642cb.sock` whenever `len(p) > 100`.
  - The macOS spec jail denies binding Unix sockets in `/tmp`, so `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`hotlist_test.go:66`) fails with `bind: operation not permitted`.

### Done and left
- Done:
  - Started layer `R0381/1/c0716` (draft PR #1519) and focused `c0716`.
  - Confirmed red baseline on `c0716/acceptance/narrowed.spec.luau` (2 passed, 5 failed).
  - Applied all 16 hunks and synced `z-nile/go/internal/porttest/port_golden_test.go`.
  - `stylua --check` and `selene` passed on all 5 Luau specs (`0 errors, 0 warnings, 0 parse errors`).
  - `./zn check c0716` ran: AC1 PASS, AC3 PASS, AC2 44/45 passed (only `TestHotListFallsBackInCleanDivergedLinkedWorktree` failed on `/tmp` socket bind).
  - `c0266/docs.spec.luau` passed because `d0595` already landed on `origin/main`.
- Left:
  - Owner decision on `questions.md` Q1 (update `c0716`'s sequestered pin to use a short `TMPDIR` or fix `hotlist_test.go` / `where.SocketPathIn` separately).
  - Once resolved, rerun `./zn check c0716`, finish `c0716`, run whole-raft verification, trace, and final review.

### Key files
- `.trackers/z-nile/issues/active/c0716/acceptance/narrowed.spec.luau` (sequestered pin of `ZN_LIVE_SOCKDIR = tmp`)
- `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau` (`goEnv` and `base` path)
- `z-nile/go/internal/where/where.go:111-119` (`SocketPathIn` 100-byte fallback to `/tmp`)
- `z-nile/go/internal/cmd/query/hotlist_test.go:66` (failing `net.Listen("unix", sock)`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0381/questions.md` (Q1 options)

### Tried and failed
- Setting `ZN_LIVE_SOCKDIR = tmp` as prescribed by `c0716`'s hunk: passes AC1's pin but still falls back to `/tmp` because the worktree `tmp` socket path is 107 bytes (> 100-byte limit in `where.SocketPathIn`), causing `AC2` to fail `TestHotListFallsBackInCleanDivergedLinkedWorktree` with `bind: operation not permitted`.
