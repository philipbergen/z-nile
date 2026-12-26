# decisions

## D1 | design | 2026-12-25 | Pure 3-section contract hash cutover (no legacy fallback)
- Trigger: choice
- Choice: Cut over directly to hashing Problem, Solution, and Acceptance criteria with no legacy 5-section verification fallback (owner ruling Q2-2).
- Alternatives: Keep a read-only legacy 5-section fallback for existing pre-f0704 approval.md and rework.md rows.
- Pros: Single hash rule everywhere with minimal diff and no hidden compatibility traps.
- Cons: All 53 non-done approval.md files (3 active: c0188, c0570, f0482) and c0250 rework.md require one re-approval after landing, and all 19 promoted specs + 8 goldens must be updated.
- Ref: none

## D2 | design | 2026-12-25 | Prerequisite chore c0766 for promoted acceptance overrides
- Trigger: choice
- Choice: Depend on prerequisite chore c0766 to narrow all 19 promoted acceptance test files and 8 c0594 golden files (owner ruling Q1 Option 1).
- Alternatives: Close f0704 and re-capture as a chore; or add a 3-file chore alongside a legacy 5-section fallback.
- Pros: Preserves f0704 feature identity, obeys the override rule cleanly, and keeps main green.
- Cons: c0766 must align its Problem/Solution with its Steelman and land before f0704 executes.
- Ref: none

## D3 | design | 2026-12-25 | Keep DisplayHeads separate from ContractHeads for FencedEnds
- Trigger: assumption
- Choice: Export DisplayHeads() containing all 5 displayed headings and switch FencedEnds to use it while ContractHeads() hashes 3 sections.
- Alternatives: Have FencedEnds iterate the 3-section ContractHeads() directly.
- Pros: Preserves fenced-heading detection inside ## Design and ## Test plan and keeps trackerindex parity green.
- Cons: Maintains two small heading slices (contractHeads and displayHeads) in contract.go.
- Ref: none

## D4 | design | 2026-12-25 | Separate 5-section hash for design-stage rework resolution
- Trigger: assumption
- Choice: Add BuildDesignReworkContract using DisplayHeads() (5 sections) for rework --stage design rejection/resolution while keeping approval.md, explainer.html, and rework --stage idea strictly on the 3-section ContractHeads() hash.
- Alternatives: Reuse the 3-section hash for rework --stage design (deadlocks edits that touch only ## Design or ## Test plan), or drop the rejected-hash check for design rework (breaks no-op refusal).
- Pros: Editing ## Design or ## Test plan closes a design rework cleanly, no-op design: ready flips remain refused, and approval.md keeps zero legacy fallback.
- Cons: Threads designHash through EntryOpen, EvalReworkState, and all rework callers (~16 Go files).
- Ref: none

## D5 | implementation | 2026-12-26 | Update two stale restack message assertions in stack-land.spec.luau
- Trigger: assumption
- Choice: Update lines 219 and 262 in stack-land.spec.luau from ./zn restack to zn restack.
- Alternatives: Leave lines 219 and 262 stale (causes stack-land.spec.luau to fail when modified on this branch); or file a separate chore first.
- Pros: Keeps the modified spec passing under suspended luau_specs without blocking R0494.
- Cons: Includes a 2-line pre-existing test expectation fix alongside the ## Design -> ## Solution edit.
- Ref: none

## D6 | implementation | 2026-12-26 | Update acceptance_audit_test.go contract-drift edit to Solution
- Trigger: assumption
- Choice: Change acceptance_audit_test.go line 567 from editing ## Design (D1. -> D2.) to editing ## Solution (S. -> S2.).
- Alternatives: Drop the design assertion from TestApproveReview001Regressions.
- Pros: Preserves full regression coverage of Changed merging across design, guesses, and PostApprovalEdits.
- Cons: Touches one unit test file outside the original Touched modules list.
- Ref: none
