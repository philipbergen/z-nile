# Harvest

- design-review-001 F1 (erred z-design): one-off: acceptance fixture bugs in ac5/ac9/ac1 and running only expected-red check instead of a synthetic-stub reachability check before review.
- design-review-001 F2 (erred z-design): one-off: acceptance fixture overwrote GIT_CEILING_DIRECTORIES and stripped only a subset of inherited ZN_* env vars instead of matching gittest.go.
- design-review-001 F3 (erred z-design): one-off: trustfacts.Covered was listed in the matrix but missed in Design, Touched modules, and check.sh hygiene when assessing moved-guess line indexing.
- design-review-001 F4 (erred z-design): one-off: R5 proposed reusing the exported constant name GuessesFile and round-tripping AppendGuess through RenderGuesses instead of strictly appending.
- design-review-001 F5 (erred z-design): one-off: R7 missed unbolded Scope decision/abbreviation handling and closing guards missed IssueRiskOnMain, recordRefusal, and workread.blockFor.
- design-review-002 F1 (erred z-design): one-off: new assertInsideBase helper added in round 1 did not resolve symlinks via filepath.EvalSymlinks on macOS TMPDIR.
- review-001 F1 (erred zz-execute): one-off: forgot `found` boolean on `solutionBodyText` and fence/comment tracking inside it
- review-001 F2 (erred zz-execute, upstream z-design): one-off: checked only complete removal of `Split:` rather than peer shrinking against `origin/main`
- review-001 F3 (erred zz-execute): one-off: `NormalizeContractText` preserved trailing blank lines before appending a new guess line
- review-001 F4 (erred zz-execute): one-off: updated `GuessesCount` without filtering `item.Guesses` in `trackerindex`
- review-001 F5 (erred zz-execute): one-off: swallowed `ParseCloses`/`LoadClosesDiffs` errors in `workread.go` instead of recording `ClosesProblem`
- review-001 F6 (erred zz-execute): one-off: skipped emitting an audit error when `ParseGuesses` failed on the source `guesses.md`
- review-001 F7 (erred none): one-off: redundant nested bounds check in `GuessesExtend`
