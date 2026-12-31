# decisions

## D1 | implementation | 2026-12-29 | Adapt adapters.spec.luau to f0568 layout
- Trigger: guess
- Choice: Use @tests/lib/moved for client script, Logic require, and Remotes lookups in acceptance/adapters.spec.luau
- Alternatives: Keep pre-f0568 literal paths (fails against current Rojo layout)
- Pros: Matches c0649 convention across pickman specs without altering any acceptance invariant
- Cons: Requires Acceptance audit line in final review
- Ref: G1
