# Review 003: d0817 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/d0817` (`.zn-stage.json` base_sha `b78b1153f1847b309dd57d693a8d72991127d535`, `HEAD`/`origin/main` `7f5c45b1bb1da66847bcba15d183a82480ea9b8e`): `.trackers/z-nile/issues/d0817/{design-review-002.md,design-refute-002.md,d0817.md,check.sh,acceptance/d0817_test.go,harvest.md,explainer.html}`; `z-nile/tests/lib/fence.luau`; `zn check-design d0817` (rc=0); `zn decision check d0817` (rc=0); `zn explain d0817` on staged copy (`contract 1a4085c019ce116ac1f7fe0338bcc749b18f4f303d269c5a9166f6af237f7beb`, `ok`); `zn lessons --check` (rc=0, harvest suspended); `zn design-record d0817` (`f2c09dab56a9`); `gofmt -l` on `acceptance/` (clean); `git ls-tree -r origin/main -- .trackers/z-nile/issues/d0817` (no `acceptance/` files on `origin/main` — zero adapted files); `go test` on `TestD0817AC2_FenceLuauExportsScratchBase` against unpatched `main` (expected red), against a patched copy of real `z-nile/tests/lib/fence.luau` in `.cache/.tmp` (PASS), and against 4 mutants (`argv[11]` = `""`, `tmpBase`, `process.env.ZN_SCRATCH_DIR or ""`, and `shift 7` — all 4 KILLED).

Round 2 resolution:
- `design-review-002` F1 (create `filepath.Join(tmpDir, "tests", "run.luau")` in `TestD0817AC2_FenceLuauExportsScratchBase` so real `fence.luau`'s `[ -f tests/run.luau ] || runner=z-nile/tests/run` resolves to `tests/run` while keeping exact `ARGS=run tests/run -- tests/sample.spec.luau tests/other.spec.luau`): accepted (fixed, verified against patched real `fence.luau` and `shift 7` mutant killed).
- `design-review-002` F2 (inline `fence.scratchBaseFor(process.env.ZN_SCRATCH_DIR, tmpBase)` directly as `argv[11]` in `d0817.md`, delete synthesized `local externalScratch` from `renderArgv` in `acceptance/d0817_test.go`, and assert `emptyArgv[11] == ""` alongside `defArgv[11]` and `extArgv[11]`): accepted (fixed, verified against patched real `fence.luau` with `""`, `tmpBase`, and raw `process.env.ZN_SCRATCH_DIR` mutants all killed; `explainer.html` contract hash `1a4085c019ce116ac1f7fe0338bcc749b18f4f303d269c5a9166f6af237f7beb` still matches).
- `harvest.md` entries for `design-review-002` F1 and F2 match `design-review-002.md`'s `Erred:`/`Upstream:` attribution.

No findings.

Verdict: approve
Design record: f2c09dab56a9
