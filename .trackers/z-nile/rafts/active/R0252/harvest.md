# Harvest: R0252

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: acceptance spec only moved origin/main and did not exercise a post-stage non-approval tree edit through done (see zz-test/pin-fail-safes-where-they-act)
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: fixture check.sh only tested passing AC1, leaving done --stage check.sh execution unpinned
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: workread derived member dirs from origin/main byId while cmd.done used local orderedMembers, diverging on branch-only emergent members
- final-review-001 F4 (erred zz-execute): one-off: mutants.md combined two mutants per row and cited the wrong case for Rule 5
- final-review-001 F5 (erred z-design, upstream zz-review): one-off: trail.isDoc exclusion list omitted staged.md (see zz-rules/exhaustive-lists-name-new-things)
- final-review-001 F6 (erred zz-execute, upstream z-design): one-off: done --stage accepted detached HEAD and did not revert the local stage commit on push failure
- final-review-002 F1 (erred zz-execute): one-off: R0252.md and two spec comments still named the pre-batch helper and old push-failure removal after the post-tripwire refactor
- final-review-002 F2 (erred zz-execute): one-off: mutants.md row 5 still referenced removed byId parameter and omitted separate rows for the batch-read and active-only candidate rules
