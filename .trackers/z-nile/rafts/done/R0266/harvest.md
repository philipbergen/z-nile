# Harvest: R0266

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: TestRunChildForwardsSignalsToTheGroup in front_round4_test.go hung 15s when SIGHUP was inherited as SIG_IGN in headless tool shells; fixed by re-execing ignored-signal subtests with DEFAULT disposition under a 30s timeout
- final-review-001 F2 (erred zz-execute, upstream z-design): zz-execute/go-exec-resolves-from-child-env-path
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: rounds.go split "appro" + "ve" to slip past approvals_test.go instead of registering a narrow allowance with daemon import guard (per zz-test/narrow-guard-allowances); fixed in rounds.go and approvals_test.go
