# Idea review 001

## Findings

- F1: Problem sentences 5 and 7 ("An optimization run can change…", "…can merge its result into main") describe hazards of the loop this idea would introduce, so they can't be found true or false of the repo today. They belong only as Solution constraints, or need to name an existing run that can do this.
- F2: Problem sentence 6 treats any rise in cost per run as a reason not to keep an edit, but Solution sentence 6 keeps an edit whose cost rises within "a stated margin". One of them is wrong, and the Solution doesn't say who states the margin or where.
- F3: "An iteration that touches any other path is discarded" has no clear referent. After "cases, holdout and grader", "other" reads as every path except the locked ones, which is the opposite of the apparent intent. It should say that an iteration touching any path outside the target skill is discarded.
- F4: The overfit test catches only a lower holdout pass rate. A run whose case pass rate rises while its holdout pass rate stays flat has overfit the cases and still gets its branch, so "nothing detects it" is not solved as stated. Either narrow the Problem to holdout regression or compare the holdout against the gain on the cases.
- F5: The token cost cap doesn't say whether it includes proposer tokens and the two end-of-run holdout evaluations. If either is excluded, "Nothing bounds the token cost of trying to improve a skill" stays true after the change.
- F6: "No editing of cases, holdout or grader" repeats the lock and path constraint already in the Solution, so as a non-goal it fences off nothing further. Drop it, or replace it with a real scope exclusion such as generating new eval cases.

## Verdict

revise
