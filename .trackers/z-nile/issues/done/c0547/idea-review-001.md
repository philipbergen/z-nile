# Idea review 001

## Findings

- F1: `skills` is not read-only—without `--check`, `./zn skills` creates symlinks under `.claude/skills/` and writes `.agents/skills.json`—so calling all ten commands "read-only" in the Problem and Non-goals is false and leaves ambiguous whether the Go binary must implement `skills`'s write mode or only `skills --check`.
- F2: The Solution's criterion ("so that every parity check comparing the Go binary against the existing CLI passes") is not independently falsifiable because it neither points to an existing parity suite nor states what observable parity requires (e.g., matching stdout, stderr, exit codes, and filesystem effects across each command's flags and error paths).

## Verdict

revise
