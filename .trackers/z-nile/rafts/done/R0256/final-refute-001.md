# Refute 001: R0256 (final mode)

- F1: fixed d0ac4e618: the empty-walk case asserts `layersAtMain(dir)` returns an empty list (not nil), and the case first checks that the fixture's HEAD holds `.models.toml`, so the empty walk can only be the missing origin/main; consequences: the assertion now fixes the contract to the empty list. Checked by running `tests/tooling/work-can.spec.luau` (29 passed).
- F2: fixed d0ac4e618: the case removes `.cache/c0540-work-can-main` at its end; consequences: none, the case still starts by removing the directory. Checked by the same spec run.
