# Trace: R0451

Commit: d134556b77554ac2b94baba21df7f3690309feeb

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0597:P1: Committed tributary plan files plus zn plan write API and work/board/dispatch readers so every harness shares one delivery order |  |  |  |
| f0597:AC1: `./zn plan` manages `.trackers/<project>/plans/<tributary>.toml`: `set`, `add` (default append, `--before`, `--after`), `remove`, `move` (`--before`, `--after`, `--top`, `--bottom`), and `show` (`--json` and plain text) create and update the canonical TOML `order = [...]` list, and reject unknown tributaries, invalid/duplicate IDs, missing anchors, unknown keys, and missing IDs on `add`/`set` with exit 1 naming the file or rule. |  |  |  |
| f0597:AC2: `./zn plan check` and `./zn audit` succeed on missing plans, empty plans, and plans containing `done` or `closed` IDs (skipping them), and fail with exit 1 naming the ID/file when a plan lists an ID not in the tracker, references an undefined tributary, or has malformed TOML / schema errors. |  |  |  |
| f0597:AC3: `./zn work next <tributary>` and `./zn board` (`flow.tributaryEligible` / `flow.tributaryBands`) rank the tributary's units with the same rule (`tributaryplan.Rank`): listed eligible units come first in list order, unlisted eligible units follow by `(band asc, unblocks desc, id asc)`, blocked and claimed units are filtered out before ranking even when listed earlier, and a raftless issue that unblocks more beats a raft when unlisted (even with an empty plan). |  |  |  |
| f0597:AC4: CLI capability filtering in `./zn work next <tributary>` excludes units the running CLI cannot deliver while `./zn board` applies no CLI filter, so the first unit `work next` offers equals the first unit in the board's tributary ranking among those the CLI may do. |  |  |  |
| f0597:AC5: `./zn dispatch <tributary> --dry-run` picks the same first eligible unit as `./zn work next <tributary>` (respecting the committed plan, eligibility filters, and `--cli` filter) without writing dispatch state or launching a worker. |  |  |  |
| f0597:AC6: `./zn plan` is registered sorted in `nativeGoCommands` (with `TestNativeGoCommands` passing), `publish.ValidateChanges` validates and accepts `<root>/plans/<tributary>.toml` via `ValidatePlan` while failing closed on nil validator, CRLF, and mode `100755`, and `tributaryplan`, `publish`, and `cmd/plan` pass `gofmt -l`, `go vet`, and `go test`. |  |  |  |
| f0597:AC7: none |  |  |  |
| f0597:AC8: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_d1.go |  |
| z-nile/go/internal/cmd/audit/audit.go |  |
| z-nile/go/internal/cmd/audit/plan_test.go |  |
| z-nile/go/internal/cmd/board/collect.go |  |
| z-nile/go/internal/cmd/board/model.go |  |
| z-nile/go/internal/cmd/board/plan_test.go |  |
| z-nile/go/internal/cmd/board/read.go |  |
| z-nile/go/internal/cmd/deliveryutil/treehash.go |  |
| z-nile/go/internal/cmd/dispatch/cmd.go |  |
| z-nile/go/internal/cmd/dispatch/theme_test.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/plan/plan.go |  |
| z-nile/go/internal/cmd/plan/plan_test.go |  |
| z-nile/go/internal/cmd/work/cmd.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/plan_test.go |  |
| z-nile/go/internal/cmd/work/work.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/cmd/work/workwalk.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-board__out.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt |  |
| z-nile/go/internal/proofcache/donevalidate.go |  |
| z-nile/go/internal/proofcache/donevalidate_test.go |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/publish/plan_test.go |  |
| z-nile/go/internal/tributaryplan/mutate.go |  |
| z-nile/go/internal/tributaryplan/plan.go |  |
| z-nile/go/internal/tributaryplan/plan_test.go |  |
| z-nile/go/internal/tributaryplan/rank.go |  |
| z-nile/templates/board.html |  |
