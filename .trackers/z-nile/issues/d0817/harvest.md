# harvest

- design-review-001 F1 (erred z-design): one-off: AC2 used a synthetic externalScratch string and omitted trailing spec args and pure helper assertions (see zz-test/no-vacuous-pass)
- design-review-001 F2 (erred z-design, upstream z-idea): one-off: missed setting `reworks: c0610` and seeding the three rework escape lines during initial prep
- design-review-001 F3 (erred z-design): one-off: used `/private/tmp` for short socket room in AC3 instead of padding `extDir` inside `t.TempDir()` and falling back to `$PWD/.cache/.tmp` in `check.sh`
- design-review-001 F4 (erred z-design): one-off: AC1 omitted unescaped-dot, trailing-slash, and empty-base cases (see zz-test/a-test-must-fail-with-the-feature-deleted)
- design-review-001 F5 (erred z-design): one-off: omitted prepared `c0691` from blast-radius matrix and `c0132/killed-report.spec.luau` pinned `unset` prefix from regression guard
- escape rework 1 (erred z-idea): one-off: initial d0817 capture omitted naming reworked ticket `c0610` alongside `fixes: [c0194]`
- escape rework 1 (erred z-design): one-off: c0610 unset `ZN_SCRATCH_DIR` inside jailed specs without specifying an internal marker for `repo-fence.spec.luau`
- escape rework 1 (erred zz-execute): one-off: commit `aa1760fad0` hardcoded `/Volumes/zn-scratch/tmp` in `repo-fence.spec.luau` instead of propagating the validated scratch base
- design-review-002 F1 (erred z-design, upstream zz-review): one-off: AC2 stub omitted real fence.luau's `[ -f tests/run.luau ] || runner=z-nile/tests/run` fallback; fixed by creating `tests/run.luau` in `tmpDir` and re-verifying against patched real `fence.luau`
- design-review-002 F2 (erred z-design): one-off: AC2 `renderArgv` synthesized `local externalScratch` instead of inlining `fence.scratchBaseFor(process.env.ZN_SCRATCH_DIR, tmpBase)` directly at `argv[11]` (see zz-test/no-vacuous-pass)
