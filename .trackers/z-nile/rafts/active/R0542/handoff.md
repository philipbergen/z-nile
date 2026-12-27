## 2026-12-27, c0161, step
### Decided and why
- Placed `StripFrontLines`, `RecordPaths`, and `DesignRecord` in `z-nile/go/internal/trackerfmt/designrecord.go` (wrapped in `stateutil/raftplan.go`) so `query/raftplan.go` shares the single implementation without an import cycle (`stateutil` imports `query`).
- Reused existing `stateutil.FolderFilesOnDisk` from `stateutil/stage.go`.
- Applied two minimal fixture adaptations to `.trackers/z-nile/issues/active/c0161/acceptance/designrecord_test.go` (recorded as `G3` and `G4`): `.gitignore` (`.cache/`, `.worktree/`), `raft: R0010` on `d0010` in AC3, and `Siblings:` on defect fixtures after restacking onto `origin/main`.
### Done and left
- Done: all 5 Go parts implemented, 6 skills updated, 3 overridden promoted fixtures updated (`c0116/issue-design.spec.luau`, `c0314/openlist_test.go`, `f0465/rework-design-idea.spec.luau`), `commands_test.go` and `gostatus_test.go` updated to 103, `live-cli.watch.txt` updated, `c0161` finished and restacked onto `origin/main` (6/6 ACs, all static stages, all Go packages, and `f0465` 3/3 passed), `trace.md` skeleton committed.
- Left: human runs `./zn approve R0542` to approve build guesses `G3` and `G4`, then run final review (`./zn dispatch zz-review R0542 --mode final`, auditing `acceptance/designrecord_test.go` with an unfenced `Acceptance audit:` line), then `./zn done R0542`.
### Key files
- `z-nile/go/internal/trackerfmt/designrecord.go`
- `z-nile/go/internal/cmd/stateutil/raftplan.go`
- `z-nile/go/internal/cmd/designrecord/designrecord.go`
- `z-nile/go/internal/cmd/status/status.go`
- `z-nile/go/internal/cmd/stagegate/stagegate.go`
- `z-nile/go/internal/cmd/newcmd/newcmd.go`
- `z-nile/go/internal/cmd/fold/fold.go`
- `z-nile/go/internal/cmd/recombine/recombine.go`
- `z-nile/go/internal/cmd/ready/ready.go`
- `z-nile/go/internal/cmd/deliveryutil/readycheck.go`
- `z-nile/go/internal/cmd/work/workread.go`
- `z-nile/go/internal/cmd/query/raftplan.go`
- `z-nile/go/internal/cmd/idutil/keeprecords.go`
- `.trackers/z-nile/issues/active/c0161/acceptance/designrecord_test.go`
### Tried and failed
- Initial `finish` failed on `gostatus_test.go` (102 vs 103), `modtest` (`t.Parallel()`), and `live-cli.watch.txt`: fixed and green.
- First restack stopped on conflict in `deliveryutil/readycheck.go` (`experiments/` vs `harvest.md`): resolved keeping both.
- After restack, AC2/AC3 failed on newly landed `check-design` `Siblings:` rule for defect fixtures: fixed via `G4`.
