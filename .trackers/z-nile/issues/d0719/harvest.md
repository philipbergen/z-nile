# Harvest: d0719

- design-review-001 F1 (erred z-design): one-off: returning-false stub in E5 exited at AC3 Case 1 and masked missing sequestered edits in Cases 3 and 4
- design-review-001 F2 (erred z-design): one-off: `rev-list --parents` outputs resolved 40-hex OIDs while `gitguard.go` passed symbolic `sha+"^"`
- design-review-001 F3 (erred z-design): one-off: over-fitted `IsValidStagedPrep` parent check to `123ba273fe` (`ready`/`prepared-*`) instead of matching `stagegate.Gate.Prep()`'s non-closed backlog rule
- design-review-001 F4 (erred z-design): one-off: `IsValidStagedRaft` design missed asymmetric `raft:` direction, untouched `check.sh` existence, and non-empty 4-column `provenance.md` row count
- design-review-001 F5 (erred z-design): one-off: `legitFastForwardPastPause` used `isAncestor` instead of `--first-parent` and AC3 lacked an unverified-`after` negative case
