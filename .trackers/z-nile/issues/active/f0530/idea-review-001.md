# Idea review 001

## Findings

- F1: Problem 3 ("Agents re-propose approaches the owner has already rejected") names no ticket, design or review where this happened, so a reader has nothing to check it against. Cite at least one instance.
- F2: Solution 1's "a premise of the ask that may be missing or wrong" can't be found false, because "may be" lets any sentence pass. It also doesn't say what the note contains when the agent finds no doubtful premise. Require either a named premise with its evidence or an explicit "none found".
- F3: Solution 2 solves no stated Problem. Problem 1 is about questioning a premise of the ask, while naming a simpler design alternative is a separate behavior. Add the problem it solves or drop the bullet.
- F4: Solution 3 isn't the smallest solution, and "each have an optional … section" is ambiguous: a reader can't tell whether a doc without the heading passes. Allowing the section to be added when the first rejection is recorded solves Problem 2 without putting empty sections in seven docs.
- F5: Solutions 4 and 5 don't say which Avoid sections bind a given design. A section in one issue won't be read by a later issue's design unless a lookup scope is stated, and z-nile has no design doc in the list. As written, a rejection recorded on one z-nile ticket needn't stop the next ticket from re-proposing it, which is the failure in Problem 3.

## Verdict

revise
