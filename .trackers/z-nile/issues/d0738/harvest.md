# Harvest: d0738

- design-review-001 F1 (erred z-design): one-off: missed that `dispatch/step.go:environ()` omits `ZN_CHECKOUT` and `cmd/zn/main.go:runWrap` strips `ZN_LAUNCHER_TOP` when designing `wrap`'s outside-repo `mainRoot` fallback.
- design-review-001 F2 (erred z-design): one-off: used a blanket `.cache`/`.worktree` prefix exemption and omitted `GIT_WORK_TREE`, `-c core.worktree`, `switch`, and `checkout-index` in the first draft (existing lesson `zz-arch/guards-decide-from-the-tools-resolution` is already filed under `zz-arch`).
- design-review-001 F3 (erred z-design): one-off: placed redirect scanning outside `j.text`'s per-command loop and derived `inLinkedWorktree` from `cwd` alone instead of checking `ZN_CHECKOUT`/`ZN_LAUNCHER_TOP` too.
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: initial `acceptance/main_fence_test.go` dropped `ZN_LIVE=off`, kept host `HOME`/gitconfig, leaked built `zn` binaries, and used `ZN_CHECKOUT=mainDir` instead of `wtDir` (existing lesson `zz-execute/go-test-fixtures-isolate-git-and-the-session` is `when: build`).
- design-review-001 F5 (erred z-design): one-off: omitted `cachepaths.luau` entries for new non-test Go `.cache` lines and syncing `gitx/native.go:readGit` with `z-nile/bin/git`'s `--work-tree` forwarding.
- design-review-002 F1 (erred z-design): one-off: did not strip git-override env vars (`GIT_WORK_TREE`, `GIT_DIR`, etc.) inside `guardutil.ResolveGitTop` before calling `host.LocalGitPlaces` and `gitFn`.
- design-review-002 F2 (erred zz-test, upstream z-design): one-off: placed the single-build helper inside `gotest`, which `ac.sh` executes in a command-substitution subshell where traps and parent variables do not persist (existing lesson `zz-test/check-scripts-copy-trees-outside-the-repo`).
