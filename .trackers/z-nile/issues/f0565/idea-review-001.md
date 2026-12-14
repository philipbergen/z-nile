# Idea review 001

## Findings

- F1: Solution 3 is larger than the smallest solution to Problem 3: Problem 3 only cites truncation of problem, solution, and design text in non-waiting ticket detail views, whereas Solution 3 adds on-demand loading of visual explainers, guesses, reviews, rework notes, acceptance criteria, and provenance for any item with no corresponding problem statement.
- F2: Problem 1 names the "tickets and rafts views" while Solution 1 names the "designs and rafts views," leaving it ambiguous whether a reader verifying the claim should check a tickets view or a designs view.
- F3: The idea bundles five separable capabilities (replacing mockup data, adding the flow-bands view, removing detail truncation, rendering approval diffs, and adding authenticated raft write actions) instead of the smallest solution to a single problem.
- F4: Non-goal 1 ("does not allow editing repository source code files in the browser") is not a real fence because nothing in the problem or solution suggests a code editor; real fences would rule out adjacent tracker scope such as editing ticket markdown in the browser, recombining rafts, or retiring the static board.
- F5: Non-goal 2 ("does not bypass the single-reader engine boundary") states an internal architecture constraint rather than a scope fence on user-facing capability.

## Verdict

revise
