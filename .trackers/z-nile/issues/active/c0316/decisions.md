# decisions

## D1 | design | 2026-12-25 | Reuse lessons package and c0136 step lines for escapes
- Trigger: choice
- Choice: Keep escape parsing, stage mapping, and reporting in z-nile/go/internal/cmd/lessons/escapes.go reading c0136 Erred:/Upstream: lines, with shared deliveryutil.HarvestProblem for gates
- Alternatives: Create a separate escapes package with a new Stage: review line and date cutover
- Pros: Smaller diff; reuses parseStepsGroup, query.ParseApproval, and c0136; zero duplicate stage fields
- Cons: Couples escape helpers to the lessons package and maps every review step into three stages
- Ref: none

## D2 | design | 2026-12-25 | Scope PendingRedesign to backlog items and order gate checks
- Trigger: choice
- Choice: Compute PendingRedesign only when item.State == backlog via query.PartsOf and query.HashContract, and check defect reworks: before HarvestProblem parse errors and pending redesign
- Alternatives: Compute PendingRedesign across active/done items or check harvest/approval parse errors before missing defect reworks:
- Pros: Prevents done/active items from accepting stale redesign entries and gives clear defect refusal precedence
- Cons: Requires loading State and folderFiles in Load/LoadTree and status/stagegate
- Ref: none

## D3 | design | 2026-12-25 | Use non-retired slug for the first lesson
- Trigger: choice
- Choice: Write the first lesson as z-nile/skills/zz-rules/lessons/wait-before-shortening-check.md with recurs: citing the c0316 note
- Alternatives: Recreate z-nile/skills/zz-rules/lessons/asked-means-wait.md
- Pros: Passes lessons --check because zz-rules/asked-means-wait is retired in graduated.tsv
- Cons: Uses a different filename than the retired historical lesson
- Ref: none

## D4 | design | 2026-12-25 | Respect lessons_harvest switch and keep late harvest out of trace staleness
- Trigger: choice
- Choice: Gate live escape checks with deliveryutil.HarvestOn (matching stagegate/lessons.Run) and exempt raftDir/harvest.md plus lesson files in trace.isLedgerFile
- Alternatives: Always hard-enforce escape gates regardless of settings.toml or fail trace --check after late final-review harvest
- Pros: Honours owner settings.toml suspension until enabled and lets final-review harvests land without staling sealed trace.md
- Cons: Live enforcement activates only when lessons_harvest is turned on; trace exempts ledger files from staleness
- Ref: none

## D5 | implementation | 2026-12-26 | Add .gitignore to acceptance fixture
- Trigger: guess
- Choice: Ignore .worktree/, .cache/, and **/prompt.md inside newFixture in acceptance/c0316_test.go
- Alternatives: Weaken MainCheckoutGuards to ignore nested gitlinks and runtime files; stop and escalate for a sequestered fixture update
- Pros: Preserves all acceptance criterion invariants and production guards with a 1-line fixture parity change
- Cons: Modifies an existing file under acceptance/, requiring an explicit Acceptance audit line in final review
- Ref: G1
