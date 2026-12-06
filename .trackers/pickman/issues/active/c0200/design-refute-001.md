# Design Refute 001 — c0200

### F1 [high] — All 15 narrowed promoted specs pinned whole by digest, prototype patch, and mutation check
- **Disposition**: accept
- **Changes made**:
  1. Built `pickman/.tracker/issues/c0200/experiments/prototype.patch` on rebased `origin/main` (after `f0197` and `f0199` landed), verified `stylua --check` and `selene` 0 errors, and computed the reviewed `D26`/`NEW_D26` (`74cf2df8cb0b8ff0c468090186df3ea97447a1be72c1074756d8cfbe5a23651f`) and all 15 whole-file `exact()` SHA-256 digests directly from the prototype.
  2. Added `pickman/.tracker/issues/c0200/acceptance/narrowed.spec.luau` (wired into `check.sh` AC4) pinning all 15 narrowed promoted specs whole by `serde.hash("sha256", exact(fs.readFile(path)))` (no whitespace collapsed) plus the comment-join check.
  3. Updated `## Implementation steps` step 1 to verify the base git blob hashes of all 15 narrowed promoted specs before applying `experiments/prototype.patch` and stop/escalate if any moved on `main`.
  4. Added and ran `pickman/.tracker/issues/c0200/experiments/mutants.py` via `./zn run --time 240` in a `--no-hardlinks` temp clone: verified `./zn promote-check c0200`, all `AC1`–`AC5` baseline specs, and 10 targeted mutants (R1–R9 + deleting an untouched assertion in a narrowed spec) all killed on assertions (`10/10`); updated `## Unknowns & experiments` and `### Rules and mutants` (`run`).

### F2 [high] — `Existing work` updated for `f0197` (`done/`) and `c0198`, with deterministic `c0200` -> `c0198` landing order
- **Disposition**: accept
- **Changes made**:
  1. Rebased `prep-switch-to-arcade-travel` onto `origin/main` where `f0197` is already in `arcade/.tracker/issues/done/f0197`.
  2. Quoted both `f0197` (`done/`) and in-flight `c0198` (`.worktree/prep-switch-to-arcade-hiscores`) in `### Existing work`, naming the 5 shared promoted specs (`f0026/adapters`, `d0124/adapters`, `c0128/golden`, `f0126/views`, `c0380/narrowed`). Note: `c0200` edits `Flow/init.luau` (not `Flows.luau`), so adapter code is disjoint from `c0198`.
  3. Established deterministic landing order: `c0200` lands first on `origin/main`, and `c0198` declares `depends_on: [f0197, f0145, f0186, c0200]` and builds its prototype and whole-file pins on top of `c0200`.

### F3 [medium] — Record the 15 promoted spec overrides and landing order in `guesses.md` and `### Decided with the user (guesses)`
- **Disposition**: accept
- **Changes made**: Created `pickman/.tracker/issues/c0200/guesses.md` with `G1` (narrowing the 15 promoted specs in place) and `G2` (landing order `c0200` before `c0198`), and summarized both under `### Decided with the user (guesses)` in `c0200.md`.
