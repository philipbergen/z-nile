# Review 001: R0384 (final mode)
Inputs: `8754ad9f59` (`R0384/1/c0723`), `bbe7590a3b` (`c0723`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0384/{R0384.md,trace.md}`, `.trackers/z-nile/issues/active/c0723/{c0723.md,check.sh}`, `.models.toml`, `z-nile/tests/tooling/eval-rerun-reminder.spec.luau`, `z-nile/tests/tooling/eval-rerun-reminder.watch.txt`, `taste.md`

No findings.

## Summary of checks
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0384/trace.md` from skeleton (`Commit: bbe7590a3bd33fa1a20e8575b2077bacb02f2664`); `./zn trace R0384 --check` passed (`ok: R0384`). Every claim (`c0723:P1`, `c0723:AC1`) and changed source file (`.models.toml`) is accounted for.
- **Unreviewed design & Level (`c0723`)**: `c0723` is an `easy` ticket with a `### Short note` and no `design-review-NNN.md`. Although `.models.toml` is a pipeline-protecting file (which rightly excluded the raft from the light fast-path), the change is strictly a single `#` comment line at line 9 of the existing header block; no TOML tables, keys, values, or guards are modified. `c0723` remains `easy` (no `Level:` raise needed). Scope matches `./zn capture c0723` verbatim.
- **Correctness**: `.models.toml:9` adds `# Re-run targeted \`./zn eval\` suites after model swaps, model upgrades, or major skill rewrites.` before `[dispatch]`. `z-nile/tests/tooling/eval-rerun-reminder.spec.luau` reads the leading comment header (`readHeader`) and verifies the required reminder terms plus `[dispatch]` and `[roles.idea]`. `./zn check c0723` and `z-nile/check.sh --affected` (`GATE PASSED (affected)`, including `go test`, `stylua --check`, `selene`, and `eval-rerun-reminder.spec.luau`) all pass.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered `check.sh` and `acceptance/**` paths is empty.
- **Weak tests**: The spec checks the header comment's required phrases and basic TOML section presence without over-pinning exact prose; `eval-rerun-reminder.watch.txt` watches `.models.toml`.
- **Design adherence / Comprehension goldfish / Evidence verification / Code simplification**: Diff matches `c0723.md` exactly, verification log matches observed results, and the implementation is minimal.
- **Architecture rules / Performance / Repository safety**: `--!strict` Luau spec in `z-nile/tests/tooling/`, read-only (`git rev-parse --show-toplevel` and `fs.readFile`), no repository writes, no guard weakening, no signal/kill calls.
- **Lessons / Ruling line / Bounded commands / Overrides / Mutants / Avoid list / Taste**: No lessons violated, no `shipped:` or ruling lines added, no unbounded commands, `Overrides: none` with no promoted specs modified, `risk: easy` (mutants not required), no Avoid list or `taste.md` conflicts.

## Judged criteria (final mode)
- none

Verdict: approve
