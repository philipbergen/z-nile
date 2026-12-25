# decisions

## D1 | implementation | 2026-12-25 | Preserve checkout ./zn for doctor install and dispatch/reap exec
- Trigger: choice
- Choice: Reverted doctor.go znCheck, reap.go NetScript, dispatch/run_test.go:137, and 5 dispatch goldens to ./zn; kept bare zn everywhere else
- Alternatives: Option A: preserve ./zn in checkout-only exec/install paths; Option B: force bare zn everywhere (breaks doctor/watch-kick/dispatch)
- Pros: Keeps zn doctor, watch-kick, and dispatch working on checkouts without bare zn on PATH; matches AC3 allowlist
- Cons: Leaves a small documented set of ./zn strings in Go source
- Ref: none
