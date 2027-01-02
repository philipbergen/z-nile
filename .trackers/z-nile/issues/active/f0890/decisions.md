# decisions

## D1 | design | 2027-01-02 | Filter empty backlog rafts and stale dispatch questions inside fanout
- Trigger: choice
- Choice: Apply empty-raft and stale-dispatch-question filtering in fanout preparation (cmd.go) and PlanFanout (fanout.go), while keeping Collect/CollectHot parity via shared DocPath/QuestionsPath fields
- Alternatives: Filter globally inside workread.go and hot.go for all zn work subcommands
- Pros: Zero risk to zn work next/queue callers and tests; preserves Collect/CollectHot reflect.DeepEqual parity; runs git log only for items with an active dispatch questions.md
- Cons: zn work next still sees empty backlog rafts until separately changed
- Ref: none

## D2 | design | 2027-01-02 | Detect ruling commits by added ruling markers in git log patch
- Trigger: choice
- Choice: Identify ruling commits via a pure LatestRulingCommitUnix parser over git log -n 20 -p checking added canonical ruling markers (Ruled, RULED, Scope decision, Decided with the user, Approval decision, Avoid override) and compare mtime < commitUnix
- Alternatives: Compare against any commit touching the doc, or parse commit subjects only
- Pros: Fail-closed: typo fixes or doc renames never falsely clear a fresh questions.md, and newer questions written after a ruling stay blocking
- Cons: Relies on canonical owner-ruling markers in the document diff
- Ref: none

## D3 | design | 2027-01-02 | Keep isolated map[string]string unchanged and add isolated_details
- Trigger: choice
- Choice: Keep FanoutPlan.Isolated as map[string]string and add FanoutPlan.IsolatedDetails map[string]FanoutBlocker alongside additive fields on FanoutSkip
- Alternatives: Change Isolated from map[string]string to map[string]FanoutBlocker
- Pros: Preserves 100% backward compatibility with f0727 promoted acceptance tests and existing JSON consumers while delivering all structured blocker fields
- Cons: Isolated reason appears in both isolated and isolated_details
- Ref: none
