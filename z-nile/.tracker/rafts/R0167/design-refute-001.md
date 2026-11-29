# Answers to design review 001 (R0167)

The review read `[f0339@a7f62895a42f, f0461@daad37e424f6]`. All four findings are accepted. Under F2 and F3, `f0339` was unfolded (`./zn unfold R0167 f0339`) to return to `z-design` without editing `f0339`'s design here (`z-raft` §4), leaving `R0167` with `[f0461]` (`[f0461@daad37e424f6]`). F1 and F4 are fixed in the updated `R0167.md`.

### F1 [high] `## Order & dependencies` repeats `f0339` and `f0461`: fixed
`## Order & dependencies` now lists only the remaining member `f0461` once, with no other `[fdc]NNNN` token in that section; `./zn stack R0167` exits 0.

### F2 [high] `f0339`'s design and sequestered specs conflict with `origin/main` (`f0399` and `f0423`): `f0339` unfolded
Unfolded `f0339` (`./zn unfold R0167 f0339`) so `z-design` can update `f0339`'s `Overrides:` / `f0399/land.spec.luau`, `approvewalk.luau` / `approve-walk.spec.luau`, `f0339/acceptance/docs.spec.luau:96-98`, and `approve-page.spec.luau` `agentenv.MARKERS`.

### F3 [high] `R0167`'s two members fail each other's new checks on `R0167` itself: `f0339` unfolded
With `f0339` unfolded to `z-design`, `R0167` holds `f0461` alone (`./zn check-design R0167` does not run on `f0339`, and `f0461` does not face `f0339`'s `explainer.html` gate).

### F4 [medium] `R0167.md`'s `Theme` truncates quoted decisions and omits user rulings: fixed
Updated `R0167.md` (`title`, `slug`, `tributary: lessons`, `Theme`, `Whole-raft design`, `Order & dependencies`, `Cross-raft waits`, `Risks & rollback`) for `f0461` alone, copying all six `f0461.md` user decisions/rulings verbatim (verified with `git grep -F`) and listing `c0161`, `c0274`, `c0316` alongside `c0260`, `c0394`, `d0295` in `## Risks & rollback`.
