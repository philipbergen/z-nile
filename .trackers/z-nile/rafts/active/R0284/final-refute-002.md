# Answers to final-review-002: R0284

- F1: fixed 8558248d5: the `app-live.node.js` case now puts the claim on the row, asserts its holder, then changes only the claim's `unit` and asserts "no worker"; the mutant that leaves `c.unit` out of the holder signature was applied, the case failed (`holder claude w2 (review)`), the original was written back, and the row is in `mutants.md`; consequences: none (a tooling case and a mutant row; no source change)
