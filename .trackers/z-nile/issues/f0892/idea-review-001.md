# Idea review 001

## Findings

- F1: `## Problem` neither quotes a user ask nor cites two incidents—for a z-nile issue not created from a finding, this is not a ticket: a first incident is a lesson (zz-rules, Findings).
- F2: Strict FIFO arrival order in Solution bullet 3 is not the smallest solution to the stated problem (CPU spikes and shutdown timeout flakes from unbounded concurrent runs); bounding active slots solves the overload without the extra cross-process queue and stale-waiter complexity.
- F3: Solution bullet 1 leaves the default ambiguous ("defaults to 1 or 2") and "heavy local verification" undefined, making it harder for a reader to verify as strictly true or false.

## Verdict

revise
