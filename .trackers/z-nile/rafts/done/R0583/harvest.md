# Harvest: R0583

- questions.md Q1 (erred z-design, upstream zz-review): one-off: design raised ZN_LIVE_CALL_BUDGET to 20s in tests but missed that autostart.go hardcoded startBudget = 2s; resolved via W1 design amendment
- questions.md Q2 (erred z-design, upstream zz-review): one-off: design audit left TestOpenURLOutsideCallBudgetAndBounded part 1 at ZN_LIVE_CALL_BUDGET=0.2 around cold app startup inside AC2; resolved via W1 design amendment
