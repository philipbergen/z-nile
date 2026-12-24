# Trace: R0451

Commit: 0ca367efc15cd84ce204d88898a137086993d34f

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0597:P1: Committed tributary plan files plus zn plan write API and work/board/dispatch readers so every harness shares one delivery order | .trackers/z-nile/issues/active/f0597/f0597.md:35-162 | .trackers/z-nile/issues/active/f0597/check.sh:39-44 | z-nile/go/internal/tributaryplan/plan.go:98, z-nile/go/internal/tributaryplan/rank.go:17, z-nile/go/internal/cmd/plan/plan.go:34, z-nile/go/internal/cmd/work/workwalk.go:737, z-nile/go/internal/cmd/board/collect.go:341, z-nile/go/internal/cmd/dispatch/cmd.go:246 |
| f0597:AC1: `./zn plan` manages `.trackers/<project>/plans/<tributary>.toml`: `set`, `add` (default append, `--before`, `--after`), `remove`, `move` (`--before`, `--after`, `--top`, `--bottom`), and `show` (`--json` and plain text) create and update the canonical TOML `order = [...]` list, and reject unknown tributaries, invalid/duplicate IDs, missing anchors, unknown keys, and missing IDs on `add`/`set` with exit 1 naming the file or rule. | .trackers/z-nile/issues/active/f0597/f0597.md:42-112 | .trackers/z-nile/issues/active/f0597/check.sh:39 | z-nile/go/internal/cmd/plan/plan.go:34, z-nile/go/internal/tributaryplan/plan.go:98, z-nile/go/internal/tributaryplan/mutate.go:9 |
| f0597:AC2: `./zn plan check` and `./zn audit` succeed on missing plans, empty plans, and plans containing `done` or `closed` IDs (skipping them), and fail with exit 1 naming the ID/file when a plan lists an ID not in the tracker, references an undefined tributary, or has malformed TOML / schema errors. | .trackers/z-nile/issues/active/f0597/f0597.md:81, .trackers/z-nile/issues/active/f0597/f0597.md:107-117 | .trackers/z-nile/issues/active/f0597/check.sh:40 | z-nile/go/internal/cmd/plan/plan.go:316, z-nile/go/internal/cmd/audit/audit.go:849, z-nile/go/internal/tributaryplan/plan.go:98 |
| f0597:AC3: `./zn work next <tributary>` and `./zn board` (`flow.tributaryEligible` / `flow.tributaryBands`) rank the tributary's units with the same rule (`tributaryplan.Rank`): listed eligible units come first in list order, unlisted eligible units follow by `(band asc, unblocks desc, id asc)`, blocked and claimed units are filtered out before ranking even when listed earlier, and a raftless issue that unblocks more beats a raft when unlisted (even with an empty plan). | .trackers/z-nile/issues/active/f0597/f0597.md:78-79, .trackers/z-nile/issues/active/f0597/f0597.md:118-146 | .trackers/z-nile/issues/active/f0597/check.sh:41 | z-nile/go/internal/tributaryplan/rank.go:17, z-nile/go/internal/cmd/board/collect.go:341, z-nile/go/internal/cmd/work/workwalk.go:737, z-nile/templates/board.html:218 |
| f0597:AC4: CLI capability filtering in `./zn work next <tributary>` excludes units the running CLI cannot deliver while `./zn board` applies no CLI filter, so the first unit `work next` offers equals the first unit in the board's tributary ranking among those the CLI may do. | .trackers/z-nile/issues/active/f0597/f0597.md:83, .trackers/z-nile/issues/active/f0597/f0597.md:136-146 | .trackers/z-nile/issues/active/f0597/check.sh:42 | z-nile/go/internal/cmd/work/workwalk.go:757, z-nile/go/internal/cmd/board/collect.go:364 |
| f0597:AC5: `./zn dispatch <tributary> --dry-run` picks the same first eligible unit as `./zn work next <tributary>` (respecting the committed plan, eligibility filters, and `--cli` filter) without writing dispatch state or launching a worker. | .trackers/z-nile/issues/active/f0597/f0597.md:83-84, .trackers/z-nile/issues/active/f0597/f0597.md:147-162 | .trackers/z-nile/issues/active/f0597/check.sh:43 | z-nile/go/internal/cmd/dispatch/cmd.go:246, z-nile/go/internal/cmd/work/workwalk.go:737 |
| f0597:AC6: `./zn plan` is registered sorted in `nativeGoCommands` (with `TestNativeGoCommands` passing), `publish.ValidateChanges` validates and accepts `<root>/plans/<tributary>.toml` via `ValidatePlan` while failing closed on nil validator, CRLF, and mode `100755`, and `tributaryplan`, `publish`, and `cmd/plan` pass `gofmt -l`, `go vet`, and `go test`. | .trackers/z-nile/issues/active/f0597/f0597.md:82, .trackers/z-nile/issues/active/f0597/f0597.md:86-95 | .trackers/z-nile/issues/active/f0597/check.sh:44 | z-nile/go/cmd/zn/commands.go:48, z-nile/go/cmd/zn/wave_d1.go:53, z-nile/go/internal/publish/guard.go:166, z-nile/go/internal/publish/guard.go:732 |
| f0597:AC7: none | .trackers/z-nile/issues/active/f0597/f0597.md:279-280 (vacuous, empty Judged section) | .trackers/z-nile/issues/active/f0597/check.sh:39 (vacuous, not a criterion) | z-nile/go/internal/tributaryplan/plan.go:1 (vacuous, empty Judged section) |
| f0597:AC8: none | .trackers/z-nile/issues/active/f0597/f0597.md:282-283 (vacuous, empty Observed section) | .trackers/z-nile/issues/active/f0597/check.sh:39 (vacuous, not a criterion) | z-nile/go/internal/tributaryplan/plan.go:1 (vacuous, empty Observed section) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0597:P1, f0597:AC6 |
| z-nile/go/cmd/zn/commands_test.go | f0597:AC6 |
| z-nile/go/cmd/zn/main.go | f0597:P1, f0597:AC1, f0597:AC6 |
| z-nile/go/cmd/zn/wave_d1.go | f0597:P1, f0597:AC1, f0597:AC6 |
| z-nile/go/internal/cmd/audit/audit.go | f0597:P1, f0597:AC2 |
| z-nile/go/internal/cmd/audit/plan_test.go | f0597:AC2 |
| z-nile/go/internal/cmd/board/collect.go | f0597:P1, f0597:AC3, f0597:AC4 |
| z-nile/go/internal/cmd/board/model.go | f0597:P1, f0597:AC3 |
| z-nile/go/internal/cmd/board/plan_test.go | f0597:AC3, f0597:AC4 |
| z-nile/go/internal/cmd/board/read.go | f0597:P1, f0597:AC3 |
| z-nile/go/internal/cmd/deliveryutil/treehash.go | f0597:P1, f0597:AC6 |
| z-nile/go/internal/cmd/dispatch/cmd.go | f0597:P1, f0597:AC5 |
| z-nile/go/internal/cmd/dispatch/theme_test.go | f0597:AC5 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0597:AC6 |
| z-nile/go/internal/cmd/plan/plan.go | f0597:P1, f0597:AC1, f0597:AC2, f0597:AC6 |
| z-nile/go/internal/cmd/plan/plan_test.go | f0597:AC1, f0597:AC2, f0597:AC6 |
| z-nile/go/internal/cmd/work/cmd.go | f0597:P1, f0597:AC3, f0597:AC4 |
| z-nile/go/internal/cmd/work/hot.go | f0597:P1, f0597:AC3 |
| z-nile/go/internal/cmd/work/plan_test.go | f0597:AC3, f0597:AC4 |
| z-nile/go/internal/cmd/work/work.go | f0597:P1, f0597:AC3 |
| z-nile/go/internal/cmd/work/workread.go | f0597:P1, f0597:AC3 |
| z-nile/go/internal/cmd/work/workwalk.go | f0597:P1, f0597:AC3, f0597:AC4, f0597:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-board__out.txt | f0597:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt | f0597:AC5 |
| z-nile/go/internal/proofcache/donevalidate.go | f0597:P1, f0597:AC6 |
| z-nile/go/internal/proofcache/donevalidate_test.go | f0597:AC6 |
| z-nile/go/internal/publish/guard.go | f0597:P1, f0597:AC6 |
| z-nile/go/internal/publish/plan_test.go | f0597:AC6 |
| z-nile/go/internal/tributaryplan/mutate.go | f0597:P1, f0597:AC1 |
| z-nile/go/internal/tributaryplan/plan.go | f0597:P1, f0597:AC1, f0597:AC2, f0597:AC6 |
| z-nile/go/internal/tributaryplan/plan_test.go | f0597:AC1, f0597:AC2, f0597:AC3 |
| z-nile/go/internal/tributaryplan/rank.go | f0597:P1, f0597:AC3, f0597:AC4, f0597:AC5 |
| z-nile/templates/board.html | f0597:P1, f0597:AC3 |
