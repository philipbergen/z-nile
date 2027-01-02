# Idea review 001

## Findings

- F1: Not a ticket: a first incident is a lesson (zz-rules, Findings) — `## Problem` neither quotes a user ask nor cites two incidents (applies unless this z-nile issue was created from a finding).
- F2: The solution is not the smallest that solves the problem: the third `## Solution` bullet ("When a caller opts in, a failed proof run is retried once to distinguish a transient flake from a repeatable failure") introduces opt-in flake retries that correspond to nothing in `## Problem`.
- F3: "Immediately" in the second `## Problem` and second `## Solution` bullets lacks a verifiable criterion (such as waking on OS-level lock release rather than waiting on a TTL/timeout), making it ambiguous whether a reader could judge it true or false.

## Verdict

revise
