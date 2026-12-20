## 2026-12-19, c0152, step

### Decided and why
- Implemented `./zn merge-ready` per `c0152.md` using `trackerstate.CheckEach` (`Sequestered: true`, `Allow: nil`, `pass: nil`) and raw `--no-renames` diff collection inside the `trackerstate.Git` closure, keeping `trackerstate.go` untouched.
- Added `judge.go` and `mergeready.go` to `z-nile/tests/tooling/live-cli.watch.txt` (local deviation required by `TestLiveSpecsWatchEveryGoSource` in `internal/modtest` for AC5).
- Skipped `mutants.md` because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- Stopped before editing `query/`, `work/`, or `fence.sh` because both failing tests inside `./zn finish c0152`'s `preflight static` fail deterministically on unmodified code under `pickman_signal_jail` (red `main` outside `c0152`'s scope).

### Done and left
- Done: `z-nile/go/internal/cmd/mergeready/{judge.go,mergeready.go,judge_test.go}`, command registration (`commands.go`, `commands_test.go`, `main.go`, `wave_b3.go`, `wave_b3_test.go`, `gostatus_test.go`), `z-nile/tests/tooling/live-cli.watch.txt`, `z-nile/skills/zz-rules/SKILL.md`, `z-nile/skills/zz-execute/SKILL.md`, `c0152.md` Verification log, and `watch.txt`.
- Verified: `./zn check c0152` passed 5/5 (AC1–AC5); `./zn promote-check c0152` passed (7/7); doc-pin Luau specs (`c0172`, `c0191`, `c0239`, `c0278`, `f0472`) passed 40/40; in `preflight static`, every Go package passed except `internal/cmd/query` and `internal/cmd/work`.
- Left: `./zn finish c0152`, `./zn trace R0376`, final review, and `./zn done R0376` once the two `pickman_signal_jail` failures on `main` are fixed (or waived).

### Key files
- `z-nile/go/internal/cmd/mergeready/judge.go`
- `z-nile/go/internal/cmd/mergeready/mergeready.go`
- `z-nile/go/internal/cmd/mergeready/judge_test.go`
- `z-nile/go/cmd/zn/commands.go`, `main.go`, `wave_b3.go`
- `z-nile/skills/zz-rules/SKILL.md`, `z-nile/skills/zz-execute/SKILL.md`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/c0152/c0152.md`

### Tried and failed
- `./zn finish c0152` failed twice at `preflight static` (`go test`) on the exact same two tests unrelated to `c0152`:
  - `znile/internal/cmd/query`: `TestHotListFallsBackInCleanDivergedLinkedWorktree` (`hotlist_test.go:112: expected hot index hit on clean main checkout; hits before=0 after=0`)
  - `znile/internal/cmd/work`: `TestCollectHotParityWithCollect` (`hot_parity_test.go:212: [default] CollectHot(asked="") returned ok=false`)
- Both pass outside `pickman_signal_jail` (even with `ZN_LIVE=off` and `-count=1`) and fail deterministically inside `pickman_signal_jail --require`.
