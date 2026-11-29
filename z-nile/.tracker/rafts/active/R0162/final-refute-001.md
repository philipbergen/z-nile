# Refute 001: R0162 (answers to final-review-001)

- F1: fixed 368f920e3: strengthened tests in `tests/tooling/idea.spec.luau` to assert that non-SUCCESS agy results carrying a response string return empty string, multi-line agy streams with init/step_update/result return only result.response, and non-result events carrying result return empty string; consequences: none, verified via `./zn check d0478` (1/1 ACs PASS) and `z-nile/check.sh --affected` (91 passed).
