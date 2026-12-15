# Idea review 001

## Findings

- F1: The non-goal "does not write any Luau code or Luau tooling specs" contradicts the Solution, because z-nile's tooling (including its reports and specs) is strict Luau on Lune. As written, the change to the metrics report cannot be built or tested inside this fence.
- F2: "Resets the run of its category" is not decidable, because one ticket belongs to a whole-ticket category and can also carry risk, design, raft and build guesses. The idea does not say whether a rework on the ticket resets only its easy/normal/risky run or also its guess categories, or whether a change ruling on one guess resets the ticket's run.
- F3: "Two checkouts with the same recorded rulings print identical numbers" can be false by the idea's own rules, because a rework also resets a run and is not stated to be an owner ruling. Two checkouts with equal rulings and different rework records would print different numbers. The idea also does not fix the order of rulings that share a date or timestamp, and that order changes a consecutive count.
- F4: The solution is larger than the problem. The problem is only that the current run per category is not shown. Longest run, last-reset date and especially the "ready for lighter-touch review" mark at an unexplained threshold of 10 are additions, and the mark introduces a trust policy that the problem gives no basis for.

## Verdict

revise
