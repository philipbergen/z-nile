# Answers to design review 001 (R0179)

The review read `[c0394@3e2a8cadcee8, c0460@8d36481f8e28]`. All four findings are accepted. `c0460` was dropped during `origin/main` sync (`R0181` landed and readied `active/c0460` on `origin/main`), and `c0394` was unfolded (`./zn unfold R0179 c0394`) to return to `z-design`, leaving `R0179` empty (`issues: []`, released via `./zn release R0179`).

### F1 [high] `c0460` is already rafted and readied in `R0181` on `origin/main`: `c0460` dropped
Merged `origin/main`, took `origin/main`'s `active/c0460` (`raft: R0181`) per `z-raft` §5 Conflicts, and removed `c0460` from `R0179.md` without running `./zn unfold R0179 c0460`.

### F2 [high] `c0394`'s design and sequestered `acceptance/{docs,answers}.spec.luau` conflict with `done/c0436` and `done/c0458`: `c0394` unfolded
Unfolded `c0394` (`./zn unfold R0179 c0394`) so `z-design` can update `c0394`'s `docs.spec.luau` (skipping `skills.MOVED` aliases and reading `z-idea/SKILL.md`) and reconcile `answers.spec.luau` with `done/c0458`'s single `final-review-NNN.md` model (alongside `c0248`).

### F3 [medium] `R0179.md` omits `z-nile/templates/issue/doc.md`, `zz-rules/SKILL.md:106,121`, and shared `skills/` folders: moot
Moot because `c0460` was dropped (`R0181`) and `c0394` was unfolded (`R0179` is released empty).

### F4 [medium] `R0179.md`'s `Theme` omits quoted user decisions from `c0394.md` and leaves `tributary:` blank: moot
Moot because `c0394` was unfolded and `R0179` is released empty.
