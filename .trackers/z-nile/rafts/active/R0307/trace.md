# Trace: R0307

Commit: e93b3314dc704caf3ceef1486979865ba08a7f22

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0610:P1: `fseventsd` continuously consumes over 1.5 CPU cores and 16 GB of RAM on macOS because `/dev/fsevents` logs VFS writes across accumulated worktrees, retained `.cache` spec fixture clones, and leaked `TMPDIR` directories. |  |  |  |
| c0610:P2: VS Code, Cursor, and Antigravity open recursive `FSEventStream` watchers over `.worktree` and `.cache` because the repository lacks a `.vscode/settings.json` excluding `**/.worktree/**`, `**/.cache/**`, and generated sourcemaps. |  |  |  |
| c0610:P3: `backupd` and Spotlight indexers scan `.worktree` and nested `.cache` directories because neither `.metadata_never_index` nor the `com_apple_backup_excludeItem` xattr is applied when those directories are created. |  |  |  |
| c0610:P4: Retained spec fixture clones in `.cache`, leaked `pickman`/`zn` directories in `TMPDIR`, and stale scratch worktrees (merged, closed, or inactive for over 7 days with no open PR) accumulate unboundedly across runs. |  |  |  |
| c0610:S1: Commit `.vscode/settings.json` excluding `**/.worktree/**`, `**/.cache/**`, and generated sourcemaps from `files.watcherExclude` and `search.exclude` for VS Code, Cursor, and Antigravity. |  |  |  |
| c0610:S2: Stamp `.metadata_never_index` and the `com_apple_backup_excludeItem` xattr on `.worktree` and every `.cache` directory when created by `zn worktree`, `check.sh`, or `tests/run`. |  |  |  |
| c0610:S3: Delete passing spec fixture directories in `.cache` and leaked `pickman` or `zn` directories in `TMPDIR` at the end of `check.sh` and `tests/run`. |  |  |  |
| c0610:S4: Extend `zn worktree-prune` (with `--all-merged`) to remove clean worktrees with no uncommitted or unpushed changes when they belong to merged or closed `prep-*`, `capture-*`, or `raft-*` branches or are scratch worktrees older than 7 days with no open PR, and support `ZN_SCRATCH_DIR` routing build and spec scratch I/O onto a space-sharing APFS volume carrying `.fseventsd/no_log`. |  |  |  |
| c0610:AC1: `.vscode/settings.json` is tracked in git and excludes `**/.worktree/**`, `**/.cache/**`, and `**/sourcemap.json` in both `files.watcherExclude` and `search.exclude`. |  |  |  |
| c0610:AC2: `.metadata_never_index` and macOS `com.apple.metadata:com_apple_backup_excludeItem` (`"com.apple.backupd"`) xattr are stamped symlink-safely (without `sudo` or `tmutil`) on `.worktree` by `zn worktree` (Luau and Go) and on `.cache` (and `<phys>/tmp` under `ZN_SCRATCH_DIR`) by `z-nile/check.sh`, `z-nile/lib/fence.sh`, and `z-nile/tests/run.luau`. |  |  |  |
| c0610:AC3: `./zn worktree-prune` preserves default behavior without flags, and `./zn worktree-prune --all-merged` removes clean merged/closed `prep-*`, `capture-*`, and `raft-*` worktrees and clean scratch worktrees inactive > 7 days with no open PR (plus deletes their branches), while keeping dirty, unpushed, open-PR, fresh untouched workflow, active <= 7d scratch, standing (`watch-net`, `zn-dispatch`, `.approve-*`), current-directory, and `gh`-failure worktrees, rejecting unknown flags with exit 1 and usage, and matching byte-for-byte in Luau and Go. |  |  |  |
| c0610:AC4: `z-nile/tests/run.luau` and `z-nile/check.sh` delete passing spec fixture directories in `.cache` (preserving failing fixtures, regular files, and runtime dirs), sweep dead-owner and stale leaked `pickman`/`zn` directories in `TMPDIR` (preserving live runs, fresh entries, `pickman-spec-lanes-*`, and unrelated dirs), and support `ZN_SCRATCH_DIR` routing build and spec scratch I/O onto a space-sharing APFS volume (reporting `.fseventsd/no_log` in `--plan` without writing, unsetting `ZN_SCRATCH_DIR` in jailed specs, and failing closed with exit 2 on invalid paths). |  |  |  |
| c0610:AC5: CLI usage (`main.luau`, `render.go`) and skills (`zz-rules`, `zz-test`) document the new behavior, and none of the stamping/scratch helpers invoke `sudo` or `tmutil`. |  |  |  |
| c0610:AC6: `cache-paths.spec.luau`, `repo-fence.spec.luau`, Go `sigguard`, and Go unit tests for `internal/scratch`, `internal/cmd/cli`, and `internal/cmd/worktree` all pass. |  |  |  |
| c0610:AC7: none |  |  |  |
| c0610:AC8: OC1 (optional host verification by owner): After mounting a space-sharing APFS scratch volume with `.fseventsd/no_log` and setting `ZN_SCRATCH_DIR`, running `./zn worktree-prune --all-merged` and `z-nile/check.sh --affected` shows reduced `fseventsd` CPU/memory usage in Activity Monitor. |  |  |  |

## Source files

| file | claims |
|---|---|
| .vscode/settings.json |  |
| z-nile/check.sh |  |
| z-nile/engine/cmd/worktree-prune.luau |  |
| z-nile/engine/cmd/worktree.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/scratch.luau |  |
| z-nile/engine/worktreeprune.luau |  |
| z-nile/go/internal/cmd/cli/flags.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/cmd/worktree/prune.go |  |
| z-nile/go/internal/cmd/worktree/worktree.go |  |
| z-nile/go/internal/cmd/worktree/worktree_test.go |  |
| z-nile/go/internal/scratch/scratch.go |  |
| z-nile/go/internal/scratch/scratch_test.go |  |
| z-nile/lib/fence.sh |  |
| z-nile/lib/gobuild.sh |  |
| z-nile/lib/scratch.sh |  |
| z-nile/tests/lib/cachepaths.luau |  |
| z-nile/tests/lib/fence.luau |  |
| z-nile/tests/lib/scratch.luau |  |
| z-nile/tests/lib/trackerfix.luau |  |
| z-nile/tests/run.luau |  |
