## 2026-12-24, c0132, step

### Decided and why
- Built the Design as written (REAPER report, PICKMAN_REAP_TOP, fencerules entry, zz-test Sweeper bullet). No deviation.
- Stopped before `./zn finish`: AC7 cannot run in a dispatched step (the dispatcher starts the model under `sandbox-exec`,
  `z-nile/go/internal/modelstep/runner.go:434`, and macOS cannot nest sandboxes). Guess G2 withdraws G1.

### Done and left
- Done: code committed on R0440/1/c0132; `./zn check c0132` 6/7 (AC1-AC6); six at-risk specs 53/0 with ZN_LUAU_SPECS=1.
- Left: AC7 and `./zn finish c0132` outside any sandbox; then trace skeleton, final review, done.
- `z-nile/check.sh --affected` is red here in `go test` only; the same 12 cases fail on a clone of origin/main here.

### Key files
- `z-nile/tests/lib/fence.luau` (REAPER), `z-nile/tests/lib/fencerules.luau`, `z-nile/skills/zz-test/SKILL.md`

### Tried and failed
- `./zn check c0132` with the Bash tool's sandbox override off: AC7 still "already inside a sandbox".
