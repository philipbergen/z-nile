# Idea review 001

## Findings

- F1: "The owner's 'this wastes a lot of space' is true of most of each row" can't be judged true or false as written. The checkable claim is that each row spans the full width but shows only an id, title, stage chip and worker line.
- F2: "Each row uses its width for details, such as..." can't be falsified, because "such as" names no required set and a row with one extra detail would pass. The list needs to say which details are required.
- F3: "Unblocks the most work" is undefined: it could count direct dependents or all downstream tickets, and could include or exclude other tributaries. Two different orderings could both claim to satisfy it.
- F4: The chain and the ordering can conflict. A chain follows dependency order, but the Solution also ranks by unblock count and forces every on-its-way ticket below every actionable one, even when an actionable ticket depends on an on-its-way one. The idea doesn't say which rule wins, or whether "below every ticket that needs action" means within each tributary or across the whole view.
- F5: No Problem sentence says that dependencies are missing or hard to see in the Approvals view, so nothing there justifies drawing chains with dependency lines. The owner's reminder supports the requirement, but the problem it solves needs stating.

## Verdict

revise
