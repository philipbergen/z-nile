## 2026-12-22, f0729, step

### Decided and why
- Implemented `rebalance-tributaries` strictly per `f0729.md`: pure 4-pass planner in `z-nile/go/internal/cmd/rebalance/plan.go`, thin edge adapter in `z-nile/go/internal/cmd/rebalance/rebalance.go`, CLI wiring in `commands.go`, `wave_d1.go`, `main.go`, `stateutil/render.go`, and bumped command counts `92 -> 93` in `commands_test.go` and `gostatus_test.go`.
- Added `plan.go`, `rebalance.go`, and `rebalance_test.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest` (`TestLiveSpecsWatchEveryGoSource`) passes.
- Kept `wantsFrontDoor` returning `true` and `allowedInAHost` returning `false` as specified in `f0729.md`, and did not edit sequestered `acceptance/rebalance_test.go`.
- Escalated to `.cache/dispatch/R0419/questions.md` and posted `BLOCKED:` on PR #1560 because `acceptance/rebalance_test.go`'s `initRepoWithOrigin` omits `.trackers/next`, causing `host.isInRepoTracker` to misclassify the fixture repo as a host repo with a `.trackers` clone (exit 4 on AC1–AC5).

### Done and left
- Done: `plan.go`, `rebalance.go`, `rebalance_test.go`, CLI wiring, `live-cli.watch.txt`, committed on `R0419/1/f0729`.
- Green: `gofmt`, `go vet ./...`, `go run ./cmd/sigguard .`, `go test -count=1 ./internal/cmd/rebalance` (6/6), `znile/cmd/zn` (150.3s), `znile/internal/cmd/gostatus` (3.4s), `znile/internal/modtest` (1.9s), and `AC6` in `./zn check f0729`.
- Verified in `.cache/.tmp/` scratch copy of `acceptance/rebalance_test.go` with `.trackers/next` added: **6/6 pass** (`2.550s`).
- Verified preview against real worktree (`ZN_LAUNCHER_TOP="$PWD"`): `rebalance-tributaries: 7 proposed (98 skipped)`.
- Left: resolve Q1 (add `.trackers/next` to `acceptance/rebalance_test.go`, recommended), then run `./zn check f0729`, build/verify `mutants.md`, append `Verification log`, run `./zn finish f0729`, Phase 3 verification, trace skeleton, and final review.

### Key files
- `z-nile/go/internal/cmd/rebalance/plan.go`
- `z-nile/go/internal/cmd/rebalance/rebalance.go`
- `z-nile/go/internal/cmd/rebalance/rebalance_test.go`
- `z-nile/go/cmd/zn/commands.go`, `wave_d1.go`, `main.go`, `commands_test.go`
- `z-nile/go/internal/cmd/stateutil/render.go`, `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0729/acceptance/rebalance_test.go` (sequestered, untouched)
- `.cache/dispatch/R0419/questions.md`

### Tried and failed
- `./zn check f0729` AC1–AC5 failed exit 4 (`zn: tracker: the host already tracks ".trackers/demo/issues/f0001/f0001.md"`) because `initRepoWithOrigin` omits `.trackers/next` and `isInRepoTracker` requires it when `zn` runs without `ZN_LAUNCHER_TOP`.
- Earlier `rebalance_test.go` draft used `bus.UpdateStatus` (non-existent), empty `base_doc_blob`, and invalid statebus state `"closed"`; fixed to `bus.MutateStatusCAS` with valid 40-hex `BaseDocBlob` and `"preparing"` overlay / frontmatter `wont_do:` closed check.

## 2026-12-23, f0729, step

### Decided and why
- Applied Option A from `answered-1.md`: synced `R0419/1/f0729` with `origin/main` (`9b7607d2e`), resolved merge conflicts in `commands_test.go`, `wave_d1.go`, and `gostatus_test.go` keeping `95` commands (`pdi`, `explain`, and `rebalance-tributaries`).
- Added `.trackers/z-nile/issues/active/f0729/explainer.html` matching contract `954901161fb66f60424d827db21773f4eaa4441a1319425736954e05e7011775` so `./zn explain f0729` passes.
- Skipped `mutants.md` because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- Finished layer `R0419/1/f0729` via `./zn finish f0729` (6/6 ACs PASS, `GATE PASSED (static)` in 151.3s), generated and committed `trace-001.md`, and dispatched final review twice on `gemini-4-neon-medium` via `./zn dispatch zz-review R0419 --mode final`.
- Both dispatched final reviews stalled at 2400s (`150,826` and `195,778` tokens) after writing `trace.md` and running `check.sh` / `explain`. Recorded spend rows for both stalled attempts, and stopped rather than looping on a third 40-minute stall or self-reviewing.

