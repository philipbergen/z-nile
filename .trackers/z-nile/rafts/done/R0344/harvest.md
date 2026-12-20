# Harvest: R0344

- final-review-001 F1 (erred z-design, upstream zz-review): one-off: `approveOriginLayer` design passed raw `guesses.md` to `query.BuildContract` without calling `query.ParseGuesses` like `query.CollectContract` does; fixed by validating before hashing and adding unit test coverage.
