# Handoff for R0547 (c0256) — address final-review-001 F1–F6

`final-review-001.md` (`c18c62f885`) passed `Acceptance audit: c0256 pass` and raised 6 clear findings (`F1`–`F6`) to fix cleanly:
- **F1 [high]:** In `z-nile/go/internal/cmd/dispatch/step.go` (`modelStep`), right after `r.start(prompt)` returns (when `r.outcome == dispatch.OutcomeOK`), call `r.exchangeRead(st)` and fail with `outcomeFailed` + tamper error in `Detail` (skipping `adopt()`/`fileReview()`, still recording spend). Add unit test in `exchange_test.go`.
- **F2 [high]:** Reset `r.pushedThisAttempt = false` at the top of `runOne` in `step.go`, and include `r.pushedThisAttempt` in both `step.go:1019` and `step.go:1043` quota guards. Add unit test in `exchange_test.go`.
- **F3 [high]:** In `step.go` (`adopt()`), right after `r.lock(newDir)` succeeds, if `pathExists(filepath.Join(newDir, stateFile))`, unlock `newDir`, call `r.refuse(outcomeFailed, ..., "... already has dispatch state; run zn dispatch retry new ...")`, and return `r.id, ""`. Also unlock `newDir` on `joinAndMoveExchange` error. Add unit test in `exchange_test.go`.
- **F4 [high]:** Re-run `./zn finish c0256` after committing fixes so `results.txt` stamps the new HEAD (and trace passes `--check`).
- **F5 [medium]:** Extract the duplicated ~40-line `questions.md` post-step handler in `chain.go` and `cmd.go` into one helper method on `*dispatcher` in `exchange.go`.
- **F6 [low]:** Update the doc comment above `withLauncher` in `z-nile/go/cmd/zn/main.go` to mention `dispatch zz-review` alongside `work`.

Do NOT touch `c0256/check.sh`, `guesses.md`, or `acceptance/*` (`c0256`'s approval hash `5c9bdbf9952e` stays valid!).
If `./zn finish c0256` hits the sandbox `/bin/ps` block solely on `znile/cmd/znlive`, verify all other tests (`./zn check c0256`, `go test ./internal/dispatch ./internal/cmd/dispatch ./cmd/zn`), commit all fixes + `final-refute-001.md` + `harvest.md`, and leave a short handoff note so the host shell can run unsandboxed `./zn finish c0256` + `final-review-002`.

## 2026-12-27, c0256, step

### Decided and why
- Fixed `final-review-001` F1–F3, F5, and F6 in commit `58e24959eb` without touching `c0256/check.sh`, `guesses.md`, or `acceptance/*` (preserving `c0256`'s approval hash `5c9bdbf9952e`).
- Left F4 (`results.txt` / `trace-001.md` refresh via `./zn finish c0256`) for the host shell because `/bin/ps` is blocked inside this sandbox (`operation not permitted: /bin/ps`).

### Done and left
- Done: `58e24959eb` fixes F1 (`modelStep` post-step `r.exchangeRead(st)` seal check), F2 (`runOne` resets `r.pushedThisAttempt = false`; fallback quota guard checks `r.pushedThisAttempt`), F3 (`adopt()` refuses existing target `state.json` naming `zn dispatch retry new` and unlocks `newDir` on `joinAndMoveExchange` error), F5 (extracted `handleStepQuestions` in `exchange.go`), and F6 (updated `withLauncher` doc comment in `main.go`).
- Done: Added `TestModelStepDetectsTamperedExchangeWithoutQuestions`, `TestQuotaFallbackStopsAfterNonTicketPush`, and `TestAdoptRefusesExistingTargetState` in `z-nile/go/internal/cmd/dispatch/exchange_test.go`.
- Done: Verified `gofmt -l` (clean), `go vet ./...` (exit 0), `go test ./internal/dispatch` (`ok 0.013s`), `go test ./internal/cmd/dispatch` (`ok 24.922s`), and `./zn check c0256` (10/10 PASS, 5m34s).
- Done: Wrote and committed `final-refute-001.md` and `harvest.md` citing `58e24959eb`.
- Left: On the host shell (unsandboxed), run `./zn finish c0256`, regenerate/update `trace-001.md` (`./zn trace R0547 --check`), run `final-review-002` (`./zn dispatch zz-review R0547 --mode final`), and stage with `./zn done R0547 --stage`.

### Key files
- `z-nile/go/internal/cmd/dispatch/step.go` (F1, F2, F3)
- `z-nile/go/internal/cmd/dispatch/exchange.go` (F5: `handleStepQuestions`)
- `z-nile/go/internal/cmd/dispatch/chain.go`, `z-nile/go/internal/cmd/dispatch/cmd.go` (F5 callers)
- `z-nile/go/internal/cmd/dispatch/exchange_test.go` (F1–F3 unit tests)
- `z-nile/go/cmd/zn/main.go` (F6 doc comment)
- `.trackers/z-nile/rafts/active/R0547/final-refute-001.md`
- `.trackers/z-nile/rafts/active/R0547/harvest.md`

### Tried and failed
- `/bin/ps -p $$ -o pid=` failed with `operation not permitted: /bin/ps` in this sandbox, so `./zn finish c0256` (`znile/cmd/znlive`) cannot run here.
- `go test ./cmd/zn` timed out/was killed solely on `TestReleaseWrapperScript` (`signal: killed` at 278.17s) inside the sandbox; every other test in `znile/cmd/zn` passed.
