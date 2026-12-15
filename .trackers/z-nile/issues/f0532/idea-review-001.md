# Idea review 001

## Findings

- F1: Solution 1 says the four buckets sum to lead time, but Solution 3 says unavailable quota wait is never folded into another bucket. When the dispatch record is missing, that time must either land in the unclassified remainder (folding) or in no bucket (breaking the sum). The same conflict applies to unmeasured active time in Solution 4.
- F2: The buckets can overlap, for example when an agent works or waits on quota while a question is open to the owner. With no precedence rule, one interval counts twice, so the sum claim is false or depends on an unstated choice.
- F3: Solution 5 does not define the denominator or population for per-project and overall shares when only some tickets have quota data, so a reader cannot tell whether a printed share is right. "Largest measured bottleneck" can also name human wait merely because quota wait was unavailable.

## Verdict

revise
