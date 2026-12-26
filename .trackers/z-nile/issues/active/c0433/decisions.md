# decisions

## D1 | implementation | 2026-12-26 | Minimal fixture adaptation for AC4 and AC5 in acceptance/c0433_test.go
- Trigger: guess
- Choice: Add .gitignore (.cache/) and tributaries.toml (stewardship) to seedFixtureRepo, and point zn spend --phase prep at backlog fixture c0011 while keeping provenance, audit, and commit on active c0010.
- Alternatives: Return c0433 to design rework to amend acceptance/c0433_test.go; or weaken zn land/audit/spend production guards.
- Pros: Preserves all production guards and all AC4/AC5 assertions; avoids an extra design/ready cycle; audited explicitly via Acceptance audit.
- Cons: Modifies a sequestered acceptance file and requires owner post-code re-approval.
- Ref: G5

## D2 | implementation | 2026-12-26 | Keep guardutil.SettingsOf pure and normalize empty 13th spend TSV column
- Trigger: choice
- Choice: Keep guardutil.SettingsOf pure and apply active profile at edge callers; normalize empty 13th column in spend TSV merges and reuse spendutil.AppendTSV from deliveryutil/recording.go.
- Alternatives: Read ZN_WORK_PROFILE inside guardutil.SettingsOf; or maintain separate append logic and keep 12-col vs 13-col rows distinct on dedup.
- Pros: Preserves pure-core/thin-edge separation per zz-arch and prevents duplicate spend rows when legacy 12-col and empty-profile 13-col rows merge.
- Cons: Slightly more call-site wiring at edge callers (dispatch, work).
- Ref: none
