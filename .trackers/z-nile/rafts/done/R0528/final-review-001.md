# Review 001: R0528 (final mode)
Inputs: commit d35dc4e363 (code commit f4eced7273), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0528/R0528.md`, `.trackers/z-nile/issues/active/c0794/c0794.md`, `.trackers/z-nile/issues/active/c0794/check.sh`, `z-nile/tests/acceptance/c0316/c0316_test.go`, `z-nile/go/internal/trackerfmt/contract.go`, `trace.md`

No findings.

## Checks summary
- **Correctness**: `TestC0316AC4_GatesAndTrace` keeps the `d0020` (`type: defect`) missing-`reworks:` refusal (precedence step 1) and moves the generic `harvest.md`, `approval.md`, `redesign 2`, unchanged-approved-contract, and `design-review-001` assertions to `c0020` (`type: chore`, `reworks: untracked`). Verified `./zn check c0794` (pass), `./zn check c0316` (pass), and `z-nile/check.sh --affected` (pass).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` shows no changes to any sequestered `check.sh` or `acceptance/**` files.
- **Weak tests**: All negative and positive gate assertions are preserved against real `zn` CLI invocations in isolated fixtures.
- **Design adherence**: Matches `c0794.md` Short note. The single recorded deviation—updating `approvalRowFor` `heads` from `displayHeads` to `contractHeads` (`Problem`, `Solution`, `Acceptance criteria`)—matches `z-nile/go/internal/trackerfmt/contract.go:63` and keeps both callers (`c0316_test.go:466` and `c0316_test.go:643`) passing.
- **Architecture rules**: Test-only change in `z-nile/tests/acceptance/c0316/c0316_test.go`; no production code touched.
- **Performance**: Negligible (one extra fixture file write in a single test).
- **Repository safety**: Runs inside `newFixture(t)` throwaway repo; no real-repository writes or guard weakenings.
- **Lessons**: `lessons_harvest = "suspended"` in `z-nile/settings.toml`; no skipped checks or unharvested findings.
- **Ruling line / Bounded commands**: No ruling lines added; `c0794/check.sh` runs `pickman_signal_jail -- go test -timeout 120s`.
- **Overrides**: `c0794.md` declares `Overrides: z-nile/tests/acceptance/c0316/c0316_test.go`, matching the sole promoted acceptance spec modified by this chore.
- **Mutants**: Not required (`risk: easy`, and `mutants = "suspended"` in `z-nile/settings.toml`).
- **Avoid list / Taste**: No conflicts with `taste.md` or any Avoid list.
- **Unreviewed design (`c0794`)**: `risk: easy` with Short note is appropriate for this single-file test-fixture narrowing; no `Level:` raise needed.
- **Trace**: Filled `trace.md` and verified with `./zn trace R0528 --check --file ...` (`ok: R0528`).

## Judged criteria (final mode)
None.

Verdict: approve
