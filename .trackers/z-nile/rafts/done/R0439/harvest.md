# Harvest: R0439

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `pdi check` used `git status --porcelain` without `-z -uall`, missing uncommitted directory expansion.
- final-review-001 F2 (erred zz-arch, upstream z-design): one-off: `pdi check` skipped branch diff when `origin/main` was missing instead of failing closed.
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: `locateEntry` and `runList` did not verify frontmatter `id`/`project` matched folder path.
- final-review-001 F4 (erred z-design, upstream none): one-off: `explainer.html` was omitted when preparing `f0601`.
