# decisions

## D1 | idea | 2026-12-27 | Scope f0818 to replay harness
- Trigger: choice
- Choice: Run caller-supplied check commands against pre-fix commits of done/d* defects and current main
- Alternatives: Bundle LLM check synthesis and nightly zn dream hook into f0818
- Pros: Deterministic, falsifiable, zero LLM cost during backtest; composable with dream or manual runs
- Cons: Candidate check synthesis and dream integration remain separate follow-up tickets
- Ref: none
