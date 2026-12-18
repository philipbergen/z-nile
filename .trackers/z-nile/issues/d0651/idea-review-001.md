# Idea review 001

## Findings

- F1: Solution 3 only covers `ZN_REAL_GIT` (and says "system `git` binary" rather than Non-goal 2's "non-wrapper binary on `PATH`"), leaving `ZN_REAL_GH` uncovered in a nested dispatch even though Problem 1 and Solution 1 cover both—leaving `ZN_REAL_GH` unset would satisfy all three Solution sentences while breaking `gh`.
- F2: Non-goal 1 ("will not change its normal command guarding or alias handling...") is a no-regression invariant rather than a real scope fence ruling out an adjacent change.

## Verdict

revise
