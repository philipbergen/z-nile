# Review 001: R0260 (final mode)
Inputs: commit `517a50651adf603882e6640c65c676cf7ba2c2b9` (`git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0260/R0260.md`, `.trackers/z-nile/rafts/active/R0260/check.sh`, `.trackers/z-nile/rafts/active/R0260/trace.md`, `.trackers/z-nile/issues/active/c0536/c0536.md`, `.trackers/z-nile/issues/active/c0536/check.sh`, `.trackers/z-nile/issues/active/c0536/guesses.md`, `.trackers/z-nile/issues/active/c0536/results.txt`, `./zn capture c0536`.

## Code and design checks
- **Correctness**: Verified. Replacing `env[k] = nil` with `env[k] = ""` in `cleanHumanEnv` (`z-nile/tests/acceptance/f0483/setup-web.spec.luau:129`) and in `goEnv` across the four `f0483/init-*.spec.luau` specs overrides inherited agent-marker variables in Lune's `process.exec`; both `z-nile/go/internal/livecmd/client.go:306` and `z-nile/go/cmd/zn/init.go:125` treat empty strings as unset, and `ZN_WORKER` is already cleared to `""` by `z-nile/tests/lib/live.luau:75`. Audited all test files across `z-nile/tests/` and every project's `tests/` for `cleanHumanEnv`, `table.clone(process.env)`, and `= nil` on env tables; no other spec clears agent markers with `nil`. Ran `z-nile/check.sh --affected` (GATE PASSED, 6 specs, 13 passed, 0 failed), `./zn check c0536` (1/1 passed), and `./zn check R0260` (3/3 passed) inside an agent session (`ANTIGRAVITY_AGENT` and `ZN_DISPATCH` set).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered `check.sh` and `acceptance/` paths is empty.
- **Weak tests**: See F1 [low] regarding `c0536/check.sh` relying on the caller's environment rather than injecting an agent marker. The five promoted `f0483` specs themselves retain all positive and negative assertions intact.
- **Design adherence & unreviewed design (`c0536`, `risk: easy`)**: Pass. The short note matches the capture (`./zn capture c0536`) with no scope drop, `guesses.md` (`G1`) justifies `risk: easy` (spec-only fixture fix with no production or gate change; no `Level:` raise needed), and the diff touches only the five listed `f0483` spec files plus tracker spend/results files.
- **Architecture rules**: Pass. Strict Luau is preserved and four unnecessary `:: any` casts (`local envAny = env :: any`) are removed; `stylua`, `selene`, and `luau-lsp analyze` pass.
- **Performance**: Pass. No runtime or per-frame impact.
- **Repository safety**: Pass. All five specs run in `.cache/` fixtures; no guard files, `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` vars, or paths outside `.cache/` were added or weakened.
- **Everything in the first round**: Full diff and all five modified specs inspected.
- **Lessons**: `./zn lessons env nil agent marker cleanHumanEnv trace` returned `(none)`. No new lessons added in the diff.
- **Ruling line in the diff**: None present.
- **Bounded commands**: Pass. No new processes, loops, or commands added in the diff.
- **Regressions and Overrides**: Pass. `c0536.md` `Overrides:` names all five modified promoted acceptance specs under `z-nile/tests/acceptance/f0483/` with `(c0536)`.
- **Mutants**: Not required (`risk: easy` and spec-only diff).
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0260/trace.md` and verified `./zn trace R0260 --check` (`ok: R0260`).

### F1 [low] `c0536/check.sh` does not inject an agent marker into the spec environment
Where: `.trackers/z-nile/issues/active/c0536/check.sh:4`
Evidence: Line 4 runs `lune run tests/run -- tests/acceptance/f0483/setup-web.spec.luau` without setting an agent marker (such as `CLAUDECODE=1` or `ANTIGRAVITY_AGENT=1`) in the command's environment. Inside an agent session it reproduces the failure without the fix and passes with it, but in a clean human terminal with no agent markers set, AC1 passes even with the broken `env[k] = nil` code.
Critique: An acceptance check for "passes inside an agent session" should be deterministic regardless of whether the caller is a human terminal or an agent session. The author would be tempted to edit the sequestered `check.sh` directly to add `CLAUDECODE=1`.
Consequences: Editing `check.sh` during execution would violate sequestration. Because `c0536/check.sh` is not promoted into `tests/` and the actual fix in `setup-web.spec.luau` is verified under agent markers in this session and in dispatched gates, leaving `check.sh` untouched does not weaken ongoing regression coverage.
Recommendation: Make no change for this raft (do not edit sequestered `check.sh`). In future designs for environment-dependent spec fixes, explicitly set the triggering environment variable (e.g., `env CLAUDECODE=1 lune run tests/run -- ...`) in `check.sh` so the check fails before the fix from any shell.
Erred: z-design
Upstream: none

## Judged criteria (final mode)
- none

Verdict: approve
