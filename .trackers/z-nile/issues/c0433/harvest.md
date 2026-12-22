# Harvest: c0433

- design-review-001 F1 (erred z-design): one-off: missed existing `statebus`, `trackerfmt`, `deliveryutil/recording.go`, and `dispatch/spend.go` spend TSV paths when designing the 13th `work_profile` column for c0433.
- design-review-001 F2 (erred z-design): one-off: missed `deliveryutil.RefreshPRBodies` overwriting PR bodies after `gh pr create` in `start`/`finish`/`restack`/`done`.
- design-review-001 F3 (erred z-design): one-off: left four of c0433's five profile choices and `review_rounds = 0` under-specified and unchecked in `acceptance/c0433_test.go`.
- design-review-001 F4 (erred z-design): one-off: omitted `ZN_WORK_PROFILE` stripping from `ac.sh`/`fence.sh`/`fence.luau`, `top` resolution in `main.go`, and `z-nile/work-profiles.toml` from `lightProtectedFiles`.
- design-review-001 F5 (erred zz-test, upstream z-design): one-off: `reserved-none` could pass on `Lookup("bad")` instead of `Parse`, and AC6/AC7/Non-goal 3 needed tighter behavioral assertions.
- design-review-001 F6 (erred z-design): one-off: needed explicit `env`-passing provenance signature, fresh-only approval stamping, and strict `ValidName` checks in `RaftedProblem`/`HasPostCodeApproval`.
- design-review-001 F7 (erred z-design): one-off: needed `guesses.md` entries covering `taste.md` tension (`unapproved_guesses`), shipped profile defaults, and naming/schema choices.
- design-review-001 F8 (erred z-design): one-off: `check.sh` rebuilt `zn` per AC instead of once lazily, and Rule 15 wording contradicted Rule 1 on `zn board` entry validation.
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: `TestC0433AC5` ran `zn commit` on a non-raft branch and omitted the claimed `spend.d/*.tsv` and `metrics --include-active` checks.
- design-review-002 F2 (erred zz-test, upstream z-design): one-off: `TestC0433AC4` lacked strict-vs-relaxed behavioural checks for `merge`, `gate`, and `unapproved_guesses`, and `c0011`/`c0012` failed `ReadyCheck` before clustering.
- design-review-002 F3 (erred zz-test, upstream z-design): one-off: `TestC0433AC7` hit wall-clock `HistoryDoneDays` mismatch, `TestC0433AC6` omitted runtime review stamping, and `gh pr edit` overwrote `stateFile`.
- design-review-002 F4 (erred z-design): one-off: missed `testpool/types.go` (`strippedSpecVars`) and `gittest/gittest.go` (`isolated`) when adding `ZN_WORK_PROFILE` to `fence.luau`'s `STEP_VARS`.
- design-review-002 F5 (erred z-design): one-off: `check.sh` invoked `ensure_zn_bin` inside two subshells, leaving parent variables empty so it still built 8 times and leaked temp dirs.
- design-review-003 F1 (erred zz-test, upstream z-design): one-off: `TestC0433AC4`'s `merge` sub-test discarded a failing `zn done R0020 --stage`, and Rule 9 left `stageproof.Matches` ordering unspecified across `static`/`affected`/`full`.
