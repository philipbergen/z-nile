# decisions

## D1 | idea | 2027-01-02 | Fix c0250 board test fixture in promoted test
- Trigger: choice
- Choice: Wrap {{MARKED}} in <script> and pass -O in z-nile/tests/acceptance/c0250/cli_block_resolve_test.go
- Alternatives: Leave test opening browser on macOS
- Pros: Eliminates real browser hijacking and broken raw JS rendering during tests
- Cons: None
- Ref: G1
