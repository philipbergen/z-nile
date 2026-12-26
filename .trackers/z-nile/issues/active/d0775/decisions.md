# decisions

## D1 | design | 2026-12-25 | Pass raftHome explicitly to JudgeBindDelta
- Trigger: choice
- Choice: Add raftHome string to JudgeBindDelta and pass rootToHome[raftRoot] from VetBindCommit
- Alternatives: Infer raftHome from memberHomes or add a registry parameter to JudgeBindDelta
- Pros: Keeps JudgeBindDelta pure, fails closed when raftHome is empty, and avoids assuming a member map is non-empty
- Cons: Updates the 2 internal call sites (bindvet.go and bindvet_test.go)
- Ref: none

## D2 | design | 2026-12-25 | Include raft in promotecheck unless ZN_BIND_EARLY or partial ZN_BIND_MEMBERS
- Trigger: assumption
- Choice: Exclude raft only when ZN_BIND_EARLY is non-empty or ZN_BIND_MEMBERS is a strict subset of members
- Alternatives: Exclude raft whenever ZN_BIND_MEMBERS is non-empty
- Pros: Matches done.go:367, which always sets ZN_BIND_MEMBERS even on non-early landings
- Cons: Slightly more state in RunPromoteCheck (one includeRaft boolean)
- Ref: none

## D3 | design | 2026-12-25 | Add watch.txt alongside promoted R0371 spec
- Trigger: choice
- Choice: Commit z-nile/tests/acceptance/R0371/watch.txt with the promoted rc1-cluster-approval.spec.luau instead of exempting raft specs from watch-check
- Alternatives: Exempt raft-level acceptance specs in watchmap/watch.go
- Pros: Keeps watch-check strict and ensures rc1-cluster-approval.spec.luau is selected when work or ready code changes
- Cons: Future rafts with *.spec.luau acceptance files must carry watch.txt (Go *_test.go files need none)
- Ref: none

## D4 | design | 2026-12-25 | Synthesize raft watch.txt at promotion via folder-only WatchCaptureFolder
- Trigger: choice
- Choice: Call deliveryutil.WatchCaptureFolder in done.go when promoting raft *.spec.luau without watch.txt, and validate the synthesized watch.txt in bindvet.go and donevalidate.go
- Alternatives: Exempt raft acceptance specs from watch-check, or require manual watch.txt before done
- Pros: Keeps watch-check strict, never rewrites unrelated tests/**/*.watch.txt files, and lets future Roblox rafts with *.spec.luau acceptance specs land cleanly
- Cons: Adds a small folder-only helper in watchmap/capture.go and a narrow synthesized watch.txt rule in bindvet.go and donevalidate.go
- Ref: none

## D5 | design | 2026-12-25 | Check ZN_BIND_MEMBERS against unlanded members and disable cache when omitting raft
- Trigger: assumption
- Choice: Compare ZN_BIND_MEMBERS against non-done members (m.State != store.StateDone) and force canCache=false whenever raft.Kind == store.KindRaft && !includeRaft
- Alternatives: Compare against all members or add ZN_BIND_EARLY to PromoteCheckKeyInput
- Pros: Preserves PromoteCheckKeyInput schema (c0613), prevents early-run cache poisoning, and includes raft acceptance on the final landing after --through
- Cons: Early/partial runs bypass promote-check receipt caching
- Ref: none

## D6 | implementation | 2026-12-26 | Sort rollbackOf dirs deepest-first
- Trigger: choice
- Choice: Copy and sort st.movedDirs by descending slash count inside rollbackOf while keeping mkdirTracked appending child before parent deduplicated
- Alternatives: Insert raft child before existing parent in mkdirTracked, or keep plain insertion order
- Pros: Guarantees parent <home>/tests/acceptance is only checked after all children across member and raft promotions regardless of order
- Cons: One small sort.SliceStable over a handful of strings during rollback
- Ref: none

## D7 | implementation | 2026-12-26 | Adapt ac1_promote_test.go fixture isolation and git binary
- Trigger: assumption
- Choice: Use gittest.RealGit(t) and per-subtest fixture directories in acceptance/ac1_promote_test.go
- Alternatives: Block waiting for human approval of fixture bug, or relax z-nile/bin/git
- Pros: Preserves every AC1 invariant and keeps subtests parallel both inside and outside zn dispatch
- Cons: Touches one regular file under acceptance/ (recorded as G1 for Acceptance audit)
- Ref: G1
