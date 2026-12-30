# decisions

## D1 | design | 2026-12-30 | Minimal standalone zn rule vs f0564 owner-rule JSON mode
- Trigger: choice
- Choice: Option A: minimal standalone human-terminal-only zn rule <id> <finding-ref> --note '...' + ValidateOpenRule guard hook
- Alternatives: Option B: adopt f0564's exact --owner-rule/--bullet/--hash JSON contract inside d0856; Option C: defer zn rule to f0564 and leave the deadlock open
- Pros: Unblocks pipeline design dispatches immediately with a small focused diff (~500 lines), zero dependency on f0564's seven upstream tickets, and clean ValidateOpenRule hook for f0564 to reuse later
- Cons: f0564 will later extend zn rule with its --owner-rule/--hash JSON flags instead of creating the command from scratch
- Ref: none
