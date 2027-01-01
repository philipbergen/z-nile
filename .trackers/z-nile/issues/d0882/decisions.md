# decisions

## D1 | idea | 2027-01-01 | Cap extension mechanism and approval mode
- Trigger: choice
- Choice: One bounded N+1 verification round for fixed-only refutes + pre-Design-record ready rebase on mainRef, approval: pre-code
- Alternatives: Temporary .models.toml cap bump; weakening validateLatestRound; allowing unmerged edits to reset minRound
- Pros: Fixes all 4 incidents cleanly without weakening Design record: verification or allowing self-resetting rounds
- Cons: Requires one focused guard change and pre-code owner approval
- Ref: G1
