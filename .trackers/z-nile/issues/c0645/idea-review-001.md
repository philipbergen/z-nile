# Idea review 001

## Findings

- F1: Problem 1 is false as a general statement. In `.models.toml`, only `[roles.final-review]` pins `claude-fable-5-2`. `[activities.final-review]` resolves by risk and CLI: Sonnet, Opus or Fable on claude, and agy already gives `gemini-4-carbon-medium` for normal and `gemini-4-carbon-high` for risky. The problem should name the path that is wrong.
- F2: "Every final-review run uses gemini-4-carbon" can't be judged true or false as written. agy has two carbon ids (`-medium`, `-high`), easy currently resolves to `gemini-4-neon-medium`, and roles have `fallbacks` to other CLIs. The solution must say which id applies at each risk level and whether a fallback run counts as a violation.
- F3: The second non-goal is not a fence, because "unless a shared alias table forces a change" permits the likeliest overreach. Moving easy final-review to carbon by editing `[clis.agy.review].light` would also move idea-challenge and easy design and raft reviews. The smallest solution is a final-review-only mapping that leaves all shared aliases unchanged.
- F4: Problem 2 names no test or fixture that pins final-review to the old setup, so a reader can't check it. Some existing fixtures already assert agy risky final-review as `gemini-4-carbon-high` (`z-nile/go/internal/setup/models.go:503`). It should name the failing assertions or be dropped as a consequence of the solution.

## Verdict

revise
