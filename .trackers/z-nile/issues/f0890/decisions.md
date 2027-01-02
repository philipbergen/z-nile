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

## D4 | design | 2027-01-02 | Fail-closed staleness gating and Pass 2 path-conflict reservation (W1 rework)
- Trigger: choice
- Choice: Gate AllOpenHumanRuled on mtime < latestRulingCommitUnix (computed with git log --follow), parse Open to the human bullets via shared splitOpenHumanBullets matching ruledBulletRe only (never Guessed), fail closed on duplicate ## Q<n> keys in IsInlineRuled, and enforce NormalizeTouchedPaths/activeRes/selected conflict checks plus unknownReadyQueue serialization in PlanFanout Pass 2
- Alternatives: Unconditional AllOpenHumanRuled bypass or Pass 2 auto-ready without path reservations
- Pros: Prevents permanent mutual deadlock on overlapping standalone prepared issues, prevents historical rulings or zn stop moves from clearing fresh genuine questions.md, and keeps all guards fail-closed
- Cons: Slightly larger PlanFanout Pass 2 and requires backdating stale dispatch questions.md before ruling commits in tests
- Ref: none

## D5 | design | 2027-01-02 | Net-added ruling diffs, anchored inline rulings, and complete upstream skip metadata (design-review-001)
- Trigger: choice
- Choice: Subtract removed `(kind, date)` ruling markers per commit and anchor canonical ruling lines outside fences/backticks in LatestRulingCommitUnix; restrict IsInlineRuled to heading or anchored unfenced non-option body lines via shared splitQuestionSections; wire BlockedBy on Pass 1 !Claimable/active unlandedOns and Pass 2 wontDo/undesigned skips; separate serialization from maxConc in unknownReadyQueue
- Alternatives: Compare YYYY-MM-DD marker strings against mtime, or keep unanchored regex matching across full section text
- Pros: Prevents terminology rewrites, zn renumber edits, mid-line prose citations, and quoted/fenced rulings in questions.md from falsely clearing unanswered owner questions; guarantees Rule B1/AC4 across all PlanFanout skip branches
- Cons: Adds splitQuestionSections refactor in questions.go and hunk-local fence tracking in LatestRulingCommitUnix
- Ref: none
