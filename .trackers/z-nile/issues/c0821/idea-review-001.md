# Idea review 001

## Findings

- F1: Both Problem and Solution call `Blocked -> Blocking -> Running -> Most Recent -> Done` a "4-band order", but it lists 5 bands.
- F2: The Solution accepts both the old and new orders rather than updating the test to the new 6-band order; the Problem gives no reason why the old order must remain valid, so accepting both weakens the test and is not the smallest fix.

## Verdict

revise
