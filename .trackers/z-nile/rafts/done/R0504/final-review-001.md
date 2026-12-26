# Review 001: R0504 (final mode)
Inputs: b043019f0521007777d515f218a5706ad5ca52ac (code), d34cbaa8ea (HEAD trace skeleton), .trackers/z-nile/rafts/active/R0504/R0504.md, .trackers/z-nile/issues/active/c0783/c0783.md, .trackers/z-nile/issues/active/c0783/check.sh, .trackers/z-nile/issues/active/c0783/decisions.md, taste.md, git diff origin/main...HEAD

## Checks
- **Correctness**: pass. All five promoted Go acceptance tests (`c0713/negation_test.go`, `d0295/order_test.go`, `f0339/docs_and_template_test.go`, `f0663/finish_status_test.go`, `f0744/decisions_test.go`) narrow only the `./zn` prefix to allow either `./zn` or bare `zn` while preserving every surrounding wording and behavioral assertion. `./zn check c0783` and `z-nile/check.sh --affected` pass.
- **Sequestration**: pass. `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered `check.sh` and `.trackers/**/acceptance/**` paths is empty.
- **Weak tests**: pass. Negative/mutation cases (such as `c0713/negation_test.go` dropping `never `) and exact command/wording anchors remain intact.
- **Design adherence**: pass. Matches `c0783.md` Short note and Solution; scope matches capture `e51f4b0543d62fefbbb4b8ee41ce61251b72ab99`.
- **Unreviewed design (`risk: easy`)**: pass. Short note is accurate, change is minimal and confined to the five named test files, `check.sh` proves AC1, and Risk is properly bounded. No `Level:` raise needed.
- **Architecture rules**: pass. Only Go acceptance test files under `z-nile/tests/acceptance/` changed.
- **Performance**: pass. Trivial substring checks in tests.
- **Repository safety**: pass. Read-only assertions on skill markdown; no writes to the repo, no guard weakening, no signal/kill calls.
- **Lessons**: pass. Checked `./zn lessons promoted acceptance skill-doc`; no lesson violated.
- **Ruling line / Bounded commands / Overrides / Mutants / Avoid list / Taste**: pass. No ruling lines added; `check.sh` runs bounded `go test -timeout 120s` under `pickman_signal_jail`; `Overrides:` names all five modified promoted acceptance specs; `risk: easy` requires no `mutants.md`; no Avoid list or `taste.md` violations.

## Judged criteria (final mode)
- None.

Verdict: approve
