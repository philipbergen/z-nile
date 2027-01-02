# decisions

## D1 | design | 2027-01-02 | Raise risk from easy to normal for Go acceptance tests
- Trigger: assumption
- Choice: Set risk: normal in c0895.md and write a Go acceptance test (acceptance/narrow_test.go) matching c0845 and c0735
- Alternatives: Keep risk: easy with a Short note pointing to a .spec.luau file; change deliveryutil.EasyNote inside this chore
- Pros: Follows z-nile Go-only acceptance rule, satisfies deliveryutil.EasyNote without touching tooling code, keeps approval: auto and 0 default design-review rounds
- Cons: Requires a Simpler: line, full Design sections, and acceptance/narrow_test.go instead of a 5-line Short note
- Ref: none

## D2 | design | 2027-01-02 | Default ZN_HEAVY_TEST_SLOTS=4 in startDaemon before caller env overrides
- Trigger: choice
- Choice: Call setEnv(e, "ZN_HEAVY_TEST_SLOTS", "4") in f0619/fixture_test.go::startDaemon right after ZN_LIVE_BUS_SYNC=off and before applying caller env overrides
- Alternatives: Pass ZN_HEAVY_TEST_SLOTS=4 at each call site in ac1-ac4; hardcode ZN_HEAVY_TEST_SLOTS=4 after caller overrides; leave default at 1 and rewrite f0619 tests
- Pros: One-line edit covers all f0619 parallel-verification tests, preserves caller override precedence, ignored harmlessly on current main and honored after f0892 lands
- Cons: Also sets ZN_HEAVY_TEST_SLOTS=4 for ac5/ac6 daemons (none of which depend on MaxVerifying=1)
- Ref: none
