# Trace: R0420

Commit: 946aba2d5a8dde0daaceb91a3fbeb8cce442dc27

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0730:P1: Command and skill to render all open dispatch questions.md and review open items as a clean hierarchical Q/A map with sub-bullets |  |  |  |
| f0730:AC1: `zn questions` is registered in `nativeGoCommands`, `waveB3` (`readOnly: true`), and `usage`; `--help` exits 0 printing usage, and invalid flags or unexpected args exit 2 naming the offending argument. |  |  |  |
| f0730:AC2: `zn questions` aggregates open dispatch `questions.md` files (including headingless prose) and unruled `## Open to the human` bullets into one markdown view numbered `Q1..QN` with indented option sub-bullets, `- Recommendation:`, and `- Reply:`, excluding stale `done/`/`retired/`/`closed` dispatch files and ruled/guessed bullets. |  |  |  |
| f0730:AC3: `--all` includes stale `done/`/`retired/`/`closed` dispatch files labeled with `[stale: <reason>]`, and `--project <name>` restricts output to that project (emitting `Open: 0` and `No open questions.` with exit 0 when empty). |  |  |  |
| f0730:AC4: Recommended closes are surfaced in `## Recommended closes` and tagged `[recommended close]` on their `### Q<n>` heading without misclassifying unrelated close phrasing (`close the gap`, `close the loop`, `close the PR`). |  |  |  |
| f0730:AC5: `zn questions` is strictly read-only and offline, resolves `.cache/dispatch/` from the main checkout root when run inside a linked worktree, and adds no new skill. |  |  |  |
| f0730:AC6: none |  |  |  |
| f0730:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_b3.go |  |
| z-nile/go/cmd/zn/wave_b3_test.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/questions/questions.go |  |
| z-nile/go/internal/cmd/questions/questions_test.go |  |
| z-nile/go/internal/questions/questions.go |  |
| z-nile/go/internal/questions/questions_test.go |  |
| z-nile/go/internal/trackerfmt/rounds.go |  |
