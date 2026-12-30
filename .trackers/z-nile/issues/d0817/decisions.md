# decisions

## D1 | design | 2026-12-30 | Propagate external scratch base via PICKMAN_TEST_SCRATCH_BASE
- Trigger: choice
- Choice: Export validated <phys>/tmp as PICKMAN_TEST_SCRATCH_BASE only when ZN_SCRATCH_DIR is set (direct fence.luau and pooled testpool), strip any caller-supplied value, and leave ZN_SCRATCH_DIR unset.
- Alternatives: Keep ZN_SCRATCH_DIR set inside jailed specs; match a wildcard .+/tmp pattern in repo-fence.spec.luau.
- Pros: Preserves c0610 AC7 (ZN_SCRATCH_DIR unset inside specs), avoids weakening repo-fence to a wildcard, and stops hardcoding /Volumes/zn-scratch/tmp.
- Cons: Touches fence.luau, repo-fence.spec.luau, and testpool/{types,pool}.go plus a legacy znlive types.go guard.
- Ref: none

## D2 | design | 2026-12-30 | Guard legacy znlive pool when ZN_SCRATCH_DIR is set
- Trigger: choice
- Choice: In fence.luau, fall back to direct sandbox-exec if ZN_SCRATCH_DIR is non-empty and main's testpool/types.go lacks PICKMAN_TEST_SCRATCH_BASE (matching the existing c0194 profile.go guard).
- Alternatives: Always use the pooled path and require restarting znlive first; always accept /Volumes/zn-scratch/tmp as a fallback.
- Pros: Prevents false failures before main's znlive pool is rebuilt with d0817, with zero effect when ZN_SCRATCH_DIR is unset.
- Cons: Adds one small read of types.go in the ZN_SCRATCH_DIR pooled branch.
- Ref: none
