# Harvest — R0556

- escape stop 1 (erred z-design): `f0819/check.sh` ran `go test -count=1 -v ./...` inside `acceptance/` with no `go.mod`; Go acceptance checks must pass explicit test file paths (`"$A/<name>_test.go"`) so they work both before and after promotion.
- final-review-001 F1 (erred z-design): one-off: `f0819`'s re-design updated `zz-rules/SKILL.md` and listed `f0533/{report_test,docs_test}.go` on `Overrides:`, but missed that `c0845/narrow_test.go:263` also pins the old `1d|7d` string in `origRules` (and `c0845/watch.txt` does not watch `SKILL.md`).
- questions.md Q1 (erred z-design): one-off: escalated `final-review-001` F1; resolved via Option 1 (PR #1773, `384c301182`) updating `c0845/narrow_test.go` to accept either `oldUsage` or `newUsage`.
