# Idea review 001

## Findings

- F1: Problem 1, Solution 2, and Non-goal 3 assume lessons declare "covered paths" / path metadata, but [lessons.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-znile-upgrades/z-nile/engine/lessons.luau#L76-L77) only permits `title`, `when`, `tags`, `check`, `from`, `cause`, and `recurs` in lesson frontmatter. Without naming a prerequisite that introduces path metadata or defining how lessons with no declared paths are treated, "match the lesson's covered paths" cannot be verified as true or false and Non-goal 3 fences a format that does not exist.
- F2: Solution 2's criteria "created after the lesson's first commit" and "fixed or touched modules" are not testable as written: defect tickets store a date-only `created:` field rather than a commit timestamp (leaving same-day or git-history comparison ambiguous), and `fixes:` holds issue IDs rather than module paths while `### Touched modules` is an optional prose section rather than a guaranteed schema field.
- F3: Non-goal 2 ("The statistics command will not rely on vector databases or external services") is not a real fence for a local Luau/Lune CLI with no vector databases or external services; it rules out something nobody would plausibly build instead of nearby scope (such as changing or removing `--graduate`, or scanning uncommitted working-tree state).

## Verdict

revise
