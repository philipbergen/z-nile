# decisions

## D1 | design | 2026-12-25 | Pure Go design and Go acceptance tests
- Trigger: choice
- Choice: Implement in pure Go packages (internal/lessonareas, internal/cmd/lessons/relevance.go, internal/cmd/metrics/lessons_sections.go) with Go acceptance tests (acceptance/relevant_lessons_test.go).
- Alternatives: Keep the pre-Go Luau modules (lessonareas.luau, rounds.luau, .spec.luau) or mix Luau and Go.
- Pros: Matches taste.md (Go for z-nile tooling), z-design step 4 (Go acceptance tests), and the finished c0524 Go cutover; reuses query.TouchedModules and query.WalkModelsRoundsAt.
- Cons: Supersedes the earlier pre-Go design text and G1/G3 wording referencing Luau modules.
- Ref: G1

## D2 | design | 2026-12-25 | Central lesson-areas.md table plus optional paths:
- Trigger: guess
- Choice: Keep one z-nile/lesson-areas.md mapping all 463 active tags, core tags, 3 c0458 review modes, and skill prefixes (including artillery), plus optional per-lesson paths: override.
- Alternatives: Edit all 409 lesson files to add explicit paths: frontmatter, or add a separate areas: frontmatter key.
- Pros: Avoids 409-file merge churn, preserves c0111/c0455/c0458 specs unchanged, and exposes IsCore/PathMatches/SelectWithAreas for c0516 and c0517.
- Cons: Adds one shared table file excluded from fixture copies via engine.LESSON_STATE and PATHSPECS.
- Ref: G2

## D3 | design | 2026-12-25 | Configured [rounds] max and grouped prompt-failure note
- Trigger: guess
- Choice: Evaluate design and final loops against configured [rounds] caps via query.WalkModelsRoundsAt and require both a ## Prompt failure bullet and a grouped c0136 harvest note.
- Alternatives: Hardcode 5 rounds as captured before the 2026-11-20 decision, or require only a prose bullet without harvest attribution.
- Pros: Honors the 2026-11-20 Decided line, keeps c0136 attribution strict, and ignores historical stream-review-* files.
- Cons: Requires both document bullet and harvest.md note when a loop reaches its configured max.
- Ref: G3

## D4 | design | 2026-12-25 | Place stale-sources stage outside gate_tracker_stages
- Trigger: choice
- Choice: Run lessons: stale sources as a parallel static stage in z-nile/check.sh guarded by [[ -f z-nile/lesson-areas.md ]], honoring ZN_LESSONS_HARVEST / settings.toml.
- Alternatives: Add --stale to proofcache.TrackerStages and gate_tracker_stages().
- Pros: Preserves TestProofCacheTrackerStages and TestTrackerStageRunners untouched and respects the owner's lessons_harvest = suspended switch.
- Cons: Receipt hits in proofcache do not re-run --stale independently of static stages.
- Ref: none
