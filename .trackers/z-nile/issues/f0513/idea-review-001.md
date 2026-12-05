# Idea review 001

## Findings

- F1: "Non-trivial clause" (Problem 2, Solution 2) and "verbatim ask clause" (Solution 3) are not objectively true or false without a concrete rule for splitting user text into clauses and deciding which are trivial, so readers and a deterministic checker cannot agree on what must fail closed when uncovered.
- F2: Requiring every bullet in Problem, Solution, and Non-goals to cite a verbatim user span (Solution 1) is broader than needed to prevent dropped user requirements and would reject legitimate Solution constraints or Non-goal fences that the user never stated verbatim.
- F3: Exact line-and-character span anchors (Solution 1) are heavier and more brittle than the smallest coverage mechanism, and "resolve verbatim" (Solution 2) is underspecified for pure line-and-character coordinates unless the anchor also carries quoted text to match against.

## Verdict

revise
