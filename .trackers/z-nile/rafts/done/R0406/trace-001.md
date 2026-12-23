# Trace: R0406

Commit: 2d5ff4ddd07a060615466e2bc94e1e345d759d26

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0738:P1: Block dispatched and worktree agents from writing or restoring files in the main checkout: move prompt.md out of main checkout path, add PreToolUse pre-edit hook, and refuse git -C <main> mutations |  |  |  |
| d0738:AC1: z-run copies prompt.md under .cache/dispatch/<id>/prompt.md and never passes a main-checkout .trackers prompt path |  |  |  |
| d0738:AC2: zn hook pre-edit refuses main-checkout edits outside .cache/ from worktree or dispatched sessions while allowing worktree, .cache/, stage, and human main sessions |  |  |  |
| d0738:AC3: zn hook pre-bash refuses git mutations targeting main and shell redirects outside .cache/ while allowing read-only git and worktree/.cache writes |  |  |  |
| d0738:AC4: z-nile/bin/git refuses git mutations targeting main leaving main untouched while allowing read-only status and worktree mutations |  |  |  |
| d0738:AC5: Go hygiene (gofmt, go vet, sigguard, znguards, gitx, affected package tests including modtest) passes |  |  |  |
| d0738:AC6: none |  |  |  |
| d0738:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| .agents/hooks.json |  |
| .claude/settings.json |  |
| scripts/hooks/pre-edit.sh |  |
| z-nile/bin/git |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/boundcmd/boundcmd.go |  |
| z-nile/go/internal/boundcmd/mainfence.go |  |
| z-nile/go/internal/boundcmd/mainfence_test.go |  |
| z-nile/go/internal/boundcmd/split.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/dispatch/step_test.go |  |
| z-nile/go/internal/cmd/guardbash/guardbash.go |  |
| z-nile/go/internal/cmd/guardutil/mainfence.go |  |
| z-nile/go/internal/cmd/guardutil/mainfence_test.go |  |
| z-nile/go/internal/cmd/hook/hook.go |  |
| z-nile/go/internal/cmd/hook/preedit.go |  |
| z-nile/go/internal/cmd/hook/preedit_test.go |  |
| z-nile/go/internal/cmd/wrap/wrap.go |  |
| z-nile/go/internal/cmd/wrap/wrap_test.go |  |
| z-nile/go/internal/dispatch/dispatch_test.go |  |
| z-nile/go/internal/dispatch/prompt.go |  |
| z-nile/go/internal/gitx/native.go |  |
| z-nile/go/internal/gitx/native_test.go |  |
| z-nile/go/internal/goaffected/goaffected.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
