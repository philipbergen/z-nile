# Harvest

- final-review-001 F1 (erred zz-execute, upstream zz-review): one-off: `originLayerWork` left `item.Root` empty breaking `final-review-NNN.md` discovery on unsynced checkouts
- final-review-001 F2 (erred zz-execute, upstream zz-review): one-off: `approveOriginLayer`/`approveOriginLayerBatch` retries and `w.record()` lacked `initialBaseSHA` / `headBefore` guards for unhashed `*_test.go` edits
- final-review-001 F3 (erred zz-arch, upstream zz-review): one-off: remaining approval/landing guard call sites swallowed `OpenTracker`/`Members`/`CollectAcceptanceSummary` errors instead of failing closed
- final-review-001 F4 (erred z-design, upstream zz-review): one-off: `standingOfMode` overwrote `Approval = "bad"` and `Changed` instead of preserving `"bad"` and merging `PostApprovalEdits`
