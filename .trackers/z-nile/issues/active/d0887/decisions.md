# decisions

## D1 | design | 2027-01-02 | Keep go_test_flags() unchanged and intercept go_test_cache in go_test_guarded()
- Trigger: choice
- Choice: Keep go_test_flags() omitting -count=1 when go_test_cache=on, and have go_test_guarded() prepend -count=1 and delegate hit/miss planning to zn gocache test-plan/test-record.
- Alternatives: Modify go_test_flags() to always emit -count=1 and file a chore overriding c0609/gate-app-gocache.spec.luau.
- Pros: Zero promoted-spec overrides; c0609, d0760, and d0761 acceptance tests stay green untouched; go test always receives -count=1.
- Cons: go_test_flags() omitting -count=1 serves as the cache-enabled signal rather than the literal go test flag list.
- Ref: none

## D2 | design | 2027-01-02 | Extend zn gocache with test-plan/test-record instead of adding a new top-level command
- Trigger: choice
- Choice: Add test-plan and test-record subcommands to existing zn gocache (internal/gocache + internal/cmd/gocache) reusing goaffected.WatchedScripts() and RuntimeEdges().
- Alternatives: Add a new top-level zn go-test-cache command or wrap go test inside testpool.
- Pros: No top-level command churn (cmd/zn, gostatus_test); single source of truth for external test inputs via goaffected; works identically across direct sandbox-exec and testpool KindSignal.
- Cons: Adds one go list -json call (~4.5s across z-nile/go) when go_test_cache=on is active.
- Ref: none

## D3 | implementation | 2027-01-02 | Preserve trailing tab in acceptance parsePlan for empty keys
- Trigger: guess
- Choice: Replace strings.TrimSpace(out) with strings.TrimRight(out, "\r\n") in acceptance/testcache_test.go parsePlan
- Alternatives: Keep strings.TrimSpace (impossible to satisfy len(parts)==4 when last row has empty key); emit sentinel key (violates AC2 empty-key assertion)
- Pros: Unblocks AC2 fail-closed empty-key checks without changing any AC invariant
- Cons: Modifies one line of sequestered acceptance/testcache_test.go, requiring final-review Acceptance audit
- Ref: G1
