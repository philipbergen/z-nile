# Idea review 001

## Findings

- F1: The idea bundles two independent problems and solutions—bounded, ranked lesson lookup and an effectiveness statistics report—that do not depend on each other, so the combined solution is not the smallest for either problem.
- F2: Solution 1 does not define what deterministic signal measures "relevance to the ticket's problem and design" or how "always-read core lessons" are identified (while Non-goal 2 forbids changing existing lesson metadata), so a reader cannot verify whether a lookup result satisfies it.
- F3: Solution 2 does not specify where "recorded catch citations" come from or what thresholds define "high-save" and "recurring-defect", leaving the scoring and flagging claims unfalsifiable.
- F4: Flagging high-save lessons as static-lint candidates in Solution 2 adds scope not asked for by Problem 2, which only states the lack of an effectiveness score distinguishing useful lessons from unused or ineffective ones.

## Verdict

revise
