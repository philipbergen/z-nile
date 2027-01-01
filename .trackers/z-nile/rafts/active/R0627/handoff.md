## 2026-12-31, d0882, step

### Decided and why
- Implemented `trackerfmt.EligibleCapVerification`, `query.DesignMinRound` legacy-ready once-only rebase, `query.StepForSinceWith` / `query.Options` hooks, `deliveryutil.DesignCapVerificationReady`, and wiring in `internal/cmd/dispatch/step.go` and `cmd/zn/main.go`.
- Added minimal `class="choice"` with `pros`/`cons` lists inside `<section id="choices">` of `validExplainerHTML` in `acceptance/cap_deadlock_test.go` so `explainer.Check` accepts AC2 and AC4(d) tests stale-hash rejection (`G3`, `D3`); refreshed `d0882/explainer.html` contract hash to `016b913247ec...`.
- Added `z-nile/go/internal/cmd/deliveryutil/capverify.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest` (`TestLiveSpecsWatchEveryGoSource`) passes.

### Done and left
- Done: all unit tests, `internal/modtest`, `zn check d0882` (5/5 ACs PASS), `zn explain d0882`, `zn decision check d0882`, and the full `zn finish d0882` preflight (~60 affected Go packages) passed; `zn finish` squashed the layer locally to commit `9b36f4e9fd` on `R0627/1/d0882`.
- Left: push `R0627/1/d0882` once GitHub credentials are refreshed, re-run `zn finish d0882` (or push), run Phase 3 whole-raft verification, Phase 4/5 `zn trace R0627` + final adversarial review (`final-review-001.md` including `Acceptance audit:` for `G3`), and stage/await `zn approve d0882`.

### Key files
- `z-nile/go/internal/trackerfmt/rounds.go`, `rounds_test.go`
- `z-nile/go/internal/cmd/query/options.go`, `rounds.go`, `rounds_test.go`
- `z-nile/go/internal/cmd/deliveryutil/capverify.go`, `capverify_test.go`
- `z-nile/go/internal/cmd/dispatch/step.go`, `reopen_test.go`
- `z-nile/go/cmd/zn/main.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/d0882/{acceptance/cap_deadlock_test.go,guesses.md,decisions.md,explainer.html,d0882.md}`

### Tried and failed
- Running `zn finish d0882` with unbounded Go package parallelism timed out `cmd/zn` (5m) under heavy host load; `GOFLAGS=-p=6 zn finish d0882` passed all ~60 Go packages cleanly in 323s.
- `zn finish d0882`'s `git push` failed with `remote: Invalid username or token. Password authentication is not supported for Git operations. fatal: Authentication failed for 'https://github.com/philipbergen/z-nile.git/'` (missing/expired GitHub push credential; stopped immediately per stop conditions).
