# Review 002: R0500 (final mode)
Inputs: commit `83192e6421` (`R0500: refresh trace.md at bfd9c996df55`), finished layer `bfd9c996df559a75b964414514f6a84297d1b24b` (`c0372: Land means implementation merge`), `git diff origin/main...HEAD` (92 files, +1245/-258), `.trackers/z-nile/rafts/active/R0500/{R0500.md,final-review-001.md,final-refute-001.md,harvest.md,handoff.md,trace-001.md,trace.md}`, `.trackers/z-nile/issues/active/c0372/{c0372.md,check.sh,acceptance/nomenclature_test.go,guesses.md,decisions.md,explainer.html}`, and `./zn sync --fetch` (`d2827fac81`).

Acceptance audit: c0372 pass — acceptance/nomenclature_test.go: minimal line-428 adaptation (`!strings.Contains(err2, "./zn publish")` -> `!strings.Contains(err2, "zn publish")`) covered by build guess `G6` in `guesses.md` and the owner's 2026-12-26 Option A ruling in `R0500.md`; line 371 (`AGENTS.md` doc text), `check.sh`, and `Overrides:` are untouched, and full AC4 alias + stderr publish-notice coverage is preserved with zero exceptions to `c0734`.

## Round 2 delta verification (against `final-review-001.md` and `final-refute-001.md`)
No new findings. Every Round 1 finding is verified closed and no defect was introduced in the touched lines or the restack onto `origin/main`:

- **F1 [high] — closed**:
  - Verified all 17 non-alias Go literals across the 12 Go files (`approve/plumbing.go:43`, `deliveryutil/readycheck.go:957`, `dispatch/broker.go:142`, `dispatch/brokerland.go:57`, `dispatch/gitguard.go:396`, `idea/cmd.go:446`, `land/scope.go:359`, `land/staged.go:51`, `stagegate/stagegate.go:211,214,436,443`, `status/status.go:677,711`, `work/workpick.go:171`, `dispatch/chain.go:271,273`) and `z-nile/go/internal/cmd/work/testdata/decisions.jsonl:342-344` emit bare `zn publish`.
  - Verified the owner's 2026-12-26 Option A ruling (`R0500.md` `## Open to the human` F1) is faithfully implemented in `z-nile/go/internal/cmd/land/land.go:109` (`note: 'zn land' is now 'zn publish' (alias kept for compatibility)`), `c0372.md:56,68,130`, `z-nile/go/cmd/zn/wave_b3_test.go:25`, `z-nile/go/internal/cmd/land/land_test.go:615`, all 6 `golden-land__*.txt` twin pairs (verified byte-for-byte identical across `internal/porttest/testdata/port/` and `tests/acceptance/c0594/`), and `.trackers/z-nile/issues/active/c0372/acceptance/nomenclature_test.go:428` (covered by build guess `G6` and `D4`).
  - Verified `./zn check c0734`: AC1/AC2/AC4 PASS, and `AC3` (`TestC0734AC3_GoOutputLiteralsHaveNoSlashZn`) flags **zero** files touched by `R0500` (only 13 pre-existing literals on `origin/main`: `deliveryutil/readycheck.go:34`, `hooks/hooks.go`, `hooks/plan.go`, `rebalance/rebalance.go`, `restack/restack.go`).
- **F2 [medium] — closed**:
  - Verified `z-nile/go/internal/cmd/work/fanout_run.go:114,123,133` (`[]string{"zn", "publish", "--capture", task.ID}`, `"pending prep publish"`), `z-nile/go/internal/cmd/work/fanout.go:550` (bare `zn publish -m`), and `z-nile/go/internal/cmd/work/fanout_test.go:341,358,368,391,407` (`go test -count=1 ./internal/cmd/work` PASS).
  - Verified `z-nile/go/internal/cmd/stateutil/render.go:45-52,121` (bare `zn` banner synced with `cmd/zn/main.go`) and `z-nile/tests/lib/cachepaths.luau:349-350` (`TestCachePaths` and `TestZnGuardsTwin/cache-paths` PASS; `c0734` AC1 PASS).
  - Verified the four `land`/`staged` warnings at `land.go:453,533` and `staged.go:266,271` use `publish`/`published`/`merged`, while `scope.go:146` stays untouched so `./zn check c0324` passes 3/3.
- **F3 [medium] — closed**:
  - Verified all 14 residual non-`done` `land`/`landing`/`landed` phrases across `z-nile/skills/z-idea/SKILL.md:20,34,37`, `z-nile/skills/z-raft/SKILL.md:3,23,45,47,56`, `z-nile/skills/zz-rules/SKILL.md:19,51,236,250`, `SETUP.md:113`, and `z-nile/README.md:379` are updated to `merge`/`publish` wording, and `./zn skills --check` passes (`31 skills, one link each, .agents/skills.json ok`).
  - Verified the merge/restack onto `origin/main` preserved both intents with zero conflict markers (`commands_test.go` and `gostatus_test.go` at 102 commands, `AGENTS.md`, `zz-test/SKILL.md`, `c0117/docs.spec.luau`).
- **F4 [medium] — closed**:
  - Verified `G5` in `guesses.md` (preserving immutable pushed `G4`) and `D3` in `decisions.md` list all six pre-existing stale-pin fixes (`c0117/docs.spec.luau:161` and `c0522/new-status-close.spec.luau:136,236,292,297,323`), alongside `G6`/`D4` for Option A, and `explainer.html` matches contract `e72e317b108aaa2c5c6160f3a7d4e4cd4be1c58bd7ff711adec4f90a93f02e5c` (`./zn explain c0372`, `./zn guesses c0372 --check`, and `./zn decision check c0372` all PASS).

## Code mode check summary (Round 2 delta)
- **Correctness**: `ZN_PROOF_CACHE=off ./zn check c0372` passed 5/5 (14s); `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`); `./zn check c0324` passed 3/3; `./zn check c0734` AC1/AC2/AC4 passed and AC3 reported zero R0500-touched files; `go test -count=1` passed across all 15 touched Go packages plus `internal/porttest` (`TestPortGolden/(land|dispatch)`), `TestCachePaths`, and `TestZnGuardsTwin/cache-paths`; `./zn promote-check R0500` passed. (`TestSignalJail` in `repoguards` could not nest `sandbox-exec` inside this headless `agy` outer sandbox, unrelated to the diff.)
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on `check.sh` and `acceptance/**` lists only `M .trackers/z-nile/issues/active/c0372/acceptance/nomenclature_test.go` (audited above, passing, covered by build guess `G6`) and `A .trackers/z-nile/issues/active/c0372/acceptance/watch.txt` (generated by `./zn finish`). `check.sh` and `Overrides:` are unchanged.
- **Weak tests / Design adherence / Architecture / Performance / Repository safety / Bounded commands / Overrides / Avoid list / Taste**: No regressions in touched lines; `trace.md` refreshed at `bfd9c996df559a75b964414514f6a84297d1b24b` and checked with `./zn trace R0500 --check --file ...` (zero claim, design/test/code ref, or source-file gaps; only the expected pre-filing `layers: reviewed` staleness notice on `83192e6421ea` against `trace-001.md`, which clears once the dispatcher commits `trace-002.md`).
- **Lessons / Harvest**: `SKIP harvest (--check)` per `origin/main:z-nile/settings.toml`; `R0500/harvest.md` records all four Round 1 findings accurately.
- **Mutants**: Suspended per `origin/main:z-nile/settings.toml`.

## Judged criteria (final mode)
- none (`c0372.md` lists `none` under `### Judged`)

Verdict: approve
