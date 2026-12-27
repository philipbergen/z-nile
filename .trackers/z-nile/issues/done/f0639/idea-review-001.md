# Idea review 001

## Findings

- F1: Solution 2 shows only a count, a type and at most one flagged item, so one action could approve tickets the owner never saw, which non-goal 1 forbids. The idea must say whether "seen" requires listing every covered ticket, and what happens when two or more tickets are notable (e.g. any further notable ticket leaves the digest).
- F2: "Low-risk" and "high-risk" decide which tickets can be batch-approved, but nothing says who or what classifies a ticket, especially before any decisions have been recorded. A reader cannot find Solution 1 or 3 true or false without that rule, including the default for an unclassified ticket (presumably its own request).
- F3: Problem 4's "keep getting the same handling" names no observable failure, and Solution 4 names no consumer of the lessons. If the lessons change which tickets enter a digest, say so and reconcile that with non-goal 4. If they change nothing, Solution 4 is not needed for the smallest solution to Problems 1 and 2, and whether to split it out is the owner's scope call.

## Verdict

revise
