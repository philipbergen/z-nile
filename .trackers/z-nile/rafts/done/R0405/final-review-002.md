# Review 002: R0405 (final mode)
Inputs: commit 83e5d88fcb (layer commit 1440f0121f), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0405/final-review-001.md`, `.trackers/z-nile/rafts/active/R0405/final-refute-001.md`, `.trackers/z-nile/rafts/active/R0405/R0405.md`, `.trackers/z-nile/issues/active/c0575/c0575.md`, `z-nile/go/internal/trackerfmt/contract.go`, all 10 modified approve specs + `c0594` twin files

## Round 1 findings verification
- **F1 [high]** (`final-review-001.md`): **Verified fixed.** Inspected `contractHash` / `*ExplainerHTML` in all 10 specs against `z-nile/go/internal/trackerfmt/contract.go:241-403`:
  - All 5 `z-nile/tests/acceptance/f0465/*.spec.luau` files (`pre-code-ready.spec.luau:99-189`, `pre-code-work.spec.luau:108-198`, `rework-code.spec.luau:106-188`, `rework-design-idea.spec.luau:112-194`, `rework-guards.spec.luau:89-171`) now match `NormalizeContractText` (CRLF/CR -> LF, trailing LF preserved without trimming), `contractBodyOf` (exact `## <heading>` lines, `## <h>\n<body>` prefix per heading), `CanonCheckSh` (all 4 lifecycle path replacements), normalized `guesses`, and raw non-normal `risk` (where applicable: `pre-code-ready` and `pre-code-work` pass `risk`; the other three use `risk: normal` only).
  - `z-nile/tests/acceptance/c0594/port_cases_test.go:15-105` (and byte-identical twin `z-nile/go/internal/porttest/port_cases_test.go`), `z-nile/tests/acceptance/f0512/approve_autoland_test.go:18-88` (including `risk\n4\neasy` matching its `risk: easy` fixtures), `z-nile/tests/acceptance/f0618/ac3_approve_test.go:17-102`, `z-nile/tests/acceptance/f0690/distributed_test.go:97-171` (with all 4 `CanonCheckSh` replacements), and `z-nile/tests/acceptance/f0709/batch_test.go:61-136` (relative spec key without `spec:` prefix, canonical `<name>\n<len>\n<text>` chunks) all match `trackerfmt.BuildContract` + `trackerfmt.HashContract` byte-for-byte.
  - All 4 `c0594` twin pairs verified byte-identical via `cmp`.
- **F2 [high]** (`final-review-001.md`): **Verified fixed.** In `z-nile/tests/acceptance/f0690/distributed_test.go:765-773` (`TestF0690AC2_EmergentItemAndSharedGuards`), `g12Text` is stored in a local variable and, when `hasExplainer()` is true, `rootRel+"/issues/active/c0001/explainer.html"` is rewritten with `explainerHTML("c0001", c1Doc, checkSh, "hold.spec.luau", specFile, g12Text)` using the exact `c1Doc` seeded in `newFixture` and staged alongside `guesses.md` before committing `"extend guesses G1+G2"`.

## Code mode checks
- **Correctness**: Pass. `./zn check c0575` (proof-cache hit `75794a23ee2d`) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`, 64.8s; all 5 `f0465` Luau specs + `go test` on `internal/modtest`, `internal/porttest`, `internal/znguards/repoguards`) pass with 0 failures.
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/c0575/acceptance/watch.txt` (written by `./zn finish`).
- **Weak tests / Design adherence / Architecture / Performance / Repository safety / Lessons / Ruling line / Bounded commands / Regressions & Overrides / Mutants / Avoid list / Taste**: Pass; no regressions introduced by the Round 2 fixes, and `./zn trace R0405 --check` passes on the updated trace.

## Judged criteria (final mode)
none

Verdict: approve
