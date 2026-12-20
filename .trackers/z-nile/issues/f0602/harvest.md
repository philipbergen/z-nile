# Harvest

- design-review-001 F1 (erred zz-test, upstream z-design): one-off: acceptance test deleted only local ref without origin/remote ref, skipped finish before cascade, and misordered done hold check vs approval/base check
- design-review-001 F2 (erred zz-test, upstream z-design): one-off: initial acceptance tests relied only on non-TTY CLI calls and left TTY-gated rework/resolve and full AC clauses unexercised
- design-review-001 F3 (erred z-design): one-off: planned usage string edits would have conflicted with promoted c0523/c0594 specs and porttest
- design-review-001 F4 (erred zz-arch, upstream z-design): one-off: draft placed git/tracker adapters on pure leaf package optstack instead of stateutil/stackhold.go
- design-review-001 F5 (erred z-design): one-off: missed wave_a3 query.Options dispatch lacking StdinIsTTY and missed boundcmd PreToolUse guard for stack resolve
- design-review-001 F6 (erred z-design): one-off: missed tier-1 fallback fork prevention in workwalk, trackerindex ReadyHolder parity, and CheckSingleReady isLight with empty deps
- design-review-001 F7 (erred z-design): one-off: missed On: edges in approve/gather.go closure/unitsOf and StackHold attachment in approve/apply.go look()
- design-review-001 F8 (erred z-design): one-off: missed unstarted upper raft branch, post-cascade trace/approval semantics, and pre-BuildBase oldBase capture in E6
- design-review-001 F9 (erred z-design): one-off: missed live-cli.watch.txt, statebus RemapItemIDs, ValidateCommit error string, and livecmd busindex channel list
- design-review-001 F10 (erred z-design): one-off: omitted design guesses G2–G5 in guesses.md for opt-in flag, mergetrain boundary, stack resolve surface, and post-cascade approval/trace rule
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: Round 1 edits to stack_test.go left R0090 non-tip in AC1, skipped trace/stage before waiting assertions in AC2, and expected wait instead of rework in AC4
- design-review-002 F2 (erred zz-test, upstream z-design): one-off: Round 1 stack_test.go omitted two-tip fork, CollectHot parity, stageproof.Decide/bottom-up landing, design rework upgrade, RemapItemIDs, dirty worktree cascade, boundcmd check, and healthy continue/restack
- design-review-003 F1 (erred z-design, upstream zz-review): one-off: optimistic workwalk step order checked stage on non-tip base rafts before fork detection, allowing origin/main advances to trigger an infinite re-staging loop
- design-review-003 F2 (erred zz-test, upstream z-design): one-off: AC2 CollectHot parity probe skipped under ZN_LIVE=off instead of starting an in-process trackerindex + wire.Server
