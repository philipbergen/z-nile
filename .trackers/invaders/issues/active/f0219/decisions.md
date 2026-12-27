# decisions

## D1 | implementation | 2026-12-27 | Typed loop variable in offer.spec.luau
- Trigger: guess
- Choice: Replace generalized loop over { 'lives' :: RunEnd.Reason, 'invasion' :: RunEnd.Reason } with indexed loop and local reason: RunEnd.Reason
- Alternatives: Widen RunEnd.Reason to string; stop and wait for manual edit
- Pros: Preserves exact RunEnd.Reason union contract and passes promote-check
- Cons: Requires owner re-approval for G4 and final-review Acceptance audit
- Ref: G4
