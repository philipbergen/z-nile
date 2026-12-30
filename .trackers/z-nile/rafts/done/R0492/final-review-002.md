# Review 002: R0492 (final mode)
Inputs: HEAD `adf0fe07bf949f6f48218fb651ea593c79d83ed7` (merge `9408d40956` of `origin/main` `37cbbeb60b` / `c0804` `5449de0013`; top code commit `07f9d43160ff78419db6630ec7b49accaa1928bd`), `final-review-001.md`, `final-refute-001.md`, `.trackers/z-nile/rafts/active/R0492/{R0492.md,harvest.md,handoff.md,trace-001.md}`, `.trackers/z-nile/issues/active/d0426/{d0426.md,guesses.md,acceptance/d0426_acceptance_test.go,acceptance/watch.txt}`, `git diff origin/main...HEAD` (46 files; zero source/test overlap with merged `origin/main` changes), `z-nile/go/internal/porttest/{port_golden_test.go,kzone_stderr_test.go}`, `z-nile/tests/acceptance/c0594/port_golden_test.go`, `z-nile/tests/acceptance/c0769/kzone_stderr_test.go`, `origin/main:z-nile/settings.toml`, and live verification via `cmp -s`, `go test ./internal/porttest` (`TestKzoneStderr` + `TestPortGolden/work/(nothing-ready|takes-a-ready-raft)` with fake `zprint` at `13203`, `5123456`, and `10000000` + promoted `c0769` `TestAC1_ContractAndSync`/`TestAC2_KzoneStderrSanitizer`), `./zn check d0426` (`AC1`–`AC6` pass; `AC7` hits only the known outer-sandbox `ZN_TEST_POOL=off` / `sandbox-exec` boundary), `./zn explain d0426`, `./zn promote-check R0492`, `./zn lessons --check`, and `./zn trace R0492 --check --file`.

## Round 1 delta verification
- **F1 (closed — fix verified):** Prerequisite narrowing chore `c0804` (`R0532`, `reworks: c0769`) landed on `origin/main` at `37cbbeb60b` (`5449de0013`) and is merged cleanly into `R0492/1/d0426` at `9408d40956` with zero file overlap against `R0492`'s branch diff. Both byte-identical copies of `port_golden_test.go` (`z-nile/go/internal/porttest/port_golden_test.go:1354` and `z-nile/tests/acceptance/c0594/port_golden_test.go:1354`, verified via `cmp -s`) now match ``^data\.kalloc\.1024: [0-9]+ \(warn [0-9]+, refuse [0-9]+\)(?: — (?:a reboot is due|not started: reboot now) \(panicked at [0-9]+, d0426\))?$``, and `z-nile/go/internal/porttest/kzone_stderr_test.go` covers `d0426 warn suffix`, `d0426 refuse suffix`, and malformed suffixes (`unknown suffix`, `wrong ticket id`, `non-numeric panic`, `suffix trailing junk`). Live verification on `adf0fe07bf` confirmed `TestKzoneStderr` PASS (`0.089s`), `TestPortGolden/work/nothing-ready` and `TestPortGolden/work/takes-a-ready-raft` PASS with fake `zprint` at `13203` (`ok`), `5123456` (`warn`), and `10000000` (`refuse`), and promoted `c0769` `TestAC1_ContractAndSync`/`TestAC2_KzoneStderrSanitizer` PASS (`0.007s`). `kzone.FormatLine`, `Overrides:`, `d0426/check.sh`, and `d0426/acceptance/d0426_acceptance_test.go` remain intact (`./zn explain d0426` = `ok`, contract `1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`). Leaving `d0426.md` `depends_on:` untouched for already-landed `reworks: c0769` chore `c0804` avoids unnecessary contract-hash churn and is acceptable.

No findings remain.

