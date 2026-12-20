# Idea review 001

## Findings

- F1: Solution bullet 1 is not cleanly verifiable as true or false because "at most one page per skill" has no concrete unit (lines, words, or tokens) and "selected skills" is unbounded.
- F2: Solution bullet 3 is not the smallest solution to the problem: changing skill validation to accept separate "companion examples" introduces a new file format and validator change that the Problem does not ask for and that is unnecessary to test replacing inline prose with inline examples.
- F3: Non-goal 2 ("Examples that lower evaluation pass rate or increase token cost without a measurable improvement are not kept.") is not a real fence; it merely restates the keep/revert criterion already in Solution bullet 2.

## Verdict

revise
