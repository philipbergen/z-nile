# Trace: R0291

Commit: 0cf48ea434e8735650ff7c0c8d161fbdd7d0e720

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0605:P1: `watch-net` commit `06c324e81` turned `lune run z-nile/watch-check` red on `origin/main` because `z-nile/engine/watchcmd.luau`'s `extend` appended deleted path `pickman/src/shared/Logic/Travel/init.luau` to `pickman/tests/meta/fence.watch.txt` without filtering non-existent files (`fs.isFile`), after `pickman/tests/meta/fence.spec.luau` (`z-nile/tests/tooling/repo-fence.spec.luau`) failed by probing `git config core.hooksPath` in the host checkout directory instead of inside its `.cache` fixture when a developer's local `.git/config` defines `core.hooksPath`. |  |  |  |
| d0605:S1: Remove `pickman/src/shared/Logic/Travel/init.luau` from `pickman/tests/meta/fence.watch.txt`, filter `current` and `sources` in `z-nile/engine/watchcmd.luau`'s `extend` by `fs.isFile` so `watch-net` never writes or retains deleted files in a watch file, and run `z-nile/tests/tooling/repo-fence.spec.luau`'s jailed `git config core.hooksPath` check inside its `.cache/repo-fence-own` fixture so external `.git/config` `core.hooksPath` entries cannot break `fence.spec.luau`. |  |  |  |
| d0605:AC1: `lune run z-nile/watch-check` exits `0` and (pre-promotion) `pickman/tests/meta/fence.watch.txt` equals the on-disk-existing entries of its merge base minus deleted `pickman/src/shared/Logic/Travel/init.luau` (`check.sh`). |  |  |  |
| d0605:AC2: `./zn watch-net` (`watchcmd.luau`'s `extend`) filters `current` and `sources` by `fs.isFile` against the standing worktree, reports only newly added live paths, prunes stale missing entries without opening a `watch-miss` defect when only already-watched or deleted paths changed, refuses to write an empty watch file, and still runs the suite after deletion-only commits (`acceptance/watch-extend.spec.luau`). |  |  |  |
| d0605:AC3: `z-nile/tests/tooling/repo-fence.spec.luau` probes `git config core.hooksPath` inside its `.cache/repo-fence-own` fixture when jailed (ignoring host `.git/config` `core.hooksPath` while still rejecting env `GIT_CONFIG_*` `core.hooksPath`), preserves the unjailed guard-hook check and `reference-transaction` probes with guaranteed cleanup, keeps all 10 guard cases intact, and registers `d0605` in narrow `ALLOWED` via `renamed.id("d0605")` (`acceptance/repo-fence-hooks.spec.luau`). |  |  |  |
| d0605:AC4: Pre-promotion diff on `z-nile/tests/tooling/repo-fence.spec.luau` touches only `ALLOWED` (excluding `EXEMPT`) and the ref-guard `it(...)` block, and both `z-nile/tests/tooling/repo-fence.spec.luau` and `pickman/tests/meta/fence.spec.luau` pass on the real checkout (`check.sh`). |  |  |  |
| d0605:AC5: none |  |  |  |
| d0605:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/watchcmd.luau |  |
