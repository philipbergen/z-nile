# decisions

## D1 | design | 2026-12-25 | Reconcile c0455 lesson staging with not-worth-doing lessons
- Trigger: guess
- Choice: Exempt tags: [not-worth-doing] from c0455 staging count check; ordinary mistakes keep c0455 rules.
- Alternatives: Weaken c0455 for all lessons | Skip writing files for not-worth-doing findings
- Pros: Preserves both c0394's captured scope and c0455's inbox cap without reopening legacy-lessons.txt.
- Cons: Adds one explicit tag exception in internal/cmd/lessons/lessons.go.
- Ref: G1

## D2 | design | 2026-12-25 | Modernize design onto Go codebase and replace obsolete Luau specs
- Trigger: choice
- Choice: Target z-nile/go/ with internal/added, LayerBelow/TopLayer, and Go acceptance tests (*_test.go).
- Alternatives: Leave stale Luau engine references | Keep legacy .spec.luau acceptance specs
- Pros: Matches post-c0524 Go codebase and c0720 Go acceptance rule; zero retired Luau dependencies.
- Cons: Invalidates prior 2026-11-16/2026-12-15 design approval and requires fresh review.
- Ref: none

## D3 | implementation | 2026-12-26 | Minimal fixture adaptations to acceptance/c0394_test.go
- Trigger: guess
- Choice: Apply minimal fixture-only fixes (fence.sh/gitpath.sh, git identity/.gitignore, ZN_LESSONS_HARVEST=run, pull before push, trace.md write, c0020 backlog status/idea-review, explainerHTML SVG/choice/pros/cons, AC11 push, AC12 f0100 typo, AC8 round numbering) keeping all assertions and AC invariants.
- Alternatives: Weaken production guards (rejected) | Leave AC2-AC9/AC11/AC12 blocked (rejected)
- Pros: Exercises real publishing, staging, explainer, approve, reject, and multi-landing flows end-to-end without weakening any guard.
- Cons: Requires final reviewer Acceptance audit: line on acceptance/c0394_test.go.
- Ref: G5, G6, G7, G8
