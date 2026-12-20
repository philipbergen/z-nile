## 2026-12-19, d0595, step

### Decided and why
- Applied `d0595` Rules 1 and 2 on `z-nile/skills/zz-test/SKILL.md` line 89 only, leaving line 91 untouched so `c0266/docs.spec.luau:146` keeps passing.
- Verified red baseline before editing (`./zn check d0595` exited 1: AC1 and AC2 failed on line 89).
- Verified green after editing (`./zn check d0595` exited 0: 2/2 passed; `c0581/docs.spec.luau` passed 8/8 with `ZN_LUAU_SPECS=run`).
- Skipped `mutants.md` and lessons harvest because `z-nile/settings.toml` sets `mutants = "suspended"` and `lessons_harvest = "suspended"`.
- Stopped without touching Go code because `./z-nile/check.sh --affected` and `./zn finish d0595` both failed solely in `go test (z-nile/go)` on two unrelated pre-existing/environment-sensitive Go tests.

### Done and left
- Done: `z-nile/skills/zz-test/SKILL.md:89` updated and committed (`e9fb67cb8b`).
- Done: `d0595.md` Verification log updated.
- Left: `./zn finish d0595` blocked on `go test (z-nile/go)` failing `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`znile/internal/cmd/query`) and `TestCollectHotParityWithCollect` (`znile/internal/cmd/work`).
- Left: Whole-raft verification, `trace.md`, final adversarial review, and `./zn done R0375`.
- Left: `d0595` also lacks owner approval (G1 guess recorded in prep), so landing requires `./zn approve d0595`.

### Key files
- `z-nile/skills/zz-test/SKILL.md` (line 89 edited; line 91 preserved)
- `.trackers/z-nile/issues/active/d0595/d0595.md`
- `z-nile/go/internal/cmd/query/hotlist_test.go:112`
- `z-nile/go/internal/cmd/work/hot_parity_test.go:212`
- `z-nile/check.sh` (line 700 `go_test_guarded`, line 331 `go_in`)

### Tried and failed
- `./z-nile/check.sh --affected` (419.1s in `go test`): failed `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`hits before=0 after=0`) and `TestCollectHotParityWithCollect` (`CollectHot(asked="") returned ok=false`).
- `./zn finish d0595` (293.1s in `go test`, 76/78 pkgs cached): failed the exact same two tests in `query` and `work`; exited 1 (`preflight static: failed`).
- Isolated reruns of both tests passed: direct `go test -count=1`, with `ZN_LIVE=off`, with `PICKMAN_FENCE_SPECS=1`, with `pickman_fence_all "$PWD" strict` + `pickman_signal_jail`, with long `TMPDIR`, and under `./zn run --time 60`.
