# Harvest: R0250

- final-review-001 F1 (erred zz-execute): one-off: the mutant list was written from the Design's op rules and left out three formatting rules and one rule the build added; cases, rows and the recorded deviation now cover them
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: a fourth session variable was cleared in one test rig and not the other
- note final-review-001 F2 repeats a lesson: a rig inherited a marker the host sets (erred zz-test): zz-test/specs-set-host-markers-explicitly
- final-review-001 F3 (erred zz-execute): one-off: new allow entries were inserted between a comment and the line it described
- final-review-001 F4 (erred z-design): one-off: the Design listed a `Model` input that no formatting rule uses
- final-review-001 F5 (erred z-design): one-off: the Design's status rule did not read the host's pending-approval field
- final-review-002 F1 (erred zz-execute): one-off: the pending-approval cases all had steps left to count, so one mutant of the new condition survived
