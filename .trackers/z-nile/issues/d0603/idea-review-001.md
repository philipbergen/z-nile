# Idea review 001

## Findings

- F1: "No lesson records how this escape got past design and review" never says what "this escape" was. No Problem sentence states the incident (the title suggests a test killed the login session), so a reader cannot judge this sentence true or false, or tell whether the Solution would have prevented it.
- F2: "The runner denies signals to processes outside the run and refuses to start when it cannot enforce that" may be much larger than intended. AGENTS.md says Linux spec runs are unjailed, so unless Linux has another way to enforce this, the runner would stop running specs there. The idea neither accepts that loss nor fences Linux out.
- F3: "The findings of the separate investigation are added to this ticket" solves no listed Problem and leaves the ticket's scope and completion open to whatever that investigation finds. It also blurs the third non-goal, which puts the investigation outside this idea.
- F4: "Does not re-review the unrelated code in the R0286 worktree" is not a clear fence. Nothing else in the idea says what R0286 has to do with the problem, or which of its code counts as "unrelated" and which (such as its test, checker or kill sites) is in scope.

## Verdict

revise
