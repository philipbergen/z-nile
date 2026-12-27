# decisions

## D1 | design | 2026-12-25 | Rule store and authority boundary
- Trigger: guess
- Choice: Per-project <root>/approval-rules.toml in trackerstate.configNames, read only from origin/main, updated only via human-terminal approve --rule-*
- Alternatives: Repo-wide z-nile/approval-rules.toml; or statebus orphan ref
- Pros: Per-project scoping like tributaries.toml/outcomes.md; broker/tripwire/prep automatically refuse agent edits; readable in PR/git history
- Cons: Requires adding ValidateApprovalRules hook in publish/guard.go and a configNames entry
- Ref: G2

## D2 | design | 2026-12-25 | History-only proposal threshold
- Trigger: guess
- Choice: 5+ distinct human-approved tickets with 0 rework.md rejections, grouped by (type, risk, tributary, approval_mode)
- Alternatives: 3-ticket threshold; or include outcomes.md
- Pros: Consistent with outcomes.MinSample=5; honors capture strictly (owner approve/reject history only); refuses risky and rejected/revoked rules
- Cons: Smaller projects take longer to hit 5 clean approvals before seeing proposals
- Ref: G3

## D3 | design | 2026-12-25 | CLI-first digest surface
- Trigger: guess
- Choice: Extend ./zn approve walkthrough and add --rules/--rule-*/--digest without editing z-nile/app/
- Alternatives: Also modify god.outbox-approve in z-nile/app/live.js
- Pros: Minimal blast radius right after f0482 landed; reuses existing batch approval and queue/ruling/apply protocol
- Cons: Web app digest grouping would be a separate follow-up ticket
- Ref: G4

## D4 | design | 2026-12-25 | Offline failed-check detection
- Trigger: guess
- Choice: Read dispatch attempts.tsv and issue results.txt; fail closed on parse errors
- Alternatives: Execute check.sh live inside approve --queue
- Pros: Keeps approve --queue fast and offline per taste.md
- Cons: An unrecorded local check failure outside dispatch/results.txt is not seen until checks run
- Ref: G5
