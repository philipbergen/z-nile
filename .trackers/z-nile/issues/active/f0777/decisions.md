# decisions

## D1 | design | 2026-12-31 | Context-injected vcs.Backend + DispatchGit vs threading parameter
- Trigger: choice
- Choice: Inject vcs.Backend via context.Context (WithBackend/FromContext) and dispatch gitx, cli.GitRun, and proofcache.gitRun through vcs.DispatchGit
- Alternatives: Thread vcs.Backend explicitly through 250+ call sites across 60+ production files
- Pros: Zero signature churn across guardutil/deliveryutil/stateutil/publish/plumbing/statebus, matches existing gitx.StartSession(ctx) pattern, leaves production gitx.Native/Reader fast paths 100% untouched when ctx carries no backend
- Cons: Requires DispatchGit parser to cover every git verb used by z-nile/go (mitigated by failing closed with ErrUnsupportedGitArg)
- Ref: none

## D2 | design | 2026-12-31 | In-memory objects/refs with temp-dir working tree vs full VFS
- Trigger: choice
- Choice: Keep objects, refs, config, remotes, worktrees, and index 100% in memory while syncing non-bare working-tree files to t.TempDir()
- Alternatives: Replace every os.ReadFile/store.OpenTracker call with an abstract filesystem interface
- Pros: Eliminates all git subprocesses while leaving store.OpenTracker, projects.toml, and os.ReadFile untouched; cli.GuardRepoRoot and dispatch locks work unmodified
- Cons: Working-tree tests still touch lightweight temp-dir files (sub-millisecond compared to git fork/exec)
- Ref: none

## D3 | design | 2026-12-31 | Keep gobudget 90s default and pass --budget 35s in f0777 check.sh
- Trigger: assumption
- Choice: Keep cmd/gobudget default at 90s and invoke --budget 35s in f0777 check.sh AC3
- Alternatives: Lower cmd/gobudget default from 90s to 35s globally
- Pros: Preserves f0643 watch-net threshold and f0670 AC3 invariant while strictly gating f0777 at 35s
- Cons: Lowering the module-wide watch-net budget later requires a separate decision after observing quiet-machine stability
- Ref: none
