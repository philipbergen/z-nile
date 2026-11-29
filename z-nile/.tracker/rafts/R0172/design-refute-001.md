# Answers to design review 001 (R0172)

The review read `[c0112@786ce5ce9a3a, c0287@61a7c552ea6a]`. All four findings are accepted. Both `c0112` and `c0287` were unfolded (`./zn unfold R0172 c0112 c0287`) to return to `z-design`, leaving `R0172` empty (`issues: []`, released via `./zn release R0172` to be retired via `./zn recombine` in a recombine pass).

### F1 [high] `c0287` fails Implementation step 0 and AC3 golden diff against `origin/main` (`d0416`): `c0287` unfolded
Unfolded `c0287` (`./zn unfold R0172 c0287`) so `z-design` can rebase `c0287`'s design, `prototype.patch`, and `acceptance/control-cli.spec.luau.expected.diff` onto `origin/main` (widening `c0098/.models.toml` to `10` s beside `c0095`).

### F2 [high] `c0112` was already unfolded by `R0069` F1 and not redesigned: `c0112` unfolded
Unfolded `c0112` (`./zn unfold R0172 c0112`) so `z-design` can route ledger writes through `keepRecords` and reconcile `c0112/check.sh` `ac6`.

### F3 [high] `R0172.md` claims `c0112` handles `c0455` (`R0165`) via `held.sh`, contradicting `c0112.md:204-205`: `c0112` unfolded
With `c0112` unfolded to `z-design`, `R0172.md`'s incorrect note is removed; `c0112` waits until `c0455` (`R0165`) lands, the owner rules on `c0455` G3, and `c0112` is re-prepped in `z-design`.

### F4 [medium] `Whole-raft design` overlooks `c0287/harvest.md` and `R0172/harvest.md` at Layer 1 finish: moot
Moot because both `c0112` and `c0287` were unfolded under F1–F3 and `R0172.md`'s cross-member claim was removed.
