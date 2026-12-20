# Review 003: d0591 (design mode)
Inputs: base `64f9bcbab78f48ee7decf18af2e3e1fafa0cdc06`, stage `.cache/plumbing/d0591/.trackers/z-nile/issues/d0591/{d0591.md,design-review-002.md,design-refute-002.md,harvest.md,check.sh,acceptance/ac3_network_retry_test.go,acceptance/ac4_paused_main_test.go}`, `z-nile/go/internal/{cmd/dispatch/{cmd.go,chain.go,step.go,gitguard.go,state.go,fixture_test.go},dispatch/chain.go,plumbing/stage.go}`

Round 2 fixes verified:
- F1 (`acceptance/ac4_paused_main_test.go:64-76`): Chain-mode `retry` recovery now asserts `dispatch.ExitFailure`, `"z-design on claude: ok (done)"`, `"still new on origin/main"`, `len(r.drove) == 2`, and `st.Outcome == dispatch.OutcomeOK`, matching `d.retry` -> `d.chain` (with persisted `mode: "chain"` per `c0594`) -> `z-design` -> `movedNothing`, while leaving `cmd/dispatch/chain.go:211` and the promoted `c0594` golden untouched. `EnsureStage` reuses the open prep stage cleanly across the external `demo/src/external.luau` commit.
- F2 (`acceptance/ac3_network_retry_test.go:36-61`): Part 2 now runs in chain mode (`r.run("c0010", "--cli", "claude")`) and asserts `dispatch.ExitFailure`, `"NETWORK:"`, `"transient network error"`, `"rerun ./zn dispatch c0010"`, and `st.Mode == modeChain && st.Outcome == dispatch.OutcomeNetwork && st.Step == "z-design"`. Part 3 then enters with `st.Mode == modeChain`, bypassing `cmd/dispatch/chain.go:208`'s `modeStep` reset, so `len(r.drove) == 2` and `st.Outcome == dispatch.OutcomeOK` genuinely require both `stopFirst`'s `OutcomeNetwork` branch and `top()`'s `OutcomeNetwork` auto-clear.
- Verification: `gofmt -d` on both updated specs is clean, `./zn promote-check d0591` passes (`promote-check OK`), and `harvest.md` records both Round 2 findings with matching `erred`/`upstream` attribution.

No remaining findings.

Verdict: approve
