# decisions

## D1 | design | 2027-01-02 | Atomic os.Link JSON lease with flock takeover mutex
- Trigger: choice
- Choice: Write complete JSON lease (PID, kernel start id, random token) to a temp file, publish via os.Link to <key>.running.lock, and serialize dead-owner takeover with syscall.Flock on .takeover.lock
- Alternatives: Pure syscall.Flock on running.lock without PID+start-id record; multi-file directory lock matching fence.luau
- Pros: Zero partial-write window, inspectable PID+start-id matching tests-run.lock semantics, kernel-enforced takeover mutex cleanup on crash, works across both OS processes and same-process goroutines
- Cons: Requires hard-link support in ProofDir (standard on macOS APFS and Linux ext4/tmpfs) and leaves a 0-byte .takeover.lock dotfile after a crash takeover
- Ref: none

## D2 | design | 2027-01-02 | Wire AcquireOrWait into in-process Go callers without altering zn proof-cache CLI
- Trigger: choice
- Choice: Wire AcquireOrWait and defer Release into deliveryutil.RunCheck and check.PromoteCheck while keeping zn proof-cache CLI subcommands and usage unchanged
- Alternatives: Add lease flags to zn proof-cache CLI and shell traps in check.sh; leave all callers unwired
- Pros: Real zn check and zn promote-check runs deduplicate immediately with zero self-deadlock against child ac.sh and zero overrides against c0594 golden CLI usage
- Cons: Shell-level check.sh gate invocations continue using ReadReceipt until a separate CLI/shell chore opts in
- Ref: none
