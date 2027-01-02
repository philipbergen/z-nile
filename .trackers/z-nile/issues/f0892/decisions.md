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

## D3 | design | 2027-01-02 | Risky redesign: test-env isolation, f0619 chore dependency, and fail-closed StartID
- Trigger: choice
- Choice: Isolate ZN_HEAVY_TEST_SLOTS, ZN_HEAVY_TEST_SLOTS_DIR, and XDG_CACHE_HOME in gittest.Env and fence.luau; depend on c0895 for f0619 Overrides; fail closed on probe.StartID errors; remove unused testsem.Active; scope release with defer
- Alternatives: Add PICKMAN_FENCE_SPECS check only in ResolveDir; keep unused Active export; defer f0619 update to a post-merge chore
- Pros: Eliminates nested self-deadlock under pickman_signal_jail; keeps promoted f0619 green on main; enforces zz-arch fail-closed and zero-dead-code rules
- Cons: Touching gittest widens affected Go test packages; f0892 waits on c0895 before zn ready
- Ref: none
