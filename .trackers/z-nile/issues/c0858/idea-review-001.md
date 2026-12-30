# Idea review 001

## Findings

- F1: `## Problem` neither quotes a user ask nor cites two incidents — not a ticket: a first incident is a lesson (zz-rules, Findings).
- F2: `## Solution` bullet 1 is not falsifiable: "drop substantially" gives no measurable threshold for wall time, syscall rate, or peak RSS, and it introduces "approval refresh logic" which is not mentioned in `## Problem`.
- F3: `## Solution` bullet 2 is not falsifiable: "avoid unnecessary polling" does not specify the observable behavior when the explainer prerequisite is missing (such as failing fast, backing off, or skipping git spawns).
- F4: The solution is not the smallest that solves the problem: it bundles redundant full-tracker scans, concurrent board-refresh stacking on overlapping syncs, and `approve --wait` explainer-prerequisite handling into one ticket rather than splitting unrelated fixes.

## Verdict

revise
