# decisions

## D1 | design | 2026-12-25 | Union base-raft paths inside ready.go
- Trigger: choice
- Choice: Return below from readyOnMembers/readyOptimisticMembers and union its ls-tree paths inside ready.go only for LintCheckSnapshot
- Alternatives: Modify deliveryutil.LintCheckSnapshot to accept multiple base refs, or skip checkpaths lint on --on readies
- Pros: Smallest change (ready.go + ready_test.go only); keeps check.sh strictly read from origin/main and keeps checkpaths strict for paths missing from both trees
- Cons: Runs one extra local git ls-tree per snapshot lint when --on is passed
- Ref: none

## D2 | design | 2026-12-25 | Resolve --on before early raft check
- Trigger: choice
- Choice: Validate --on and obtain onBaseTip right before the early recordRefusal check on the raft path
- Alternatives: Keep early recordRefusal before --on resolution and only apply onBaseTip inside MoveOnOrigin
- Pros: Prevents false early refusals on valid stacked rafts and keeps existing --on error messages consistent with the single-issue path
- Cons: On a raft with both an invalid --on target and a bad check.sh path, the --on error surfaces first
- Ref: none
