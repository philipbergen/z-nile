# Idea review 001

## Findings

- F1: The Problem's clause "past diffs and shipped defects cannot serve as regression cases" is asserted with no reason or observation behind it, so a reader cannot find it true or false ("cannot" could mean they are unavailable, contaminated, unlabeled or merely unused), and it is the premise that justifies authoring new cases.
- F2: The Solution is not shown to be the smallest. Injection-resistance, the per-model breakdown and the lock on the grader each add scope, but the Problem names only the lack of a repeatable pass/fail measure and never mentions prompt injection or grader drift.
- F3: The Problem asks for a "pass/fail measure", but the Solution reports three rates and fails only on an unrecorded change to a locked case or the grader. No rate has a threshold or baseline, so a skill change that drops the catch rate to zero would still pass.
- F4: "For a skill" does not cover all of what the Problem names. Prompts, lessons, review rubrics and model choices are listed, and nothing says how a lesson or a model choice that belongs to no single skill gets evaluated.
- F5: The non-goal "change any tracked file outside its own evals or merge anything" is not a usable fence as written. "Its own evals" has no defined path, and building the runner and landing this ticket would themselves seem to need changes outside the evals and a merge. It should say whether it restricts the evaluation at run time or the ticket's delivery.

## Verdict

revise
