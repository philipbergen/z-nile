# Trace: R0406

Commit: 2d5ff4ddd07a060615466e2bc94e1e345d759d26

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0738:P1: Block dispatched and worktree agents from writing or restoring files in the main checkout: move prompt.md out of main checkout path, add PreToolUse pre-edit hook, and refuse git -C <main> mutations | .trackers/z-nile/issues/active/d0738/d0738.md:22-35 | .trackers/z-nile/issues/active/d0738/check.sh:59, .trackers/z-nile/issues/active/d0738/check.sh:60, .trackers/z-nile/issues/active/d0738/check.sh:61, .trackers/z-nile/issues/active/d0738/check.sh:62 | z-nile/go/internal/cmd/dispatch/step.go:541-557, z-nile/go/internal/cmd/hook/preedit.go:80-131, z-nile/go/internal/boundcmd/mainfence.go:55-106, z-nile/go/internal/cmd/wrap/wrap.go:192-265 |
| d0738:AC1: z-run copies prompt.md under .cache/dispatch/<id>/prompt.md and never passes a main-checkout .trackers prompt path | .trackers/z-nile/issues/active/d0738/d0738.md:117-120 | .trackers/z-nile/issues/active/d0738/check.sh:59 | z-nile/go/internal/cmd/dispatch/step.go:541-557, z-nile/go/internal/dispatch/prompt.go:82-91 |
| d0738:AC2: zn hook pre-edit refuses main-checkout edits outside .cache/ from worktree or dispatched sessions while allowing worktree, .cache/, stage, and human main sessions | .trackers/z-nile/issues/active/d0738/d0738.md:85-106 | .trackers/z-nile/issues/active/d0738/check.sh:60 | z-nile/go/internal/cmd/hook/preedit.go:80-131, z-nile/go/internal/cmd/hook/hook.go:64-65, z-nile/go/internal/cmd/guardutil/mainfence.go:63-275, scripts/hooks/pre-edit.sh:1-12, .agents/hooks.json:12-21, .claude/settings.json:46-51 |
| d0738:AC3: zn hook pre-bash refuses git mutations targeting main and shell redirects outside .cache/ while allowing read-only git and worktree/.cache writes | .trackers/z-nile/issues/active/d0738/d0738.md:70-83 | .trackers/z-nile/issues/active/d0738/check.sh:61 | z-nile/go/internal/boundcmd/mainfence.go:55-716, z-nile/go/internal/boundcmd/boundcmd.go:22-30, z-nile/go/internal/boundcmd/split.go:44-232, z-nile/go/internal/cmd/guardbash/guardbash.go:37-57 |
| d0738:AC4: z-nile/bin/git refuses git mutations targeting main leaving main untouched while allowing read-only status and worktree mutations | .trackers/z-nile/issues/active/d0738/d0738.md:107-115 | .trackers/z-nile/issues/active/d0738/check.sh:62 | z-nile/bin/git:79-115, z-nile/go/internal/cmd/wrap/wrap.go:164-265, z-nile/go/cmd/zn/main.go:622-638, z-nile/go/internal/gitx/native.go:230-239 |
| d0738:AC5: Go hygiene (gofmt, go vet, sigguard, znguards, gitx, affected package tests including modtest) passes | .trackers/z-nile/issues/active/d0738/d0738.md:216-230 | .trackers/z-nile/issues/active/d0738/check.sh:63 | z-nile/tests/lib/cachepaths.luau:137-279, z-nile/go/internal/goaffected/goaffected.go:65 |
| d0738:AC6: none | .trackers/z-nile/issues/active/d0738/d0738.md:240-241 | .trackers/z-nile/issues/active/d0738/check.sh:63 (no Judged criteria) | z-nile/go/internal/boundcmd/mainfence.go:1 (no Judged criteria) |
| d0738:AC7: none | .trackers/z-nile/issues/active/d0738/d0738.md:243-244 | .trackers/z-nile/issues/active/d0738/check.sh:63 (no Observed criteria) | z-nile/go/internal/boundcmd/mainfence.go:1 (no Observed criteria) |

## Source files

| file | claims |
|---|---|
| .agents/hooks.json | d0738:P1, d0738:AC2 |
| .claude/settings.json | d0738:P1, d0738:AC2 |
| scripts/hooks/pre-edit.sh | d0738:P1, d0738:AC2 |
| z-nile/bin/git | d0738:P1, d0738:AC4 |
| z-nile/go/cmd/zn/main.go | d0738:P1, d0738:AC2, d0738:AC4 |
| z-nile/go/internal/boundcmd/boundcmd.go | d0738:P1, d0738:AC3 |
| z-nile/go/internal/boundcmd/mainfence.go | d0738:P1, d0738:AC2, d0738:AC3, d0738:AC4 |
| z-nile/go/internal/boundcmd/mainfence_test.go | d0738:AC2, d0738:AC3, d0738:AC5 |
| z-nile/go/internal/boundcmd/split.go | d0738:P1, d0738:AC3 |
| z-nile/go/internal/cmd/dispatch/step.go | d0738:P1, d0738:AC1 |
| z-nile/go/internal/cmd/dispatch/step_test.go | d0738:AC1, d0738:AC5 |
| z-nile/go/internal/cmd/guardbash/guardbash.go | d0738:P1, d0738:AC3 |
| z-nile/go/internal/cmd/guardutil/mainfence.go | d0738:P1, d0738:AC2, d0738:AC3, d0738:AC4 |
| z-nile/go/internal/cmd/guardutil/mainfence_test.go | d0738:AC2, d0738:AC3, d0738:AC4, d0738:AC5 |
| z-nile/go/internal/cmd/hook/hook.go | d0738:P1, d0738:AC2 |
| z-nile/go/internal/cmd/hook/preedit.go | d0738:P1, d0738:AC2 |
| z-nile/go/internal/cmd/hook/preedit_test.go | d0738:AC2, d0738:AC5 |
| z-nile/go/internal/cmd/wrap/wrap.go | d0738:P1, d0738:AC4 |
| z-nile/go/internal/cmd/wrap/wrap_test.go | d0738:AC4, d0738:AC5 |
| z-nile/go/internal/dispatch/dispatch_test.go | d0738:AC1, d0738:AC5 |
| z-nile/go/internal/dispatch/prompt.go | d0738:P1, d0738:AC1 |
| z-nile/go/internal/gitx/native.go | d0738:AC4, d0738:AC5 |
| z-nile/go/internal/gitx/native_test.go | d0738:AC4, d0738:AC5 |
| z-nile/go/internal/goaffected/goaffected.go | d0738:AC4, d0738:AC5 |
| z-nile/tests/lib/cachepaths.luau | d0738:AC2, d0738:AC5 |
