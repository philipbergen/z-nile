## 2026-12-31, f0871, step

### Decided and why
- Recorded `G2` (`zn guess f0871 --step build`) and `D7` (`decisions.md`) for a 1-line minimal fixture adaptation in `acceptance/f0871_test.go:196`, wrapping `stats-views.json` in `{"version":1,"views":[...]}` to satisfy `stats.ParseViews` version-1 schema without weakening production validation.
- Added `z-nile/go/internal/trackerindex/statsview.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest`'s `TestLiveSpecsWatchEveryGoSource` passes.
- Switched new unit tests in `swr_test.go` and `busindex_test.go` to single-repo fixtures (no bare clone/push forks) to reduce subprocess load.

### Done and left
- Done: all 9 implementation steps for `f0871` are implemented, committed on `R0619/1/f0871` (draft PR #1825), and `zn check f0871` passes 5/5 ACs (AC1–AC4 loopback barrier/cold/coalesce/fresh+security and AC5 `gofmt`/`go vet`/`go test -race` across `internal/live`, `internal/trackerfmt`, `internal/trackerindex`, `internal/web`, `internal/livecmd`). `internal/modtest` passes.
- Left: run `zn finish f0871` once host load drops (it hit unrelated 5m Go package timeouts under load 26–82), then run Phase 3 (`R0619/check.sh`, `zn promote-check R0619`), commit `trace.md`, run final adversarial review (`zn dispatch zz-review R0619 --mode final`, including `Acceptance audit:` for `G2`), and end ready for `zn approve f0871` / `zn done R0619`.

### Key files
- `z-nile/go/internal/live/core.go` (`Core.DataSeq`)
- `z-nile/go/internal/trackerfmt/spend.go` (`UnionSpendRows`)
- `z-nile/go/internal/trackerindex/{types.go,index.go,webviews.go,itemview.go,statsview.go,swr_test.go}`
- `z-nile/go/internal/web/{web.go,units.go,themes.go,approvals.go,item.go,stats.go,swr_test.go}`
- `z-nile/go/internal/livecmd/{busindex.go,busindex_test.go}`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0871/{f0871.md,guesses.md,decisions.md,acceptance/f0871_test.go}`

### Tried and failed
- Ran `zn finish f0871` 4 times while host load average was 26–82; `f0871/check.sh` passed 5/5 and all 108 Go packages passed across runs, but `check.sh --static`'s concurrent `go test ./...` hit 5m/10s timeouts in rotating unrelated packages (`cmd/zn`, `internal/eval`, `internal/livecmd`, `internal/mergetrain`, `internal/publish`, `internal/trackerstate`). Stopped retrying to avoid further `data.kalloc.1024` leakage (at ~6.5M / 10M refuse).

## 2027-01-01, f0871, step

### Decided and why
- Ran `GOFLAGS="-p=4" zn finish f0871` after host load settled to prevent 16-way parallel `go test` starvation; all 108 Go packages and every static check passed in 4m15s (226.2s for `go test`).
- Stopped immediately on invalid GitHub credentials (`GH_TOKEN` rejected with HTTP 401 by `gh` and `Authentication failed for 'https://github.com/philipbergen/z-nile.git/'` by `git push`) and wrote `questions.md` rather than bypassing credentials.

### Done and left
- Done: `zn finish f0871` passed `f0871/check.sh` (5/5 ACs) and `z-nile/check.sh --static` (all 108 Go packages, `gofmt`, `go vet`, `luau-lsp`, `skills`, `hooks`, `doctor --parity`, `zn`/`znlive` builds), and created local finish commit `632026eb91` (`f0871: Ui instant engine`) on `R0619/1/f0871`.
- Left: restore valid GitHub push/`gh` credentials, push `R0619/1/f0871` (re-run `zn finish f0871` with `GOFLAGS="-p=4"` to squash this handoff commit and push `refs/zn/pushed/R0619/1/f0871`), run the per-layer code review for `f0871` (`layers: reviewed`, `risk: risky`), run Phase 3 (`R0619/check.sh`, `zn promote-check R0619`), commit `trace-001.md`, run final adversarial review (`zn dispatch zz-review R0619 --mode final`, including `Acceptance audit:` for `G2`), and end ready for `zn approve f0871` / `zn done R0619`.

### Key files
- `.trackers/z-nile/rafts/active/R0619/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0619/questions.md`

### Tried and failed
- Plain `zn finish f0871` under host load 26–59 failed only `znile/cmd/znlive` (`TestIdleExitWaitsForOpenStream` and `TestAppServesAndIsIdempotent` timed out; both pass in 1–3s in isolation); succeeded with `GOFLAGS="-p=4"` (108/108 packages green), then failed at `git push` due to invalid `GH_TOKEN` / HTTPS GitHub auth (`401 Bad credentials` on `gh` too).
