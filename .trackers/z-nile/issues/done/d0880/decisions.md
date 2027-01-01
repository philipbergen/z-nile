# decisions

## D1 | design | 2026-12-31 | Bounded retry schedule and retried git reset on rollback
- Trigger: choice
- Choice: Use a 5-retry exponential backoff (50/100/200/400/800 ms, 1.55 s total) inside internal/cmd/approve/index_lock.go for git add, git commit, and rollback git reset -q HEAD --, always restoring files with saved modes and wrapping any rollback error onto the primary error.
- Alternatives: Global retry inside stateutil.MustGit; single fixed-delay retry; ignoring git reset errors on rollback
- Pros: Covers ~200 ms transient contention without slow hangs on stale locks; keeps blast radius strictly inside internal/cmd/approve; prevents silent rollback failure when git reset also hits index.lock.
- Cons: Commands outside internal/cmd/approve do not inherit retry; a stale lock appearing between git add and git commit incurs one extra 1.55 s retry window during rollback.
- Ref: none

## D2 | implementation | 2026-12-31 | Deterministic git shim for AC1 transient index.lock acceptance test
- Trigger: guess
- Choice: Replace the 200 ms goroutine sleep in acceptance/index_lock_test.go with a per-test git wrapper shim in t.TempDir() that injects index.lock on the first git add and first git commit
- Alternatives: Keep the 200 ms sleep; lengthen the sleep to 500-1000 ms; escalate and re-design d0880
- Pros: Eliminates wall-clock race under host load, proves both git add and git commit retry against real git, preserves AC1 invariant and Overrides: none
- Cons: Modifies an existing sequestered acceptance file (requiring Round 2 Acceptance audit and owner approval of G1)
- Ref: G1
