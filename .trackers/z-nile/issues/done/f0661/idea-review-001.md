# Idea review 001

## Findings

- F1: Solution bullet 5 requires changes in "both the Luau engine and the Go command line," but no Luau engine exists in `z-nile/` (only the Go implementation remains), making that requirement untrue against the repository and larger than needed.
- F2: Solution bullets 1 and 4 leave two resolution cases unfalsifiable because they do not define the deterministic outcome when model lookup runs without a ticket or raft identifier (e.g., `--risk` or a bare alias) or which non-author entry is selected when `(activity ordinal + ticket number) modulo list length` lands on the author's model during a review.
- F3: None of the three Non-goals are real fences—each restates or directly negates a Solution bullet (determinism from bullet 2, plain-string/single-entry parity from bullet 3, and review author-avoidance from bullet 4) instead of ruling out adjacent scope such as rotating fallback chains, adding weight/seed syntax, or changing checked-in `.models.toml` defaults to lists.

## Verdict

revise
