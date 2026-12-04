# Review 001: R0200 (final mode)
Inputs: e3637d6d2 (top-layer finish commit 60b70c3c4034fb78f7f297822e195a326a59a618, origin/main 6179c5bb1); `z-nile/.tracker/rafts/active/R0200/R0200.md`, `z-nile/.tracker/rafts/active/R0200/check.sh`, `z-nile/.tracker/rafts/active/R0200/trace.md`, `z-nile/.tracker/issues/active/c0470/c0470.md`, `z-nile/.tracker/issues/active/c0470/check.sh`, `z-nile/.tracker/issues/active/c0470/acceptance/narrow.py`, `z-nile/.tracker/issues/active/c0470/standin/{check_a.luau,main.patch,run.sh}`, `z-nile/.tracker/issues/active/c0470/experiments/prototype.patch`, `./zn capture c0470` (`3537cd2ad29e4c70cb48dd8d3c7e42a629802467`), and `git diff origin/main...HEAD` across the eight narrowed promoted specs (`z-nile/tests/acceptance/c0053/{commands-claim,commands-prep,commands-start}.spec.luau`, `z-nile/tests/acceptance/c0116/{claims,compact-record,issue-design,recombine}.spec.luau`, `z-nile/tests/acceptance/f0399/land.spec.luau`) plus `z-nile/tests/acceptance/c0278/readers.spec.luau`.

## Findings
none

## Code checks
- **Correctness**: `z-nile/check.sh --affected` passed (97.3s; `stylua --check`, `selene` 0 errors/0 warnings, `luau-lsp analyze`, `./zn skills --check`, `znlive` go build, and `z-nile/tests/acceptance/f0399/land.spec.luau` 18/18 passed). `./zn check c0470` passed 3/3 criteria (`AC1`: all nine promoted specs pass on the real engine; `AC2`: all nine pass against the `.cache/` stand-in enforcing `light.overridesNone`, rule `(a)`, and no `## Test plan` list item or `E<n>` entry outside comments; `AC3`: `acceptance/narrow.py` confirms all eight narrowed specs match their merge base + reviewed hunks byte for byte and `c0278/readers.spec.luau` is untouched). Every fixture ticket stamped by a successful `status <id|R-id> prepared` move in the eight specs has exactly one `## Regression guard` section with `Overrides: none` and Checked ACs matching its `check.sh` 1-to-1, and `commands-start.spec.luau` guards with `if not has(member, "## Regression guard")` so it stays valid after `f0461` edits `trackerfix.stub`.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` returned empty (0 changes to sequestered `check.sh` or `acceptance/` files).
- **Weak tests**: All existing `it` case names, `t.expect`/`refused` assertions, and expected exits across all nine promoted specs are preserved byte for byte and verified by `acceptance/narrow.py` (which was mutation-tested in prep E4 against M1–M9). `standin/check_a.luau` checks both directions of `(a)`, `light.overridesNone`, and `(b)`/`(d)` list items outside comments/fences (verified in prep E3 across 13 assertions).
- **Design adherence**: The diff matches `c0470.md`'s Design (`experiments/prototype.patch`) line for line (25 insertions, 9 deletions across the eight promoted specs) with zero deviations.
- **Architecture rules**: No engine, template, skill, guard, or helper file is touched. `standin/check_a.luau` starts with `--!strict`, keeps `problemsA`, `problemsBD`, and `problems` pure over strings with disk reads only at the edge (`refusal`), and lives under `c0470/standin/` outside `acceptance/` so `./zn done` does not promote it.
- **Performance**: Only fixture string literals and in-memory `string.gsub` calls in eight spec setups change; no extra processes, git calls, or fixtures are added to any spec.
- **Judged criteria**: None (`c0470` has no Judged criteria).
- **Repository safety**: Neither the diff nor `c0470`'s checks touch the real repository outside `.cache/`. `standin/run.sh` builds its throwaway tree under `$ROOT/z-nile/.cache/c0470-standin-$$`, cleans it up on `EXIT`, initializes a throwaway git repository there, commits with `-c user.name="c0470-standin" -c user.email="c0470-standin@example.invalid"` (writing no fixture identity into `.git/config`), and runs the nine specs through `lune run tests/run` inside its jail and tripwire. `acceptance/narrow.py` performs read-only `git` (`ls-remote`, `cat-file -e`, `merge-base`, `show`) and file reads.
- **Everything in the first round**: Full diff, tests, stand-in, and design reviewed in round 1 with no findings.
- **Lessons**: Checked `./zn lessons` for `narrowing`, `overrides`, `trace`, and `chore`. The design and implementation follow `zz-test/narrowing-pins-the-whole-file` and `z-design/an-ac-that-runs-the-edited-spec-pins-its-text`. No `harvest.md` was added or needed.
- **A ruling line in the diff**: None added.
- **Bounded commands**: All experiments and probes in `c0470.md` (`E1`, `E3`, `E4`) ran under `./zn run --time <seconds> -- ...` or exempt commands (`./zn check`, `./zn promote-check`, `lune run tests/run`), and no script or spec in the diff starts an unbounded process.
- **Regressions and the Overrides check**: All eight changed promoted acceptance specs (`z-nile/tests/acceptance/c0053/{commands-claim,commands-prep,commands-start}.spec.luau`, `z-nile/tests/acceptance/c0116/{claims,compact-record,issue-design,recombine}.spec.luau`, `z-nile/tests/acceptance/f0399/land.spec.luau`) are explicitly named on `c0470.md`'s `Overrides:` line (`c0470.md:143`) as narrowed by this chore, and `c0278/readers.spec.luau` is untouched.

## Design review of c0470 (risk: normal, no prior design-review-NNN.md)
- **Guesses and Scope fidelity**: `./zn guesses R0200` reports `c0470: 0 guesses, not approved`. Comparing `c0470.md` against `./zn capture c0470` (`3537cd2ad29e4c70cb48dd8d3c7e42a629802467`) and the three idea-challenge rounds (`idea-review-001.md`..`003.md`), every captured outcome is preserved and covered by `AC1`–`AC3`.
- **Rules and mutants & Unknowns**: All eight rows in `Rules and mutants` (`c0470.md:150-161`) and experiments `E1`–`E5` (`c0470.md:133-138`) were run in prep and verified against mutants M1–M9 and overlapping active/preparing rafts M10 (`R0080`, `R0099`, `R0165`).
- **Level check**: `c0470` has a complete normal-level design, touches only the eight promoted fixture specs named in its capture, and does not require raising to `risky`.

## Traceability
- Filled `z-nile/.tracker/rafts/active/R0200/trace.md` for `c0470:P1` and `c0470:AC1`–`c0470:AC5` (`code: none`, as the stack changed only promoted `.spec.luau` files and no source files). `./zn trace R0200 --check` passed (`ok: R0200`).

## Judged criteria (final mode)
none

Verdict: approve
