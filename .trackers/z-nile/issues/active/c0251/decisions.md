# decisions

## D1 | design | 2026-12-31 | Use ExitQuota = 7 for frontier quota wait
- Trigger: choice
- Choice: Add ExitQuota = 7 in internal/dispatch/chain.go instead of reusing exit code 6.
- Alternatives: Reuse exit code 6 (collides with ExitPaused = 6 for OutcomePausedMain); reuse ExitGate = 4 (conflates quota waits with human merge gates).
- Pros: Unambiguous exit code for frontier quota waits; preserves ExitPaused = 6 semantics.
- Cons: Supervisors handling quota waits must recognize exit code 7.
- Ref: G1

## D2 | design | 2026-12-31 | Separate Gemini model lines in [families]
- Trigger: choice
- Choice: Map gemini-helium, gemini-4-neon, and gemini-4-carbon to distinct families in root [families].
- Alternatives: Group all gemini-* models into one family (treats agy Helium writing + Neon review as Tier 3 fallback).
- Pros: Matches [clis.agy] (c0671) and mirrors claude opus/fable/sonnet/haiku separation.
- Cons: Three prefixes in root [families] instead of one.
- Ref: G2
