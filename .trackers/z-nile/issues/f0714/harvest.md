# Harvest

- design-review-001 F1 (erred z-design): one-off: missed legacy omitted-`approval:` `done` promoted specs (`f0619`, `d0331`, `c0488`) while checking only `f0465` and `c0609`.
- design-review-001 F2 (erred z-design): one-off: added uncaptured Non-goals including preserving `claimTrailers`, which blocked interactive `auto` 0-approval landing, and omitted `guesses.md`.
- design-review-001 F3 (erred z-design): z-design/confirmations-bind-what-they-confirm
- design-review-001 F4 (erred z-design): z-design/confirmations-bind-what-they-confirm
- design-review-001 F5 (erred z-design): one-off: wired final-review `Approval:` raises as a hard refusal without recovery path, omitted `design-review` raises and `checkdesign.buildInput` `OriginApproval`, and did not strip code fences in `ApprovalDowngradeProblem`.
- design-review-001 F6 (erred z-design): one-off: placed `HasPostCodeApproval` in `internal/cmd/guardutil` instead of stdlib-only `trackerfmt`, omitted `provenance.md` in `trackerindex` reader, and omitted a fail-closed default branch in `EvalApprovalWaiting`.
- design-review-001 F7 (erred z-design): one-off: initial acceptance specs covered only a subset of each AC statement, allowing partial/stubbed implementations to pass.
- design-review-001 F8 (erred z-design): one-off: dry-run of promote-check, repo-fence.spec.luau, and check f0714 was omitted from Unknowns & experiments before round 1.
- design-review-002 F1 (erred z-design): one-off: `ac2` tested `status prepared` without claiming `preparing` first and `ac6` called `r.Commit` unconditionally on a clean legacy fixture.
- design-review-002 F2 (erred z-design): one-off: Round 1 refuted F7 prematurely before adding concrete assertions for `stagegate`, `idea`, `trackerindex` graph/worktree paths, `work` post-build, `approve --apply`/`both`/`f0512`, and `done` collapse/floor/recovery cases.
- design-review-002 F3 (erred z-design): one-off: Round 1 specified `Built` in `trackerindex` without stating the `layerRefsSig` commit-subject cache or updating `WorktreeApprovals`'s skip condition to include `ProvenanceText` and `wtBuilt`.
- design-review-002 F4 (erred z-design): one-off: `f0714.md` Design cited `G1`–`G5` while `guesses.md` numbered those four entries `G1`–`G4`.
- design-review-003 F1 (erred z-design): one-off: Round 2 spec additions omitted `f0010/idea-review-001.md`, valid `Gate.Raft()` base/`grouped:` setup, `DocExists: true` in `trackerindex` test, and `yes y |` + `PATH` in `ac5`'s `script` PTY call.
- design-review-003 F2 (erred z-design): one-off: Round 2 refuted F7/F3 before replacing vacuous `ForRaft`/hand-written `provPost` stubs and adding `idea`, `WorktreeApprovals`, stale-hash, single-member `look`, and multi-issue `done` cases.
