# Harvest for R0547

## final-review-001
- F1 (erred zz-execute): z-design/results-land-on-every-path — `modelStep` did not call `r.exchangeRead(st)` after `r.start(prompt)` when no `questions.md` was written; fixed at `58e24959eb` with `TestModelStepDetectsTamperedExchangeWithoutQuestions`.
- F2 (erred zz-execute, upstream z-design): zz-test/pin-fail-safes-where-they-act — fallback loop quota guard omitted `r.pushedThisAttempt` and `runOne` did not reset it; fixed at `58e24959eb` with `TestQuotaFallbackStopsAfterNonTicketPush`.
- F3 (erred zz-execute): zz-arch/moved-records-join-under-the-owners-lock — `adopt()` overwrote existing target `state.json` and leaked `newDir`'s lock on `joinAndMoveExchange` error; fixed at `58e24959eb` with `TestAdoptRefusesExistingTargetState`.
- F4 (erred zz-execute): one-off: `20a684fb12` refreshed `c0256/explainer.html` after `./zn finish c0256` without re-running finish; host shell must run unsandboxed `./zn finish c0256` after `58e24959eb` because this sandbox blocks `/bin/ps`.
- F5 (erred zz-execute): one-off: extracted duplicated post-step `questions.md` handler into `(d *dispatcher) handleStepQuestions` in `z-nile/go/internal/cmd/dispatch/exchange.go` at `58e24959eb`.
- F6 (erred zz-execute): one-off: updated stale `withLauncher` doc comment in `z-nile/go/cmd/zn/main.go` to mention `dispatch zz-review` at `58e24959eb`.
