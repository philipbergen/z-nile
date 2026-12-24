# Trace: R0420

Commit: 79234b8b3937ac34867fc794de26d61eb731e1ae

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0730:P1: Command and skill to render all open dispatch questions.md and review open items as a clean hierarchical Q/A map with sub-bullets | .trackers/z-nile/issues/active/f0730/f0730.md:21 | .trackers/z-nile/issues/active/f0730/check.sh:27 | z-nile/go/internal/cmd/questions/questions.go:34 |
| f0730:AC1: `zn questions` is registered in `nativeGoCommands`, `waveB3` (`readOnly: true`), and `usage`; `--help` exits 0 printing usage, and invalid flags or unexpected args exit 2 naming the offending argument. | .trackers/z-nile/issues/active/f0730/f0730.md:89 | .trackers/z-nile/issues/active/f0730/check.sh:27 | z-nile/go/cmd/zn/commands.go:53 |
| f0730:AC2: `zn questions` aggregates open dispatch `questions.md` files (including headingless prose) and unruled `## Open to the human` bullets into one markdown view numbered `Q1..QN` with indented option sub-bullets, `- Recommendation:`, and `- Reply:`, excluding stale `done/`/`retired/`/`closed` dispatch files and ruled/guessed bullets. | .trackers/z-nile/issues/active/f0730/f0730.md:42 | .trackers/z-nile/issues/active/f0730/check.sh:28 | z-nile/go/internal/questions/questions.go:105 |
| f0730:AC3: `--all` includes stale `done/`/`retired/`/`closed` dispatch files labeled with `[stale: <reason>]`, and `--project <name>` restricts output to that project (emitting `Open: 0` and `No open questions.` with exit 0 when empty). | .trackers/z-nile/issues/active/f0730/f0730.md:79 | .trackers/z-nile/issues/active/f0730/check.sh:29 | z-nile/go/internal/cmd/questions/questions.go:219 |
| f0730:AC4: Recommended closes are surfaced in `## Recommended closes` and tagged `[recommended close]` on their `### Q<n>` heading without misclassifying unrelated close phrasing (`close the gap`, `close the loop`, `close the PR`). | .trackers/z-nile/issues/active/f0730/f0730.md:61 | .trackers/z-nile/issues/active/f0730/check.sh:30 | z-nile/go/internal/questions/questions.go:434 |
| f0730:AC5: `zn questions` is strictly read-only and offline, resolves `.cache/dispatch/` from the main checkout root when run inside a linked worktree, and adds no new skill. | .trackers/z-nile/issues/active/f0730/f0730.md:82 | .trackers/z-nile/issues/active/f0730/check.sh:31 | z-nile/go/internal/cmd/questions/questions.go:91 |
| f0730:AC6: none | .trackers/z-nile/issues/active/f0730/f0730.md:178 | .trackers/z-nile/issues/active/f0730/check.sh:27 | z-nile/go/internal/cmd/questions/questions.go:34 |
| f0730:AC7: none | .trackers/z-nile/issues/active/f0730/f0730.md:181 | .trackers/z-nile/issues/active/f0730/check.sh:27 | z-nile/go/internal/cmd/questions/questions.go:34 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0730:AC1 |
| z-nile/go/cmd/zn/commands_test.go | f0730:AC1 |
| z-nile/go/cmd/zn/main.go | f0730:AC1 |
| z-nile/go/cmd/zn/wave_b3.go | f0730:AC1, f0730:AC5 |
| z-nile/go/cmd/zn/wave_b3_test.go | f0730:AC1 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0730:AC1 |
| z-nile/go/internal/cmd/questions/questions.go | f0730:P1, f0730:AC1, f0730:AC2, f0730:AC3, f0730:AC5 |
| z-nile/go/internal/cmd/questions/questions_test.go | f0730:AC1, f0730:AC2, f0730:AC3, f0730:AC5 |
| z-nile/go/internal/questions/questions.go | f0730:P1, f0730:AC2, f0730:AC3, f0730:AC4 |
| z-nile/go/internal/questions/questions_test.go | f0730:AC2, f0730:AC3, f0730:AC4 |
| z-nile/go/internal/trackerfmt/rounds.go | f0730:AC2 |
