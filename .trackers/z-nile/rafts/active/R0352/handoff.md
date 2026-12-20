## 2026-12-20, c0248, step
### Decided and why
- Applied the owner's Q1/Q2 waiver (`answered-1.md`) to `layers-land.spec.luau` and `dispatch-work.spec.luau`, then fixed every code defect surfaced by `./zn check c0248`, `finish`, `restack`, and `final-review-001` (F1-F8, F10, F11) without weakening Rule 11, Rule 12, `trace --check`, `TakeDerivedSpend`, or `dispatch` credential/model guards.
- Did NOT edit sequestered `completion-cli.spec.luau` (lines 221/229/239) or `layers-land.spec.luau:489` without owner waiver; escalated cleanly in `questions.md` and `R0352.md` `## Open to the human`.
- Kept `ZN_TEST_POOL=off` during `finish`/`restack` to avoid pre-existing `znlive pool-exec` failure on hot-index tests (filed as `d0718 --fixes f0616`) while keeping identical macOS `sandbox-exec` signal confinement.

### Done and left
- Done: `1ad472d74` pushed on `R0352/1/c0248` (PR #1479); `specs.go` path normalization + `os.Lstat` + `fsx.ReplaceFile`; `derivedspend.go` `SettleDoneSpendConflicts` (union-merging `spend.d/*.tsv`, leaving `TakeDerivedSpend` strictly limited to raft `spend.md`); `porttest` dispatch goldens; `live-cli.watch.txt` sorted; `cachepaths.luau` updated; `restack R0352` resolved (`guardutil/layergit.go` + `trace/trace.go`); `final-review-001.md` committed; F1-F8, F10 Go tests/matrix, and F11 (`d0718`) implemented and committed; 9/9 targeted Go tests PASS; 7/8 F6 Luau specs (26 cases) PASS (`c0547` printed `finished` on unmarked `R0001` and failed only on pre-existing `check-design` `Steelman: Simpler:`).
- Left: owner decision on `.cache/dispatch/R0352/questions.md` (Q1: `completion-cli.spec.luau` lines 221/229/239 preserving `Commit:`/`Patch:` stamps on rewritten `refute-001.md` after F1; Q2: F9 waiver for `layers-land.spec.luau` lines 394, 485-491, replacing raw `git -C` at line 489 with `fixture.exec`, AC11/AC12 note, and `./zn approve c0248`). Then apply approved spec tweaks, run `ZN_TEST_POOL=off ./zn finish c0248`, refresh `trace.md`, run round 2 of `final-review`, and finish R0352.

### Key files
- `.trackers/z-nile/rafts/active/R0352/final-review-001.md`, `final-refute-001.md`, `R0352.md`
- `.trackers/z-nile/issues/active/c0248/c0248.md`, `acceptance/completion-cli.spec.luau`, `acceptance/layers-land.spec.luau`, `acceptance/dispatch-work.spec.luau`
- `z-nile/go/internal/cmd/commit/commit.go`, `done/done.go`, `deliveryutil/derivedspend.go`, `guardutil/layergit.go`, `stack/stack.go`, `trace/trace.go`, `specs/specs.go`, `query/rounds.go`, `work/workread.go`, `work/hot.go`, `trackerindex/query.go`, `dispatch/step.go`, `dispatch/prompt.go`
- `z-nile/lib/ac.sh`, `z-nile/tests/lib/scratch.luau`, `z-nile/tests/lib/cachepaths.luau`

### Tried and failed
- Running `go test` under default `znlive pool-exec` (`f0616`) fails `TestHotListFallsBackInCleanDivergedLinkedWorktree` and `TestCollectHotParityWithCollect` even with `env -i HOME=... PATH=... TMPDIR=...`; passes with `ZN_TEST_POOL=off pickman_signal_jail` (tracked in `d0718`).
- `finish c0248` after fixing F1 failed `completion-cli.spec.luau:234` (13/17 ACs) because AC2 overwrote stamped `refute-001.md` without preserving `Commit:`/`Patch:`, triggering Rule 12; cascaded into AC3 (`working tree is not clean`) and AC4. Do not revert F1 or weaken Rule 12.