### Done and left
- Done: `R0419/1/f0729` synced with `origin/main`, `explainer.html` added (`./zn explain f0729` ok), `./zn check f0729` 6/6 PASS, `./zn finish f0729` succeeded (squashed commit `13287e96effd181f363a22ec317c3257bdbd6c99`), `R0419/check.sh` RC0 `f0729` and `promote-check R0419` PASS, sequestration check clean (only `acceptance/watch.txt` added by finish), `trace-001.md` committed.
- Left: complete final review (`final-review-001.md` and filled `trace-001.md`) on a non-stalling reviewer CLI/model, verify fresh `z-nile/check.sh --project z-nile --affected`, confirm harvest (`lessons_harvest = "suspended"`), stage `R0419`, and await human `./zn approve f0729` / `./zn done R0419`.

### Key files
- `.trackers/z-nile/issues/active/f0729/explainer.html`
- `.trackers/z-nile/issues/active/f0729/f0729.md`
- `.trackers/z-nile/rafts/active/R0419/trace-001.md`
- `.cache/dispatch/R0419/zz-review-final-R0419-1/trail.log`
- `.cache/dispatch/R0419/zz-review-final-R0419-2/trail.log`
- `.cache/dispatch/R0419/questions.md`

### Tried and failed
- `R0419/check.sh` RC0 `z-nile/check.sh --project z-nile --affected` failed once after machine sleep (`cat: /var/folders/.../gate-report.pDR8s0: No such file or directory`), and a re-run sat for 50m without output (cancelled).
- First `./zn finish f0729` had a transient AC5 failure (inner Go test printed `PASS`) and second hit 2 load-sensitive `znile/cmd/znlive` 2s timeouts; third run passed 6/6 and `GATE PASSED (static)`.
- Two `./zn dispatch zz-review R0419 --mode final` runs on `agy` (`gemini-4-neon-medium`) both stalled with `no output for 2400 s` right after writing `trace.md` and running `check.sh` / `explain`.

## 2026-12-23, f0729, step

### Decided and why
- Ran `final-review-001` via `./zn dispatch zz-review R0419 --mode final --cli claude` (`claude-opus-5-5-high`, `230702` tokens) per `answered-2.md` Option A. Committed `final-review-001.md` and `trace-001.md` (`9a8bf3b0c3`, `Verdict: changes`: `F1` high, `F2` high, `F3` medium, `F4` medium).
- Fixed `F2`, `F3`, and `F4` immediately in `ba673678c` (`rebalance.go`, `plan.go`, `rebalance_test.go`) because all three are orthogonal to the `F1` scope question and pass `go test -count=1 -v ./internal/cmd/rebalance/...` (6/6 in `0.551s`). Built preview now prints `rebalance-tributaries: nothing to rebalance` because `c0265`/`c0274`-`c0277` sit in `preparing` raft `R0413`.
- Escalated `F1` (high, unclosed) in `final-refute-001.md`, `f0729.md` (`## Open to the human`), and `.cache/dispatch/R0419/questions.md` rather than self-ruling on a scope/design decision.

### Done and left
- Done: `final-review-001.md`, `trace-001.md`, `final-refute-001.md`, and fixes for `F2`–`F4` (`ba673678c`).
- Left: owner decision on `F1` (Option a/b/c in `questions.md`), then either return `f0729` to design (a) or record `Scope decision` / ruling and run final review round 2 / `./zn finish f0729` / `./zn done R0419 --stage`.

### Key files
- `.trackers/z-nile/rafts/active/R0419/final-review-001.md`
- `.trackers/z-nile/rafts/active/R0419/final-refute-001.md`
- `.trackers/z-nile/issues/active/f0729/f0729.md`
- `z-nile/go/internal/cmd/rebalance/rebalance.go`, `plan.go`, `rebalance_test.go`
- `.cache/dispatch/R0419/questions.md`

### Tried and failed
- Initial `F2` test passed `State: "bogus"` into `bus.MutateStatusCAS`, which rejects invalid states on write; switched to asserting `stateutil.EffectiveStatusOverlayFor` directly for invalid state while testing anchored (`f0001`) and stale-blob (`f0005`) records via `MutateStatusCAS`.
- Initial `F3` test failed because `plan.go:isEligible` checked `t.Raft != "" && t.HasLiveRaft`, ignoring issues listed in a `preparing` raft's `issues:` while their own `raft:` is empty; changed to `if t.HasLiveRaft`.
