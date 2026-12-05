# Review 001: R0242 (final mode)
Inputs: commit 262a0695ffff5b9e5ca895d35c3ee2775cba94ff (code commit f24713ed172420b1250410b52076060c1ed3af8e), `git diff origin/main...HEAD` (origin/main c13770bf2), `.trackers/z-nile/rafts/active/R0242/{R0242.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/d0511/{d0511.md,check.sh,guesses.md}`, `./zn capture d0511`

No findings.

## Trace verification
- Filled `.trackers/z-nile/rafts/active/R0242/trace.md` mapping `d0511:P1`, `d0511:S1`, `d0511:AC1`, and `z-nile/engine/checkpaths.luau`.
- `./zn trace R0242 --check` passed (`ok: R0242`).

## Code mode checks
- **Correctness**: `z-nile/engine/checkpaths.luau:819-825` extends `skippedTest` to exempt `-n` and `-z` operands only when preceded by `test`, `[`, or `[[` (with optional `!`), while preserving existing `! -f` / `! -e` exemptions and continuing to flag positive `-f`/`-e` checks and non-test commands (`cat -n`, `foo -z`). Verified `z-nile/check.sh --affected` (199 passed, 0 failed across 25 spec files), `./zn check d0511` (1/1 passed), and `(cd z-nile && lune run tests/run -- tests/acceptance/c0067/ready.spec.luau)` (19 passed, 0 failed).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over all `check.sh` and `acceptance/**` paths returned empty; no sequestered files were modified.
- **Weak tests**: `z-nile/tests/tooling/checkpaths-lint.spec.luau:287-326` is deterministic, asserts on the public `checkpaths.lintText` API, covers all 12 plain and `!`-negated `-n`/`-z` forms across `test`, `[`, and `[[` plus `sh -c`, and includes negative cases (`cat -n`, `foo -z`) that fail an over-broad exemption.
- **Design adherence**: Matches `d0511.md` (`### Short note`) and touches only the two declared code/test files (`z-nile/engine/checkpaths.luau`, `z-nile/tests/tooling/checkpaths-lint.spec.luau`) plus tracker bookkeeping.
- **Architecture rules**: Follows `zz-arch` (`--!strict`, pure text-over-string logic in `checkpaths.luau`, single reader, no new loops).
- **Performance**: Constant-time table lookups and string comparisons per word in `literals`; no added allocations or nonlinear scans.
- **Judged criteria**: None declared.
- **Repository safety**: No spec, `check.sh`, or script in the diff writes outside `.cache/` or touches any fence/guard file.
- **Everything in the first round**: Whole diff (`git diff origin/main...HEAD`) reviewed in full.
- **Lessons**: Checked `./zn lessons`; no existing lesson repeated and no new lessons added.
- **Ruling line**: None added in diff.
- **Bounded commands**: No commands or processes spawned in the diff.
- **Overrides**: `d0511.md` declares `Overrides: none`, and no promoted `tests/acceptance/` specs are modified.
- **Mutants**: Not required (`d0511` is `risk: easy` on the easy path).

## Unreviewed design check (`d0511`, `risk: easy`)
- `d0511` uses the easy-path `### Short note` with all five required lines (`Problem`, `Change`, `Files`, `Test`, `Risk`), `Test:` matches `check.sh` and `AC1`, and `Overrides: none` is set.
- `guesses.md` records `G1` (`risk: easy`) with valid rationale; `checkpaths.luau` is a path linter rather than a repo safety guard, gate, or data move, and the 5-line fix is localized and easily reverted. No `Level:` raise is needed.
- Scope matches `./zn capture d0511` verbatim across title, Problem, Non-goals, and Solution.

## Judged criteria (final mode)
- none

Verdict: approve
