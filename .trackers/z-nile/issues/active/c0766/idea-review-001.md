# Idea review 001

## Findings

- F1: Neither Problem nor Solution identifies which approval contract tests or what non-contract behaviors are in scope, leaving "more behavior than the approval contract itself" and "required approval inputs, outputs, and error conditions" too vague for a reader to unambiguously judge true or false.
- F2: The non-goal forbidding changes to non-approval test suites prevents relocating removed assertions, which risks silently dropping coverage for any non-contract behavior not already tested elsewhere.

## Verdict

revise
