# Trace: R0479

Commit: 998b565aa4d7bc5db5a0e898f3c089e2925cf672

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0725:P1: f0533's design writes each night's dream only to the ignored local file `.cache/dream/<YYYY-MM-DD>.md` and records no spend row, so nothing from a dream run reaches Git and its cost goes unrecorded. |  |  |  |
| f0725:S1: Each nightly dream run commits its output as a Markdown file under a tracked path and appends a spend row recording the measures ticket spend records (added and removed lines, minutes, tokens, record count) plus energy and dollar cost, so dream runs are tracked the same way as tickets. |  |  |  |
| f0725:AC1: First `./zn dream` run creates orphan root commit on `refs/heads/dream-log` with `z-nile/dream/<YYYY-MM-DD>.md` and `z-nile/dream/spend.tsv`, leaves `main`/`HEAD`/index/working tree and ticket spend ledgers untouched |  |  |  |
| f0725:AC2: Same-day rerun replaces `z-nile/dream/<YYYY-MM-DD>.md`, preserves earlier days, appends a new row to `z-nile/dream/spend.tsv`, and records exact `added`/`removed` line diff counts |  |  |  |
| f0725:AC3: `z-nile/dream/spend.tsv` uses the 14-column header with no `energy` column, sets `records=1`, records `wall`/`minutes`, and marks absent model metrics (`tokens`, `cpu`, `ai`, `cost_usd`, `test`) in `unmeasured` |  |  |  |
| f0725:AC4: When the audit model step emits `total_cost_usd`/`cost_usd` (with `Pricing: nil`), `spend.tsv` records `cost_usd`, `tokens`, `model`, `cpu`, and `ai`; when no cost is emitted, `cost_usd` is empty and marked `unmeasured` |  |  |  |
| f0725:AC5: Committed `dream-log` Markdown redacts any `claude/`-sourced taste candidate text (no canary transcript text reaches `dream-log`) while keeping `rework.md`-only candidates verbatim and leaving `.cache/dream/<YYYY-MM-DD>.md` unredacted |  |  |  |
| f0725:AC6: `commitArtifact` refuses cleanly when `refs/heads/dream-log` is checked out in a worktree, refuses malformed `spend.tsv`, and when offline/push-fails prints a warning on stderr and exits `0` keeping the local commit |  |  |  |
| f0725:AC7: `z-nile/skills/zz-rules/SKILL.md` documents `refs/heads/dream-log` in Worktrees rule 1 and the `dream` table row |  |  |  |
| f0725:AC8: none |  |  |  |
| f0725:AC9: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dream/artifact.go |  |
| z-nile/go/internal/cmd/dream/artifact_test.go |  |
| z-nile/go/internal/cmd/dream/dream.go |  |
| z-nile/go/internal/dream/artifact.go |  |
| z-nile/go/internal/dream/artifact_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
