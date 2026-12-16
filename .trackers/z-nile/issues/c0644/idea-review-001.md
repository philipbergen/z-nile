# Idea review 001

## Findings

- F1: The Problem "Changes to the promoted golden test files can land without being named on an Overrides line" is not solved by the Solution. "Any commit that changes the promoted golden files names each of them on the chore's Overrides line" adds no check that refuses an unnamed change, so the Problem sentence would still be true after the chore lands. The smallest fix is to drop that Problem sentence and keep Overrides naming as a constraint on this chore. If closing the hole is intended, the Solution needs the enforcing check and a case that shows it refusing an unnamed change.

## Verdict

revise
