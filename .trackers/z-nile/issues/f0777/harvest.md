# harvest

- design-review-001 F1 (erred z-design): one-off: missed stateful `rebase`, `clean`, `cherry-pick --no-commit/--quit`, on-disk `.git` marker layout, and `work.CollectHot` disk bypass when designing the initial `internal/vcs` interface for `restack`/`salvage`/`work`/`commit`
- design-review-001 F2 (erred z-design): one-off: missed 4 direct `os/exec` git helpers (`projects.AtEnv`, `host.ReadOriginSettings`, `guardutil.streamCatFileBatch`, `spendutil.streamHistory`) and 3 dropped-context chains (`deliveryutil.OrderedMembers`/`WriteRaftSpend`, `spendutil.SpendWriters`, `lessons.firstActiveTimes`) when auditing `z-nile/go/internal`
- design-review-001 F3 (erred z-design): one-off: missed that `dispatch`'s `/bin/sh` `znStub`/`ghStub` and `sync`'s detached `zn` child process cannot inherit an in-process context-injected `*vcs.Memory`
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: initial `ac1`/`ac2`/`ac4` checks used raw import/substring checks instead of AST call-graph reachability and empty-`PATH` seam tests
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: round-2 AST reachability in `ac2`/`ac4` missed local `cli.GitRun` closures (`mustGit`), conflated bare method names on shared `*rig`/`*site` fixtures, and skipped receiver methods in `ac4` BFS
- design-review-002 F2 (erred z-design, upstream zz-review): one-off: copied misnamed `lessons.AuditDiffContext` from round-1 review without checking `lessons.go` and missed `stagegate.export`'s `git archive` + `tar` path
- design-review-002 F3 (erred z-design): one-off: wired `dispatch.Deps.RunZn` only in `d.runZn` (`gate.go`) while missing `d.done` (`land.go`) and stale E2E counts in `explainer.html`
