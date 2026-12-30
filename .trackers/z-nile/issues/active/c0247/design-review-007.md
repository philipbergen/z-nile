# Review 007: c0247 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0247/.trackers/z-nile/issues/c0247/` (`c0247.md`, `check.sh`, `acceptance/intent_confirm_test.go`, `design-review-006.md`, `design-refute-006.md`, `explainer.html`, `harvest.md`)

Round 2 (delta-only) verification of `design-review-006.md` and `design-refute-006.md`:
- **F1 (accepted / fixed):** `TestAC6_SequentialStepsStartingAtStepZero` removes `git merge-base`, `C0247_BASE_SKILL`, and `os/exec`, and asserts the stateless structural invariant (`>= 7` numbered headings, `got[0] == "0. **Open a capture worktree first**"`, strictly sequential leading numbers starting at `0`, allowing renamed labels on steps `1.`–`6.` and future steps `7.+`). Verified against `main` (AC1–AC5 fail, AC6 passes), a synthetic stub fixture with the proposed edits (6/6 pass), a stub with an added `7. **Future step**` (AC6 passes), and a stub with step `0.` renumbered to `1.` (AC6 fails). Matching updates in `c0247.md` (Behavioural Rule 9, `## Test plan`, AC6, E1), `check.sh` (AC6), and `explainer.html` are consistent.
- **F2 (accepted / fixed):** `TestAC7_ExistingContractAnchorsIntact` is removed from `acceptance/intent_confirm_test.go` and `accept '^TestAC7_'` is removed from `check.sh`'s `ac7()`, while `ac7()` retains the no-`.luau` check, `gofmt -l`, and the four live promoted Go checks (`c0135`, `c0436`, `f0618`, `f0744`). Matching updates in `c0247.md` (`Chore checklist`, `## Test plan`, AC7, E1), `check.sh` (AC7), and `explainer.html` are consistent.
- **Checks verified:** `zn check-design c0247` passes, `zn promote-check c0247` passes, `gofmt -l` on `acceptance/intent_confirm_test.go` is clean, and `zn explain c0247` on the staged directory confirms `explainer.html` matches contract `c9d4cdcf9826ddcec350f8836752c6bc44ae4b7a598e17eb42f3164f5a7b8245`.

No remaining findings.

Verdict: approve
Design record: b94842bbd1c6
