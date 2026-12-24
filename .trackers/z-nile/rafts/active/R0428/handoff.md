## 2026-12-22, c0314, step

### Decided and why
- Implemented c0314 exactly as designed across all 6 production files and 3 unit-test files.
- Did NOT edit sequestered `.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go` when its 3 positive-control subtests failed because `R0407` (`f0339`, Ticket explainer page) landed on `origin/main` at `a8f2dbb628` after `c0314` was prepared on `98e82e92e`.
- Stopped cleanly with `questions.md` rather than bypassing or weakening the new explainer check or editing sequestered acceptance tests.

### Done and left
- Done: `matchRefuteLine` accepts optional `[ \t]*\[[A-Za-z]+\]` before `:`.
- Done: `deliveryutil.IsDesignRoundFile` and `deliveryutil.DesignOpenFiles` added; `approve/place.go` (`revTree.folderOf`) fetches design round files.
- Done: `approve.approvable` requires `openGap func() (string, error)` (fails closed on `nil`, runs before `stateutil.OpenWaiting(doc)`) and all 5 call sites are wired (`approve.go`, `plumbing.go` x2, `batch.go` x2).
- Done: unit tests added and green across all 9 touched Go packages (`trackerfmt`, `query`, `stateutil`, `deliveryutil`, `approve`, `status`, `stagegate`, `completion`, `modtest`); `gofmt -l .`, `go vet ./...`, and `sigguard` pass.
- Done: all 6 refusal subtests in `openlist_test.go` pass with the exact expected messages.
- Left: 3 positive-control subtests in sequestered `openlist_test.go` (`prep_worktree`, `origin_main_plumbing`, `tagged_fixed_accepted_across_rounds,_status_prepared,_and_approve`) fail because fixture issues lack `explainer.html` required since `f0339` (`a8f2dbb628`).
- Left: `mutants.md`, `./zn finish c0314`, `./zn trace R0428`, final review, and draft PR (branch `R0428/1/c0314` had no commits yet during `./zn start`).

### Key files
- `z-nile/go/internal/trackerfmt/rounds.go`
- `z-nile/go/internal/cmd/deliveryutil/readycheck.go`
- `z-nile/go/internal/cmd/approve/place.go`
- `z-nile/go/internal/cmd/approve/approve.go`
- `z-nile/go/internal/cmd/approve/plumbing.go`
- `z-nile/go/internal/cmd/approve/batch.go`
- `z-nile/go/internal/cmd/query/rounds_test.go`
- `z-nile/go/internal/cmd/approve/approve_test.go`
- `z-nile/go/internal/completion/completion_test.go`
- `.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go` (sequestered, unedited)

### Tried and failed
- `./zn start R0428` first failed in this sandbox at `git switch -c R0428/1/c0314 origin/main` writing upstream config to `/Users/philipbergen/code/pickman/.git/config: Operation not permitted`; switching to the created branch with `git switch R0428/1/c0314` worked, and the second `./zn start R0428` stopped at `gh pr create` because `R0428/1/c0314` had no commits ahead of `main`.
- `pickman_signal_jail` cannot enforce macOS `sandbox-exec` inside this outer agy sandbox (already recorded as E2 in `c0314.md`).

## 2026-12-23, c0314, step

### Decided and why
- Confirmed the exact blocker: `openlist_test.go` fails only on its 3 positive-control subtests because `f0339` (`R0407`, `a8f2dbb62`) added a mandatory `<ID>/explainer.html` check to `./zn approve` after `c0314` was prepared on `98e82e92e`.
- Verified `z-nile/go/internal/cmd/approve/page.go` confirms this is intended `f0339` behavior, not a bug in `c0314`.
- Refused to edit sequestered `.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go` or weaken `f0339`'s explainer check.
- Wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0428/questions.md` (it did not exist at the start of this step) with 3 concrete alternatives and recommendation (Option 1: return to design to seed `explainer.html` in the 3 positive-control fixtures).

### Done and left
- Done: all code changes and unit tests remain committed at `531eb584b`.
- Done: re-ran `go test -count=1 -v -timeout 90s ../../.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go`: 6/6 refusal subtests PASS, 3/3 positive-control subtests FAIL with `has no explainer page`.
- Done: `./zn work next R0428` reported `finish c0314`.
- Done: `questions.md` written with full Choice prompts framing.
- Left: owner decision on Q1 (`openlist_test.go` explainer fixtures), then `mutants.md`, `./zn finish c0314`, `./zn trace R0428`, final review, and draft PR.

### Key files
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0428/questions.md`
- `.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go` (sequestered, unedited)
- `z-nile/go/internal/cmd/approve/page.go` (`confirmExplainerHTML`)

### Tried and failed
- none (did not retry approaches listed in the 2026-12-22 entry)
