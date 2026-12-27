# decisions

## D1 | design | 2026-12-27 | Scope design-record gate to current review policy
- Trigger: choice
- Choice: Require approving hash-quoted design-review-NNN.md for defect closures and risk: risky tickets, and enforce the quote on any ticket that has a design review
- Alternatives: Keep 2026-11-01 universal rule (reversing c0435/c0458/c0666); close c0161 as superseded
- Pros: Preserves zero-round prep for unreviewed easy/normal tickets while closing the defect-closure gap and catching stale edited designs
- Cons: Narrows the 2026-11-01 universal rule; recorded via Scope decision (user, 2026-12-26)
- Ref: none

## D2 | design | 2026-12-27 | Detect defect closures deterministically
- Trigger: choice
- Choice: Match type: defect (or d-prefix with empty type) whose ## Design section declares No code change or Close without code change outside fences and HTML comments
- Alternatives: Match any mention of does not reproduce anywhere in the document
- Pros: Zero false positives on normal defect fixes that explain reproduction conditions; catches both full-design and short-note closures
- Cons: Requires closures to declare No code change in ## Design as z-design and defect.md instruct
- Ref: none

## D3 | design | 2026-12-27 | Support f0618 staged preps in design-record
- Trigger: choice
- Choice: In the main checkout with an origin, read the issue stage when FindStaged finds one; otherwise refuse and name prep worktree or stage
- Alternatives: Refuse unconditionally in the main checkout
- Pros: Supports both prep worktrees and f0618 worktree-free staged preps while preventing subagents from hashing a wrong checkout copy
- Cons: Adds a FindStaged check before the main-checkout refusal
- Ref: none

## D4 | implementation | 2026-12-27 | Minimal acceptance fixture adaptation in designrecord_test.go
- Trigger: guess
- Choice: Add .gitignore (.cache/ and .worktree/) in newFixture and set raft: R0010 on d0010 in TestAC3
- Alternatives: Leave acceptance/ untouched and fail AC3/AC4; change production clean-tree or checkRaftOrder checks
- Pros: Keeps all AC invariants intact and exercises DesignReviewProblem on d0010 and sequential new raft commands cleanly
- Cons: Modifies an existing regular file under acceptance/, requiring Acceptance audit: in final review
- Ref: G3
