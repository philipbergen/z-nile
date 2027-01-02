# decisions

## D1 | design | 2027-01-02 | Hybrid filesystem semaphore plus mergetrain MaxVerifying
- Trigger: choice
- Choice: Add stdlib-only z-nile/go/internal/testsem backed by meta.lock + atomic slot-<i>.json files in a user-private cache dir, paired with mergetrain.Config.MaxVerifying (default 1)
- Alternatives: In-memory znlive-only semaphore RPC; OS flock-only lock files without holder metadata
- Pros: Works with ZN_LIVE=off and across multiple repos/worktrees; persists holder label/pid/start_id across daemon restarts; mergetrain avoids premature VerifyTimeout while slots wait
- Cons: Processes on the same machine must agree on ZN_HEAVY_TEST_SLOTS for strict global count; adds brief flock coordination on meta.lock
- Ref: none

## D2 | design | 2027-01-02 | Fail-closed proc.StartID reclamation and jailed-spec isolation
- Trigger: choice
- Choice: Reuse proc.StartID with ErrNoSuchProcess-only dead detection (failing closed on other errors) and disable default HOME slot dir under PICKMAN_TEST_JAIL unless ZN_HEAVY_TEST_SLOTS_DIR is explicitly set
- Alternatives: Kill-0 liveness only (vulnerable to PID reuse); always write into repo .cache (breaks multi-repo machine-wide bound)
- Pros: Matches tests-run.lock semantics byte-for-byte without spawning ps/perl; prevents accidental eviction on EPERM; keeps jailed specs isolated
- Cons: Inside a jailed spec without ZN_HEAVY_TEST_SLOTS_DIR the semaphore is a no-op, matching proofcache and staticcache
- Ref: none
