# Harvest: f0219

- design-review-001 F1 (erred zz-test, upstream z-design): zz-test/source-pins-name-what-the-design-names
- design-review-001 F2 (erred z-design): z-design/trace-each-outcome-through-its-consumers
- design-review-001 F3 (erred z-design): one-off: closed-mode ask hold, d0412 decline-during-write, granted awaitReceipt wipe, and pre-arrival death race fixed via Flight state machine and waitingArrival state
- design-review-001 F4 (erred z-design): one-off: Submits pending leak, load-time side effects, Returns admission guard omission, and default remotes folder fixed with Submits.start/release, Returns admission hooks, and ReplicatedStorage.Invaders.Remotes (G2)
- design-review-001 F5 (erred z-design): one-off: ReturnView omitted keyboard/gamepad bindings and OfferView formatting/sync ownership were underspecified in this ticket's first draft; fixed with pure RunEnd helpers, explicit priorities, and single ReviveState owner
- design-review-001 F6 (erred z-design): one-off: depends_on omitted c0569 and f0217 despite Design relying on c0569 fan-out and TwoPlayer; added both
- design-review-001 F7 (erred zz-test, upstream z-design): zz-test/a-test-must-fail-with-the-feature-deleted
- design-review-001 F8 (erred z-design): z-design/experiment-records-what-the-script-prints
- design-review-002 F1 (erred zz-test, upstream z-design): zz-test/source-pins-name-what-the-design-names
- design-review-002 F2 (erred z-design): one-off: round-2 stub loaders hardcoded pre-f0550 Rojo paths instead of accepting both legacy and namespaced Game mounts
- design-review-002 F3 (erred zz-test, upstream z-design): zz-test/pin-fail-safes-where-they-act
- design-review-002 F4 (erred zz-test, upstream z-design): zz-test/a-test-must-fail-with-the-feature-deleted
- design-review-003 F1 (erred zz-test, upstream z-design): one-off: w.fireKey passed a fresh { Name = keyName } table instead of the singleton enum.KeyCode[keyName]
- design-review-003 F2 (erred z-design): one-off: Round 2 added Endings.luau and init.luau to Design/Touched modules but missed updating Implementation steps and Affected specs
- review-001 F1 (erred zz-execute, upstream z-design): one-off: OfferView.render set Active=false without setting Visible=false on REVIVE and DECLINE buttons outside phase=="offer"; deferred to c0824
