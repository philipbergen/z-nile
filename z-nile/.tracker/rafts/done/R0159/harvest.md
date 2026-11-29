# Harvest: R0159

- note restack of the unfinished layer took its `c0458: ` tip commit for the finish commit and would have replayed only it onto main; aborted, worked around with an `R0159: ` tip (erred zz-execute): zz-execute/rebase-an-unfinished-layer-onto-main
- final-review-001 F1 (erred zz-execute, upstream z-design): zz-execute/run-the-selected-slow-tier-before-the-review, z-design/guards-name-slow-tier-specs
- final-review-001 F2 (erred zz-execute, upstream z-design): z-design/confirm-overrides-with-a-suite-run
- final-review-001 F3 (erred none): one-off: origin/main took a tracker-only commit while the review ran; the layer was restacked and the trace repointed
- final-review-001 F4 (erred zz-execute, upstream z-design): z-design/one-reader-for-equal-views
- final-review-001 F5 (erred zz-execute, upstream z-design): z-design/restated-rules-move-together
- final-review-001 F6 (erred z-design, upstream zz-review): z-design/restated-rules-move-together
- final-review-001 F7 (erred z-design, upstream zz-review): z-design/spec-design-correspondence
- final-review-001 F8 (erred z-design, upstream zz-review): z-design/old-stops-join-the-new-one
- final-review-001 F9 (erred zz-execute): one-off: a deviation's own rule (the retired-table skip) was pinned only by a leftover fixture; it now has its case in models-activities.spec
- final-review-001 F10 (erred z-design): z-design/restated-rules-move-together
- final-review-001 F11 (erred z-design): one-off: the rollback promised a separate commit that `./zn finish` squashes; the three hunks are recorded under the raft's Addressed during execution
- final-review-002 F1 (erred none): one-off: origin/main took a tracker-only commit (c0466's prep) while round 2 ran; restacked and the trace repointed again
- final-review-002 F2 (erred zz-execute): zz-execute/a-pure-case-does-not-prove-the-command
- final-review-002 F3 (erred zz-test): zz-test/a-test-must-fail-with-the-feature-deleted
- final-review-002 F4 (erred zz-review): zz-review/a-removed-case-hands-on-its-other-pins
- final-review-003 F1 (erred zz-test, upstream zz-review): zz-review/a-new-case-names-the-fixture-that-can-take-it
- note the round-2 mutant script edited the layer's worktree with no trap restoring the file (a reviewer's candidate lesson) (erred zz-execute): zz-execute/mutants-never-edit-the-layer-unguarded
