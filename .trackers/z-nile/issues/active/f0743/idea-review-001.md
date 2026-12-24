# Idea review 001

## Findings

- F1: The non-goal "It does not change what any tracker command does" conflicts with the Solution, which makes `done` and `sync` refresh the user-level skills after they run. As written, the fence is either false or means nothing. Either narrow it to say that `done` and `sync` only gain the post-run skill refresh and their tracker behavior is unchanged, or drop the fence.

## Verdict

revise
