# Harvest: d0739

- design-review-001 F1 (erred z-design): one-off: missed that `cmd/zn`'s `runHook` leaves `env.RepoRoot` empty and passes caller cwd in `RelCwd` plus `ZN_LAUNCHER_TOP`.
- design-review-001 F2 (erred z-design): one-off: probed `sandbox-exec` in a toy repo without project-home `.cache` folders required by `pickman_fence_all`.
- design-review-001 F3 (erred z-design): one-off: wrapped `go vet` and `sigguard` in `pickman_signal_jail` and assumed `znlive` was always warm before entering the write jail.
- design-review-001 F4 (erred z-design): one-off: omitted `z-nile/tests/lib/cachepaths.luau` from Touched modules for new `.cache` literals in `writejail.go` and `step.go`.
- design-review-001 F5 (erred z-design): one-off: used a bare command-name map that omitted `pull`, mutating `remote`/`config`, and `--git-dir` fallback while blocking `stash list`/`show`.
- design-review-001 F6 (erred z-design): one-off: left `.git/hooks` writable, cleared only top-level `violations.jsonl`, and left invalid `when` handling implicit.
- review-001 F1 (erred zz-review): one-off: `design-review-001` F5 suggested skipping leading flags on `stash`, which misclassified `stash -m list` / `stash --message show` as read-only.
- review-001 F2 (erred zz-execute): one-off: omitted planned unit tests for `prewarmTestPool` guards, allowed worktree/fixture `wrap-git` mutations, and `post-edit` edge cases (`zz-test/pin-fail-safes-where-they-act`).
- review-001 F3 (erred zz-execute): one-off: called `projects.AtEnv` before the fast-path `IsForbiddenMainPath` check and left two doc comments detached after inserting helpers.
- review-002 F1 (erred zz-execute, upstream zz-review): one-off: `hasNonCommonConfigTarget` exempted `--file`/`-f` blindly without resolving and checking targets with `IsForbiddenMainPath`.
