# Idea review 001

## Findings

- F1: The idea bundles two independent features—a cross-corpus proposal generator and per-category approval-streak metrics—that solve separate problems with no shared dependency, so the solution is not the smallest that solves either problem.
- F2: Solution 2 adds outputs not motivated by the Problem ("hard failures suitable as evaluation cases" and "repeated manual friction as draft issues"), expanding scope beyond the smallest solution to the stated problem.
- F3: Several Solution terms are too vague for a reader to test as true or false: "recent" has no defined window, and "hard failures suitable as evaluation cases", "taste capture", and "repeated manual friction" lack concrete criteria.
- F4: The first non-goal ("never modifies tracked files") repeats Solution 1's "read-only ... without editing tracked files" rather than setting a new fence; only the auto-PR clause adds a real boundary, leaving adjacent scope (such as scheduled/automatic execution vs. on-demand runs) unfenced.

## Verdict

revise
