# Idea review 001

## Findings

- F1: The Solution is larger than the smallest fix for the Problem—it bundles automated defect analysis and candidate-check proposal with the replay harness, whereas systematically replaying past defects only requires evaluating supplied candidate checks against pre-fix commits and `main`.
- F2: The Solution is not concretely falsifiable as written—"a backtest workflow" and "proposes candidate general checks" leave the interface and what qualifies a check as "cheap", "general", or "effective" undefined.
- F3: The Non-goal is not a real fence—not merging directly to `main` without a PR is already a repository-wide invariant rather than a scope boundary specific to this feature.

## Verdict

revise
