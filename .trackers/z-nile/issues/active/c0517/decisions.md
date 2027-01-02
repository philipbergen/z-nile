# decisions

## D1 | design | 2026-12-31 | TSV output format, sort order, and committed-HEAD source
- Trigger: guess
- Choice: Tab-separated table (lesson_id, catch_citations, post_lesson_defects, status) sorted by status priority (ineffective, graduate-candidate, active, unused), then defects desc, citations desc, lesson_id asc, reading committed HEAD via gitx.SessionReader and batched git log.
- Alternatives: JSON output, alphabetical-only sort, or reading working-tree files on disk
- Pros: Deterministic and easy for both humans and scripts to parse; surfaces ineffective lessons first; strictly honors the non-goal of ignoring uncommitted working-tree state; completes in ~2s via single SessionReader walk and batched git log
- Cons: Does not reflect uncommitted local edits until committed
- Ref: G2

## D2 | design | 2026-12-31 | Place stats logic inside internal/cmd/lessons instead of a new package
- Trigger: choice
- Choice: Implement pure effectiveness scoring and committed-HEAD loading in z-nile/go/internal/cmd/lessons/stats.go alongside lessons.go and relevance.go.
- Alternatives: Create a separate z-nile/go/internal/lessonstats package and export or duplicate Lesson/Sources/PathMatches/Day helpers
- Pros: Directly reuses Parse, Sources, distinctItemsOf, PathMatches, Day, and GraduateItems with zero duplicate parsers or circular imports
- Cons: Adds one file (~230 lines) to internal/cmd/lessons
- Ref: none

## D3 | implementation | 2027-01-01 | Fix projects.toml fixture syntax in acceptance/stats_test.go
- Trigger: guess
- Choice: Changed initFixtureRepo in acceptance/stats_test.go from [projects.z-nile] to [[project]] with name and root
- Alternatives: Block and escalate to owner; weaken projects.AtEnv to accept single-bracket tables
- Pros: Unblocks real zn execution against the sequestered acceptance tests without changing any assertion, invariant, or production parser rule
- Cons: Modifies one fixture setup line under acceptance/ requiring a final-review Acceptance audit line
- Ref: G3
