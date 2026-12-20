# Idea review 001

## Findings

- F1: Requiring a "temporary throwaway green run for normal and risky sequestered acceptance tests during preparation" is not the smallest solution and is underspecified: making a black-box acceptance test pass during design can require building a throwaway implementation of the ticket itself, rather than a narrower check.
- F2: "keeps acceptance tests minimal and black-box" is not cleanly falsifiable ("minimal" has no concrete threshold), and "moving helper, mutant, and edge-case tests into editable test suites" does not clarify whether it applies only to new designs or to existing tests, creating tension with the non-goal against rewriting existing rafts and tests.
- F3: "Real behavioral contract assertions" and "repository-safety guards" are not real non-goal fences, since no solution to this problem would plausibly propose weakening them.

## Verdict

revise
