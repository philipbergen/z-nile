# Trace: R0322

Commit: d022c9a01c6d4eba86d508cf5537b9be791e3e51

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0611:P1: Every Bash, file-edit, `update_steps`, and session-end hook invocation in `scripts/hooks/pre-bash.sh`, `scripts/hooks/post-edit.sh`, `scripts/hooks/post-steps.sh`, and `scripts/hooks/session-end.sh` spawns `lune` or `perl` (and `git rev-parse` in `post-edit.sh`) to parse hook JSON and run checks. |  |  |  |
| c0611:P2: `zn list` runs whole-tree audit work on every listing invocation instead of leaving whole-tree auditing to `zn audit` and the gate. |  |  |  |
| c0611:P3: All `zn` subcommands gated by `wantsFrontDoor` spawn a `git rev-parse` subprocess in `host.Locate` (`gitPlaces`) even when resolving a local `.git` directory or worktree `gitdir`/`commondir` pointer on disk. |  |  |  |
| c0611:S1: Route `scripts/hooks/pre-bash.sh`, `scripts/hooks/post-edit.sh`, `scripts/hooks/post-steps.sh`, and `scripts/hooks/session-end.sh` to compiled Go `zn hook` subcommands so JSON parsing, bounded-command checking, `.git` root lookup, and session-end reaping spawn no `lune` or `perl` subprocesses while still invoking `stylua` and `selene` on `.luau` edits. |  |  |  |
| c0611:S2: Drop the whole-tree audit scan from `zn list` so `zn list` finishes in under 15 ms (keeping lightweight `CheckItemCodes` and shared-number checks while leaving full-tree auditing in `zn audit` and the gate). |  |  |  |
| c0611:S3: Resolve local `.git` directories and worktree `gitdir`/`commondir` pointers directly in Go filesystem code inside `host.Locate` (`gitPlaces`) without spawning `git rev-parse` for local CLI invocations. |  |  |  |
| c0611:AC1: `scripts/hooks/{pre-bash,post-edit,post-steps,session-end}.sh` route to compiled Go `./zn hook <pre-bash/post-edit/post-steps/session-end>` with zero `lune`, `perl`, or `git rev-parse` in active lines; `nativeGoCommands` registers `"hook"` alongside `"guard-bash"`, `wantsFrontDoor` bypasses `"hook"`, and all four subcommands preserve exact Claude and Antigravity bounded-command, worktree-scoped `stylua`/`selene` + `PreInvocation` queue, `znlive` progress, and `session-end` reap/resume/CPU-limit behavior with zero `git` spawns in `post-edit` and `post-steps`. |  |  |  |
| c0611:AC2: `z-nile/go/internal/cmd/query/` makes zero `audit.RunAudit` calls; compiled Go `zn list` spawns zero `git` subprocesses in local in-repo checkouts, preserves all state/tributary/`--project` filters, `CheckItemCodes` (`no-document`, `legacy-name`, `no-slug`, `duplicate` + `ZN_ABSOLUTE_PATHS=1`), and shared 4-digit issue number warnings, and finishes in `< 15 ms` warm median on a 250-item fixture. |  |  |  |
| c0611:AC3: `z-nile/go/internal/host/gitplaces.go` (`LocalGitPlaces` / `LocalGitPlacesWithEnv`) and `host.Locate` resolve local `.git` directories, subdirectories, linked worktree `gitdir`/`commondir` pointers, and in-repo z-nile repositories directly in Go filesystem code with zero `git` subprocess spawns while preserving every `f0428` security refusal (`ReasonGit`, `ReasonNotClone`, `ReasonSeparateGitDir`, `ReasonHost`). |  |  |  |
| c0611:AC4: `z-nile/go` passes `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, stdlib-only `go.mod`, exported doc comments (`zz-arch` Rule 2), `TestNoGoSourceRecordsAnApproval`, `TestNativeGoCommands`, and package unit tests (`./internal/cmd/hook`, `./internal/cmd/query`, `./internal/host`, `./cmd/zn`); `z-nile/tests/lib/cachepaths.luau`, `cmd/zn/main.go` usage, `z-nile/skills/{zz-rules,zz-arch,zz-test}/SKILL.md`, and narrowed `Overrides:` specs (`c0191/hooks.spec.luau`, `c0524/gate-and-hooks.spec.luau`) reflect the changes cleanly. |  |  |  |
| c0611:AC5: none |  |  |  |
| c0611:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| scripts/hooks/post-edit.sh |  |
| scripts/hooks/post-steps.sh |  |
| scripts/hooks/pre-bash.sh |  |
| scripts/hooks/session-end.sh |  |
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/front.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/main_test.go |  |
| z-nile/go/cmd/zn/wave_b_test.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/hook/hook.go |  |
| z-nile/go/internal/cmd/hook/hook_test.go |  |
| z-nile/go/internal/cmd/hook/postedit.go |  |
| z-nile/go/internal/cmd/hook/poststeps.go |  |
| z-nile/go/internal/cmd/hook/sessionend.go |  |
| z-nile/go/internal/cmd/query/list.go |  |
| z-nile/go/internal/cmd/query/list_test.go |  |
| z-nile/go/internal/host/front.go |  |
| z-nile/go/internal/host/front_test.go |  |
| z-nile/go/internal/host/gitplaces.go |  |
| z-nile/go/internal/host/gitplaces_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
