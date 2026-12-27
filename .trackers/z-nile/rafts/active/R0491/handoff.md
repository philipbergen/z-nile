## 2026-12-25, f0639, step

### Decided and why
- Built `f0639` across `internal/approvalrules`, `trackerstate`, `dispatch/gitguard.go`, `publish/guard.go`, `boundcmd`, `cli/flags.go`, `cmd/zn/main.go`, `live-cli.watch.txt`, and `internal/cmd/approve`, keeping 4-arg `RulingRefusalWithUnits`/`WriteRun` and legacy empty-digest `--queue` output unchanged.
- Fixed all 6 findings from `review-001.md` (`F1`–`F6`) and all 4 findings from `final-review-001.md` (`F1`–`F4`); both `review-002.md` and `final-review-002.md` returned `Verdict: approve` with zero findings remaining.
- Used `GOFLAGS=-p=4` for `zn finish` and `check.sh --affected` because host load averaged ~41 from concurrent runs, avoiding 2s timeout flakes in unrelated packages.
- Stopped with `questions.md` Q1 rather than force-pushing by hand or editing `refs/zn/pushed/R0491/1/f0639` after `zn restack` refused to push over a manual `git push` tip (`ba51ca5a99`).

### Done and left
- Done: all code, unit tests, `6/6` acceptance criteria (`./zn check f0639`), `review-002.md` (`approve`), `final-review-002.md` (`approve`, settled round 2), `trace-001.md` (`ok: R0491`), `promote-check R0491` (`OK`), `f0639` human approval (Phil Bergen), and local rebase onto `origin/main` `b4673059b1` with `boundcmd_test.go` conflict resolved (`ae8fdc6263`, `go test ./internal/boundcmd` PASS).
- Left: push the rebased branch (`ae8fdc6263`) to `origin/R0491/1/f0639` (Option 1 in `questions.md`) and land via `./zn done R0491` (re-stamping `review-002` against `c3e12aec69` if requested).

### Key files
- `z-nile/go/internal/approvalrules/{rules,classify,propose,approvalrules_test}.go`
- `z-nile/go/internal/trackerstate/{trackerstate,rulesvet,trackerstate_test}.go`
- `z-nile/go/internal/cmd/dispatch/{gitguard,guard_test}.go`
- `z-nile/go/internal/publish/{guard,approvalrules_test}.go`
- `z-nile/go/internal/boundcmd/{boundcmd,boundcmd_test}.go`
- `z-nile/go/internal/cmd/approve/{digest,rules,run,gather,walk,apply,batch,approve_test}.go`
- `.trackers/z-nile/issues/active/f0639/{review-001,refute-001,review-002,harvest}.md`
- `.trackers/z-nile/rafts/active/R0491/{final-review-001,final-refute-001,final-review-002,trace-001,harvest}.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0491/questions.md`

### Tried and failed
- Ran `git push origin R0491/1/f0639` directly to sync review commits (`ba51ca5a99`), which left `refs/zn/pushed/R0491/1/f0639` at `f86370dd2c`; subsequent `./zn restack R0491 --continue` refused to push rebased `ae8fdc6263` over `ba51ca5a99`.
- Running `zn finish f0639` without `GOFLAGS=-p=4` under load ~41 caused transient timeouts in unrelated packages (`znlive`, `gitx`, `mergetrain`, `publish`).

## 2026-12-26, f0639, step

### Decided and why
- Do NOT use `zn restack` (`refs/zn/pushed/R0491/1/f0639` is stale); use `git merge origin/main` instead so all pushes remain plain fast-forwards.
- Note that `f0639/review-003.md` (`Verdict: approve`) is already untracked in this worktree, and `main` now includes `f0704` (3-section approval contract hash without `;risk=`).

### Done and left
- Left:
  1. Commit `review-003.md` (or fold it cleanly after merging) and run `git merge origin/main`, resolving the 2 conflicts (`z-nile/go/internal/cmd/approve/apply.go` and `z-nile/tests/tooling/live-cli.watch.txt`).
  2. Refresh `.trackers/z-nile/issues/active/f0639/explainer.html` `zn-contract` hash for `f0704`'s 3-section contract hash so `./zn explain f0639` exits `0` (`ok`).
  3. Run `GOFLAGS=-p=2 ./zn check f0639` (6/6 PASS), `GOFLAGS=-p=2 ./zn finish f0639`, update `trace` (`./zn trace R0491 --check` `ok`), run delta review if `zn work next R0491` asks for one after the merge, push `origin R0491/1/f0639`, and run `./zn done R0491 --stage`.

### Key files
- `z-nile/go/internal/cmd/approve/apply.go`, `z-nile/tests/tooling/live-cli.watch.txt`, `.trackers/z-nile/issues/active/f0639/{review-003.md,explainer.html}`

### Tried and failed
- none
