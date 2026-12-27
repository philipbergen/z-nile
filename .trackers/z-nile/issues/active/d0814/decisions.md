# decisions

## D1 | design | 2026-12-27 | Separate prepare, sequential confirm, and commit phases inside batch.go
- Trigger: choice
- Choice: Split batch.go into prepare, sequential confirm in first-seen input order, and commit/push per destination, with batchPreconfirmed for digest.go and apply.go
- Alternatives: Confirm inside each destination loop; add a --one-by-one flag or second CLI mode; force digest/apply to prompt per ticket
- Pros: Preserves input-order prompting, zero prompts for invalid/already-approved tickets, 1 commit and 1 push per destination, zero extra fetch -q origin main, and keeps promoted f0639/f0714/f0709 green
- Cons: Requires splitting recordWorktreeBatch and approveOriginLayerBatch into prepare and commit helpers and adding an unexported batchPreconfirmed entry point
- Ref: none

## D2 | design | 2026-12-27 | Verify origin/main TOCTOU drift inside PublishCommit build(snap)
- Trigger: choice
- Choice: Re-verify origin/main contract hashes inside publishMainBatch's build(snap) callback against the freshly fetched snapshot
- Alternatives: Run a separate git fetch -q origin main after confirmation; skip TOCTOU check on origin/main batches
- Pros: Zero extra fetch -q origin main calls (preserving TestF0709AC1 fetch cap), fails closed per drifted ticket without blocking unaffected siblings
- Cons: Slightly more logic inside publishMainBatch build callback to scan snap.Paths and drop drifted IDs
- Ref: none

## D3 | implementation | 2026-12-27 | Keep approveOriginLayerBatch wrapper for acceptance_audit_test.go
- Trigger: choice
- Choice: Keep a thin approveOriginLayerBatch wrapper calling prepareOriginLayerBatch and commitOriginLayerBatch with confirm=false
- Alternatives: Modify acceptance_audit_test.go outside Touched modules
- Pros: Preserves existing unit test without editing files outside Touched modules
- Cons: One small wrapper function remains in batch.go
- Ref: none

## D4 | implementation | 2026-12-27 | Fail closed on raw doc changes in origin/main TOCTOU check
- Trigger: choice
- Choice: Check doc != it.doc alongside reHash != it.hash in mainContractHashFromSnap inside publishMainBatch
- Alternatives: Edit sequestered acceptance/batch_explainer_test.go to modify Solution instead of EOF; ignore non-contractHeads edits on origin/main
- Pros: Matches local worktree w.dirty semantics and passes TestD0814AC3 without touching sequestered acceptance files
- Cons: Concurrent committed edits outside contractHeads during approval prompt also require re-running zn approve
- Ref: none
