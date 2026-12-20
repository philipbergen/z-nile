# Idea review 001

## Findings

- F1: Problem 2 says "the captured rule" makes a recommendation optional but never names or quotes that rule or its location, so a reader cannot find the claimed contradiction with c0528 true or false.
- F2: "A go test fails if the choice-prompt rule or its references are missing or altered" does not say which files must carry a reference or what counts as altered, so a test checking one string in one file and a test pinning every skill's prose would both satisfy it. Name the canonical location and the required referrers, and limit the assertion to their presence unless exact wording is itself required.
- F3: Non-goal 2 excludes z-approve's walkthrough only "where that walkthrough already explains in plain English", so the implementer decides case by case whether it is in scope. It is not a fence until it says either that z-approve's walkthrough is unchanged or which of its prompts must change.

## Verdict

revise
