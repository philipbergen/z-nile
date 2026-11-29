# Answers to design review 001 (R0171)

The review read `[c0083@aecc6278aa03, c0132@05251b411a33, c0258@f7ec96a73b40]`. All four findings are accepted. Under F2 and F3, `c0258` and `c0132` were unfolded (`./zn unfold R0171 c0132 c0258`) to return to `z-design` without editing their designs here (`z-raft` §4), leaving `R0171` with `[c0083]` (`[c0083@aecc6278aa03]`). F1 and F4 are fixed in the updated `R0171.md`.

### F1 [high] `## Order & dependencies` repeats `c0083` and `c0132`: fixed
`## Order & dependencies` now lists only the remaining member `c0083` once, with no other `[fdc]NNNN` token in that section; `./zn stack R0171` exits 0.

### F2 [high] `c0258`'s sequestered `acceptance/docs.spec.luau` reads `z-nile/skills/z-ticket/lessons/...` banned by `done/c0436`: `c0258` unfolded
Unfolded `c0258` (`./zn unfold R0171 c0258`) to return to `z-design` to update `acceptance/docs.spec.luau`, `experiments/prototype.patch`, `sh.exitIfNotStarted()`, and `flags(rest, valued)`.

### F3 [high] `c0132`'s sequestered `check.sh` AC7 omits `z-nile/lib/gatequeue.pl`: `c0132` unfolded
Unfolded `c0132` (`./zn unfold R0171 c0132`) to return to `z-design` to add `$top/z-nile/lib/gatequeue.pl` (and gate-queue isolation) in `c0132/check.sh`.

### F4 [medium] `## Theme` paraphrases `c0083`'s user decisions instead of copying quoted decisions: fixed
Updated `R0171.md` (`tributary: fast-gate`, `Theme`, `Whole-raft design`, `Order & dependencies`, `Risks & rollback`) for `c0083` alone, copying all five quoted decisions from `c0083.md:26, 72-73` verbatim (verified with `git grep -F`).
