# Harvest: R0424

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `z-nile/bin/git` only routed `d0738`'s 7 commands to `zn wrap -- git`, leaving 16 mutating commands in `IsMutatingGitInvocation` unrefused and unlogged in real dispatches; `wrap_test.go` called `zn wrap -- git` directly without exercising `z-nile/bin/git`.
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: `wrap.go` checked `--show-toplevel` and `--git-dir` but not `--git-common-dir` for `remote` and shared-config `config` calls invoked from linked worktrees, which write `<main>/.git/config`.
