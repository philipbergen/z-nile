# Review 001: R0238 (final mode)
Inputs: 05103aea9 (trace skeleton), 306b376fa (c0508), origin/main c36334028; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0238/{R0238.md,check.sh,trace.md}`; `.trackers/z-nile/issues/active/c0508/{c0508.md,check.sh,guesses.md}`; `z-nile/tests/lib/scanners.luau`; `z-nile/tests/acceptance/c0193/scanners.spec.luau`; `z-nile/engine/checkpaths.luau`; `z-nile/engine/skills.luau`

No findings.

## Checks
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0238/trace.md` for all claims (`c0508:P1`, `c0508:S1`, `c0508:AC1`) and `z-nile/tests/lib/scanners.luau`. `./zn trace R0238 --check` passed (`ok: R0238`).
- **Correctness**: Verified all 7 added `scanners.EXCEPT` entries in `z-nile/tests/lib/scanners.luau:146-158` against the real code:
  - `checkpaths.lintText` (`"!"`): `z-nile/engine/checkpaths.luau:820` compares `words[i - 2] == "!"` over tokenized shell words for negated file tests, not in a character-scanning loop.
  - `skills.oldLessonIds` and `skills.oldNames` (`":"`, `"?"`, `"L"`): `z-nile/engine/skills.luau:109` compares `first == "?"` and `first == ":"` inside `parseFrontmatter`'s YAML scalar helper, and line `401` compares `string.sub(part, 1, 1) == "L"` inside `readlinks`; neither helper is called by `oldLessonIds` (`855-886`) or `oldNames` (`909-960`).
  - Ran `./zn check c0508` (1/1 PASS) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`, 840 passed, 0 failed, 106 spec files).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty.
- **Weak tests**: `c0508/check.sh` runs the promoted acceptance spec `tests/acceptance/c0193/scanners.spec.luau`, which checks every single-character comparison against `scanners.ALPHABET` / `scanners.EXCEPT` and sweeps all scanners on hostile texts.
- **Design adherence & unreviewed design (`c0508`, `risk: easy`)**: Short note (`c0508.md:29-34`) and `guesses.md` (`G1`) match `./zn capture c0508` verbatim, Non-goals are untouched, the diff is minimal (13 lines of `scanners.EXCEPT` entries in test support), and `risk: easy` is appropriate (no `Level:` raise).
- **Architecture rules**: `z-nile/tests/lib/scanners.luau` stays `--!strict` pure data with no new requires or architecture edges.
- **Performance**: Static table entries only; avoids expanding `scanners.ALPHABET` and its combinatorial hostile text set.
- **Repository safety**: Diff touches only `z-nile/tests/lib/scanners.luau` and tracker bookkeeping; no specs, scripts, or repo-fence guards changed.
- **Everything in the first round**: Full diff reviewed.
- **Lessons**: Checked `./zn lessons scanners` and `./zn lessons trace`; no lesson violated and no new lessons added.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` line added.
- **Bounded commands**: No unbounded probes, scripts, or background processes added.
- **Regressions & Overrides**: `Overrides: none`; no promoted acceptance spec modified.
- **Mutants**: Not applicable (`risk: easy`, no `Mutants: mutants.md`).

## Judged criteria (final mode)
none

Verdict: approve
