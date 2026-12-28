# harvest
- design-review-001 F1 (erred z-raft): one-off: R0562 server wiring prose omitted the dedicated 60 Hz Outcome accumulator, exact Heartbeat transition ordering, and placing Submits.ready inside the allowed-to-play branch; fixed in R0562.md.
- design-review-001 F2 (erred z-raft): one-off: R0562 RC2 initially checked only adapter .start calls instead of the full Outcome/Submits/ReturnView/OfferView lifecycle calls; fixed in R0562/check.sh and R0562.md (zz-test/no-vacuous-pass already covers this rule).
- design-review-001 F3 (erred z-raft): one-off: R0562 §1 suggested an optional layer-2 edit to CockpitSnapshot outside f0223 Touched modules; fixed in R0562.md.
- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: Revives.luau left Outcome.hold set on non-used Wallet.useRevive returns and returned unknown instead of busy when flying; fixed and pinned in tests/contract/revives.spec.luau
- final-review-001 F2 (erred zz-test, upstream z-raft): one-off: joint f0222+f0223 entry wiring lacked an end-to-end contract spec running real adapters together; added tests/contract/lifecycle.spec.luau
