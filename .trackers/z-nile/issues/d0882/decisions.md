# decisions

## D1 | idea | 2027-01-01 | Cap extension mechanism and approval mode
- Trigger: choice
- Choice: One bounded N+1 verification round for fixed-only refutes + pre-Design-record ready rebase on mainRef, approval: pre-code
- Alternatives: Temporary .models.toml cap bump; weakening validateLatestRound; allowing unmerged edits to reset minRound
- Pros: Fixes all 4 incidents cleanly without weakening Design record: verification or allowing self-resetting rounds
- Cons: Requires one focused guard change and pre-code owner approval
- Ref: G1

## D2 | design | 2027-01-01 | Dependency injection for N+1 readiness checks and d0855 spec override chore
- Trigger: choice
- Choice: Place DesignCapVerificationReady in internal/cmd/deliveryutil, inject it into query.StepForSinceWith and query.Options from cmd/zn and internal/cmd/dispatch, and narrow d0855/reopen_epoch_test.go via chore c0886
- Alternatives: Import checkdesign/explain directly in query (blocked by Go import cycle); shell out to zn subprocesses from query/dispatch (slower and fragile); edit d0855/reopen_epoch_test.go inside d0882 (violates promoted-spec override rule)
- Pros: Zero import cycles, single shared readiness implementation for both zn rounds and zn dispatch zz-review, works identically for plumbing stages and worktrees, keeps main green
- Cons: Requires c0886 to land before d0882 can be readied
- Ref: G2
