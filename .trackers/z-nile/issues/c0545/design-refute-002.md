# Design refute 002

- F1: fixed: "The gate" bullet now says the d0426 comment line above the gatequeue lines goes too, and that nothing, comments included, stands between `set +e` and the bounded call, which concurrency case 2 pins; consequences: none (the prototype that passed that case already had the comment removed).
- F2: fixed: case 2's comment now says it is an abridged copy of line 109 (its queue clauses, not every clause). I reworded it rather than reading `git show 67a15c871:...`, because a promoted spec that reads a fixed commit breaks when a compaction rewrites the history (lesson z-design/exact-checks-compare-against-the-merge-base); consequences: none.
