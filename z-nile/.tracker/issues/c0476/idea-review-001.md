# Idea review 001

## Findings

- F1: Problem 1 and Solution 1 rely on a false line-count threshold: `AGENTS.md` is currently 38 lines (and `CLAUDE.md` is 1 line), not over 90 lines, so the premise is false and the "fewer than ninety lines" check is already satisfied before any change.
- F2: Problem 2 misstates `z-nile/templates/prompt.md` (dynamic issue content `{{ISSUES}}` is already placed after the static rules; only raft metadata such as `{{RAFT_ID}}` and `{{PROJECT}}` precedes them), and Solution 2 ("derives its project identity from repository configuration") conflicts with Non-goal 2 ("No tracker CLI commands ... are changed") if a new template variable must be wired in `z-nile/engine/main.luau`.
- F3: Multiple claims are not objectively true or false: "verification of comprehension persistence" is undefined, and "five-minute adoption guide" is a subjective duration rather than a verifiable set of required contents.
- F4: The solution is not the smallest change for a single problem: it bundles four independent workstreams (`AGENTS.md`, `prompt.md`, three skill files, and repository docs) into one idea and hardcodes arbitrary length quotas ("four-line", "six-row", "three-line") into the Problem and Solution.
- F5: Non-goal 1 ("No game code, shared library code, or place files are modified") is not a real fence because nothing in a z-nile documentation and prompt-template change would plausibly touch game or place code.

## Verdict

revise
