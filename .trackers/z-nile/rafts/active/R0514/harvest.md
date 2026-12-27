# Harvest: R0514

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `collectProject` returned a project-level error on unscoped `--tributary` scans even though `RunWithOptions` already handled the aggregate miss.
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: `query.ParseTributaries("")` succeeds with an empty slice, so explicit `--project` scoping needed an explicit `len(defined) == 0` guard.
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: `afterLanding` pulled `mainRoot` when run from a linked worktree but still passed `e.RepoRoot` to `TriggerAsync`.
- final-review-001 F4 (erred zz-execute): one-off: leftover no-op loop in `targetFromDoc` after refactoring member resolution into `TargetsForItem`/`TargetsForRaft`.
- questions.md Q1 (erred host): one-off: local `core.hooksPath` override and missing `.git/hooks/reference-transaction` blocked `./zn hooks --check` after `c0189` landed on `main`; resolved by host owner.
