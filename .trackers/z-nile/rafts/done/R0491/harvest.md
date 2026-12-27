# Harvest: R0491

- final-review-001 F1 (erred zz-execute): zz-execute/a-run-config-reaches-every-helper
- final-review-001 F2 (erred zz-execute): one-off: normalized empty evidence_ids to nil in Parse and replaced reflect.DeepEqual with slice-nil-tolerant RulesEqual
- final-review-001 F3 (erred zz-execute): one-off: added TestDigestApplyRaftConflictAndAutoLand covering raft conflict and RunDone auto-land on digestApply
- final-review-001 F4 (erred none): one-off: deduplicated inline unitOf discovery in walk.go and apply.go via buildUnitOf
