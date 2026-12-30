# Trace: R0595

Commit: 7098f79833b79cac255a38d0abf142041c588b17

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0855:P1: roundStep rebases minRound on scope-decision reopens so c0161 does not deadlock reopened risky tickets |  |  |  |
| d0855:AC1: A `risk: risky` issue on `origin/main` with 3 legacy `design-review-001..003.md` files (no `Design record:`) reopened by a `design: ready` → `design: draft` commit without `rework.md` reports `round 4 of at most 6` via `zn rounds <id> --kind design`, dispatches and files `design-review-004.md` (quoting `Design record:`) as epoch round 1 without referencing `design-review-003.md`, preserves all 3 legacy reviews, and passes `zn status <id> prepared`. |  |  |  |
| d0855:AC2: An un-reopened `risk: risky` issue on `origin/main` with 3 `design-review-001..003.md` files and `design: draft` (no `ready` → `draft` transition and no `rework.md` `design` entry) stays settled at round 3 of 3 and `zn dispatch zz-review <id> --mode design` refuses round 4 without invoking the CLI. |  |  |  |
| d0855:AC3: The reopen epoch stays pinned to the reopen commit (after round 4 is committed with `design: draft`, `zn rounds` reports `run design review round 5 of at most 6`; after rounds 4–6 are committed with `design: draft` and no new reopen, `zn rounds` reports `settled at the maximum (round 6 of 6)`), and a second `design: ready` → `design: draft` reopen after round 6 rebases again to `round 7 of at most 9`. |  |  |  |
| d0855:AC4: A `rework.md` `design`-stage reopen shares the same pinned epoch (starts at `round 4 of at most 6` and settles at `settled at the maximum (round 6 of 6)` after rounds 4–6 without `W2`), while `c0161` still refuses `zn status <id> prepared` when the newest review lacks `Design record: <hash>`. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dispatch/reopen_test.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/query/rounds.go |  |
| z-nile/go/internal/cmd/query/rounds_test.go |  |
| z-nile/go/internal/trackerfmt/rework.go |  |
| z-nile/go/internal/trackerfmt/rounds.go |  |
| z-nile/go/internal/trackerfmt/rounds_test.go |  |
