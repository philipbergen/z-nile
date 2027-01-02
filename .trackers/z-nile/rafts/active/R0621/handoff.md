## 2026-12-31, f0767, step

### Decided and why
- Aligned approval-baseline cohort in `internal/approvallessons/match.go` with sequestered `TestAC1` (`f0101`/`f0102`/`f0103`): clean human-approved tickets (`Approved && len(Rejections) == 0`) with `>= 2` in `(type, tributary)` emit `[approval]` after `[rejection]`.
- Recorded `G1` (`--step build`) and `D4` in `decisions.md` for minimal fixture adaptation in `acceptance/approvallessons_test.go` (`reworkEntry` emits `patch <40-hex>` for `stage == "code"` so canonical `trackerfmt.ParseRework` stays intact).
- Used `GOMAXPROCS=4` for `./zn finish f0767` so all 90 Go packages pass without transient macOS process-contention kills.

### Done and left
- Done: all code, unit tests, skill docs, `5/5` ACs (`./zn check f0767`), `90/90` Go packages, and static/guard checks passed; local finish commit `368a3d1317` created on `R0621/1/f0767`.
- Left: push `R0621/1/f0767` (blocked by 401 invalid `GH_TOKEN`), complete `./zn finish f0767` push, run Phase 3 whole-raft `check.sh` / `promote-check`, commit `trace.md`, and run final adversarial review (`zz-review --mode final`).

### Key files
- `z-nile/go/internal/approvallessons/{history,match,load,approvallessons_test}.go`
- `z-nile/go/internal/cmd/lessons/{approval,lessons,lessons_test}.go`
- `z-nile/go/internal/cmd/approve/{gather,run,approve_test}.go`
- `z-nile/go/cmd/zn/{wave_a3,main}.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/skills/{z-design,z-approve}/SKILL.md`
- `.trackers/z-nile/issues/active/f0767/{f0767.md,decisions.md,guesses.md,acceptance/approvallessons_test.go}`

### Tried and failed
- Bare `./zn finish f0767` and `GOFLAGS=-p=3` / `GOFLAGS=-p=2` hit transient macOS `signal: killed` / 5m timeouts under concurrent package/test load; `GOMAXPROCS=4 ./zn finish f0767` passed 90/90 packages cleanly before failing at `git push` due to invalid `GH_TOKEN`.
