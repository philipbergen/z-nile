# Final refute 001

- F1: fixed: added the two fallback-trigger mutant rows (`if ok then return false end` and `if not ok then return false end`) to `mutants.md`, both killed by `pr-merged-fallback.spec.luau`; consequences: none.
- F2: fixed: added the E1 freshness caveat line to `d0537.md`'s `## Verification log` noting that a future `TRIPWIRE` on a just-merged PR commit means the closed list also lagged and should be reopened with the owner; consequences: none.
- F3: fixed: followed reviewer recommendation to leave `dispatch.luau` comments unchanged because no source change was made in this round; consequences: none.
