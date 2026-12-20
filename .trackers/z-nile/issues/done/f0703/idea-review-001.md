# Idea review 001

## Findings

- F1: The five shared tiers (`past`, `current`, `blocking`, `blocked`, `future`) are not mutually exclusive (e.g. an active ticket can also be blocking, and a blocked ticket can block downstream work), so without a precedence rule a reader cannot verify whether a ticket is placed in the right tier.
- F2: Both the Problem and Solution mandate "a graph layout engine" rather than the smallest layout needed for fixed-width columns and shared tiers, and "same-level" and "compact" are undefined, making the first Solution sentence hard to evaluate as true or false.

## Verdict

revise
