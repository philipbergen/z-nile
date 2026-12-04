# Design Refute 001 — c0342

### F1 [high] `c0342/acceptance/cleaned.spec.luau` pins both edited promoted specs whole by digest, with prototype patch and mutation check
- **Disposition**: accept
- **Changes made**:
  1. Created `pickman/.tracker/issues/c0342/experiments/prototype.patch` with the exact `stylua`-formatted edits to `pickman/tests/acceptance/f0125/speeds.spec.luau` and `pickman/tests/acceptance/c0177/narrowed.spec.luau` (`stylua --check` and `selene` clean), and quoted the exact reviewed `PIN.sha` (`827d236aeb64d618b0bcedd7fd1259d13c2d5f4db5722e07b1bdfafbcdf53402`) and both base blob hashes in `c0342.md`.
  2. Updated `pickman/.tracker/issues/c0342/acceptance/cleaned.spec.luau` to pin both `tests/acceptance/f0125/speeds.spec.luau` and `tests/acceptance/c0177/narrowed.spec.luau` whole via `serde.hash("sha256", exact(fs.readFile(path)))` (using `c0177/narrowed.spec.luau`'s `exact()` normaliser: CRLF -> LF, item IDs masked to `"ID"`, no whitespace collapsed), alongside the substring count checks and the comment-joining negative check. Updated Implementation step 1 to verify both base blob hashes before applying `experiments/prototype.patch` and stop/escalate if `main` changed either file.
  3. Added and ran `pickman/.tracker/issues/c0342/experiments/mutants.py` via `./zn run --time 120` in a `--no-hardlinks` temp clone, testing all 5 original rows plus `M6_delete_untouched_assertion_in_speeds`, `M7_join_line_onto_comment_in_speeds`, and `M8_delete_count_assertion_in_narrowed` (even when `PIN.sha` is recomputed in `c0177/narrowed.spec.luau`). Recorded the results in `Unknowns & experiments` and marked all `Rules and mutants` rows `run`.

### F2 [high] Restore the four captured `## Solution` bullets verbatim
- **Disposition**: accept
- **Changes made**: Restored all four bullets from `./zn capture c0342` (`c3b111ee31b20fb886a43b980845d1412b333aeb`) verbatim at the top of `## Solution` in `c0342.md`, placing the prep summary after them.
