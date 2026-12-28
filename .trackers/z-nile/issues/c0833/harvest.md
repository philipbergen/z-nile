# Harvest: c0833

- design-review-001 F1 (erred z-design): one-off: missed existing TestMain in internal/livecmd/livecmd_test.go when centralizing ZN_LIVE_CALL_BUDGET=20 for livecmd tests
- design-review-001 F2 (erred z-design): one-off: AST acceptance checks omitted negative-bound and non-empty short ZN_LIVE_CALL_BUDGET= override assertions
- design-review-001 F3 (erred z-design): one-off: check.sh fell back to /tmp for its log and omitted go_shared_cache
