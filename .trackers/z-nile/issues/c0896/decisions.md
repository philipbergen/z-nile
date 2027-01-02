# decisions

## D1 | idea | 2027-01-02 | Fix c0250 board test fixture in promoted test
- Trigger: choice
- Choice: Wrap {{MARKED}} in <script> and pass -O in z-nile/tests/acceptance/c0250/cli_block_resolve_test.go
- Alternatives: Leave test opening browser on macOS
- Pros: Eliminates real browser hijacking and broken raw JS rendering during tests
- Cons: None
- Ref: G1

## D2 | design | 2027-01-02 | Scope whole-file merge-base pin to sequestered execution
- Trigger: choice
- Choice: Enforce exact merge-base two-line diff only while sequestered (C0896_BASE_FILE), and keep the runtime open/xdg-open stub and structural checks permanently after promotion
- Alternatives: Pin a static SHA-256 digest of the entire cli_block_resolve_test.go after promotion
- Pros: Prevents accidental deletions during c0896 while avoiding false failures when active c0321 or future chores edit unrelated lines of cli_block_resolve_test.go
- Cons: Post-promotion check verifies only the board fixture, -O flag, formatting, and presence of all TestC0250CLI* functions rather than every byte of the file
- Ref: none
