# Review 001: R0527 (final mode)
Inputs: `77c43e0c2af0c316b80140bd92fee29f8019fefd` (`f51eb193b7` HEAD), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0527/R0527.md`, `.trackers/z-nile/issues/active/c0792/c0792.md`, `.trackers/z-nile/issues/active/c0792/check.sh`, `z-nile/tests/acceptance/c0189/hooks_test.go`, `z-nile/tests/acceptance/f0725/artifact_test.go`

No findings.

## Checks summary
- **Correctness**: `./zn check c0792` (proof-cache hit `878b7bf77ef5`) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`) both pass. Both `znHooksRe` (`(?:\./)?\bzn hooks\b`) and `retryRuleRe` (`retry the gate or `(?:\./)?zn land` once`) in `z-nile/tests/acceptance/c0189/hooks_test.go` and the `strings.Contains` alternation for `` `./zn dream` `` / `` `zn dream` `` in `z-nile/tests/acceptance/f0725/artifact_test.go` accept both forms while preserving all surrounding wording and `SETUP.md` checks.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths is empty.
- **Weak tests**: All existing behavioral and anchor assertions remain intact; only the `./zn` prefix requirement on the five specified lines is relaxed to accept bare `zn`.
- **Design adherence & unreviewed easy design**: `c0792` is a `risk: easy` chore with a complete `### Short note`. The diff touches only the two declared Go acceptance test files and matches the design and non-goals exactly; no `Level:` raise is needed.
- **Architecture rules, Performance, Repository safety, Bounded commands, Overrides, Mutants, Avoid list, Taste, Lessons, Ruling line**: Both modified promoted acceptance specs are named on `c0792.md`'s `Overrides:` line. No production code, guards, or repository-safety primitives are touched; `mutants.md` is not required for `risk: easy`; no taste or avoid-list violations.

## Judged criteria (final mode)
- none

Verdict: approve
