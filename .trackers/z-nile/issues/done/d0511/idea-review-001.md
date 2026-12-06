# Idea review 001

## Findings

- F1: The Non-goals bullet is not a real scope fence: static path linting cannot change how bash string-length tests behave at runtime, and continuing to validate file-existence test operators is already required by only exempting `-n` and `-z`.

## Verdict

revise
