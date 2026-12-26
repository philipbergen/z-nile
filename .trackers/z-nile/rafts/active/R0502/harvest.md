# Harvest: R0502

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `audit.OpenTree` did not load `guesses.md` or wire a git-only `PreSplitDoc`, and `auditMovedGuesses` silently skipped unreadable `guesses.md`.
- final-review-002 F1 (erred zz-execute): one-off: committed `R0502/harvest.md` after `./zn finish f0450`, making `trace --check` stale instead of folding it into the finish commit
- final-review-002 F2 (erred zz-execute): one-off: `preSplitDocFromGitAt` passed unprefixed pathspecs to `git log`, failing open when `OpenTree` ran from a subdirectory
