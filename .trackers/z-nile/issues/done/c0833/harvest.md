# Harvest: c0833

- design-review-001 F1 (erred z-design): one-off: missed existing TestMain in internal/livecmd/livecmd_test.go when centralizing ZN_LIVE_CALL_BUDGET=20 for livecmd tests
- design-review-001 F2 (erred z-design): one-off: AST acceptance checks omitted negative-bound and non-empty short ZN_LIVE_CALL_BUDGET= override assertions
- design-review-001 F3 (erred z-design): one-off: check.sh fell back to /tmp for its log and omitted go_shared_cache
- review-001 F1 (erred z-design, upstream zz-review): one-off: design raised ZN_LIVE_CALL_BUDGET to 20s in tests but missed that internal/livecmd/autostart.go ignores ZN_LIVE_CALL_BUDGET and hardcodes startBudget = 2s
- review-001 F2 (erred z-design, upstream zz-review): one-off: design audit left TestOpenURLOutsideCallBudgetAndBounded part 1 at ZN_LIVE_CALL_BUDGET=0.2 around cold app startup inside AC2
- design-review-003 F1 (erred z-design): zz-test/no-vacuous-pass — AC3 checked autostartBudget only by shallow AST presence and delegated runtime behavior to editable client_autostart_test.go; fixed with a sequestered go test -overlay test and positive autostart() wiring assertions
- design-review-003 F2 (erred z-design): zz-test/no-vacuous-pass — AC2 checked warmPos < setBudgetPos without asserting openPos > setBudgetPos; fixed by asserting warmPos < setBudgetPos < openPos
