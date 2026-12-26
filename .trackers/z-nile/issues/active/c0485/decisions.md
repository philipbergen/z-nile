# decisions

## D1 | implementation | 2026-12-26 | Sync c0783 instead of editing undeclared overrides
- Trigger: choice
- Choice: Merged origin/main (88cfc80bd, c0783) and left c0713, d0295, f0339, f0663, f0744 and c0485.md Overrides untouched.
- Alternatives: A: merge c0783; B: amend c0485.md Overrides and re-approve; C: edit undeclared specs directly.
- Pros: Preserves approved contract hash and passes all 5 Go acceptance doc checks.
- Cons: Leaves pre-existing origin/main doc failures out of scope for R0501.
- Ref: none

## D2 | implementation | 2026-12-26 | Update c0523 prompt lengths and leave unrelated stop-order mismatch untouched
- Trigger: choice
- Choice: Updated c0523/ready-stop-start.spec.luau for bare zn ready c0005, exact 6514/7047 byte counts, and rendered LUAU_PROMPT, without reordering stop R0002's c0006/c0005 lines from f0715.
- Alternatives: A: update only ./zn and prompt.md expectations; B: also reorder stop R0002 lines to mask f0715 drift.
- Pros: Stays strictly inside c0485 scope without hiding pre-existing f0715 behavior changes.
- Cons: c0523 still fails on stop R0002 line order until fixed by a separate chore.
- Ref: none