## Code checks summary (Round 2 delta)
- **Correctness**: Round 1 F1 fixed and live-verified across `ok`/`warn`/`refuse` `zprint` states (`TestKzoneStderr`, `TestPortGolden/work/nothing-ready`, `TestPortGolden/work/takes-a-ready-raft`, and promoted `c0769` `TestAC1`/`TestAC2` all PASS); `d0426/check.sh` `AC1`–`AC6` PASS live (`AC7` blocked only by outer-sandbox `ZN_TEST_POOL=off` nested `sandbox-exec`, unchanged from Round 1). Zero code files in `R0492`'s diff changed since Round 1.
- **Sequestration**: Re-checked `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths: only `M .trackers/z-nile/issues/active/d0426/acceptance/d0426_acceptance_test.go` (4-line fixture adaptation covered by `--step build` guess `G8`) and `A .trackers/z-nile/issues/active/d0426/acceptance/watch.txt` (`./zn finish`). `d0426/check.sh` and `Overrides:` are untouched.
- **Weak tests**: `kzone_stderr_test.go` now tests warn, refuse, and four malformed-suffix negative cases; no new gaps introduced in the delta.
- **Design adherence**: Unchanged from Round 1; `kzone.FormatLine` and `zn work next` stderr behavior preserve Design §1/§4 and the 2026-12-24 owner ruling verbatim.
- **Architecture rules**: Unchanged from Round 1; zero Go/Luau/JS source edits since Round 1.
- **Performance**: Unchanged from Round 1.
- **Repository safety**: Unchanged from Round 1; `./zn promote-check R0492` passed (`promote-check OK`), and no guard or fixture safety boundary changed.
- **Everything in the first round**: Round 2 strictly verified Round 1's F1 fix, the merge `9408d40956`, `final-refute-001.md`, `harvest.md`, `trace.md`, and sequestration.
- **Lessons**: `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml` (`./zn lessons --check` exits 0); `R0492/harvest.md` entry for `final-review-001 F1` matches `Erred: z-design`, `Upstream: zz-review` with a valid `one-off:` reason.
- **Ruling line in the diff**: None added since Round 1.
- **Bounded commands**: All review probes ran through `./zn run --time 90`; no unbounded processes added in the delta.
- **Regressions and Overrides**: `git diff origin/main...HEAD -- z-nile/tests/acceptance/` is empty; `c0594/port_golden_test.go` (already named on `Overrides:`) now passes at `ok`, `warn`, and `refuse` counts after merging `c0804` (`37cbbeb60b`).
- **Mutants**: Suspended via `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish**: No earlier requirements, prior-round fixes, or acceptance assertions were weakened or dropped by the merge `9408d40956` or `final-refute-001.md`.
- **Evidence verification**: `final-refute-001.md` claims (`c0804`/`37cbbeb60b`, `cmp -s`, `TestKzoneStderr`, `TestPortGolden/work/nothing-ready` at `13203`/`5123456`/`10000000`, `trace --check`, `explain`, `promote-check`) all reproduced live; `trace.md` verified via `./zn trace R0492 --check --file` (`ok: R0492`, exit `0`).
- **Code simplification**: No new code added in `R0492`'s diff since Round 1.
- **Avoid list**: Unchanged from Round 1; no listed approach used.
- **Taste**: Unchanged from Round 1; zero violations.
- **Design review coverage**: `d0426` is `risk: risky` with 3 design review rounds (`design-review-001..003.md`) and recorded approval (`approval.md`); no `Level:` raise applies.

## Acceptance audit
Acceptance audit: d0426 pass — acceptance/d0426_acceptance_test.go: minimal fixture setup adding z-nile/lib/fence.sh copy and fx/zn symlink in TestD0426AC3_SpecRunnerGuard so tests/run.luau passes fenceLib.homes() and exercises zn kzone --guard; all AC3 assertions, invariants, check.sh, and Overrides: remain intact.

## Judged criteria (final mode)
- none (d0426 has no Judged criteria).

Verdict: approve
