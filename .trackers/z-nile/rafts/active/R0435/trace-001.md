# Trace: R0435

Commit: 6b5c340017b3e33d8cfebe9c5756260bfc8e5931

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0727:P1: Throughput-maximizing fan-out z-work: eagerly descend the ticket tree, fan out designs in parallel, batch-raft into cohesive rafts, and execute independent rafts in parallel |  |  |  |
| f0727:AC1: `zn work fanout --dry-run --json` fans out unblocked, unclaimed `idea` and `design` issues without open `questions.md`, respects `--concurrency`, and obeys existing model routing. |  |  |  |
| f0727:AC2: `zn work fanout` plans and runs disjoint ready rafts concurrently while excluding overlapping, mixed-convention, unknown-path, and unapproved-upstream rafts (including active `--on`). |  |  |  |
| f0727:AC3: Per-item stops (`questions.md`, `pending approval`, `failing check.sh`) isolate the stopped item and its transitive dependents across waves while unrelated items complete. |  |  |  |
| f0727:AC4: `z-nile/skills/z-work/SKILL.md` (and embedded `z-work.md`), `z-nile/skills/zz-rules/SKILL.md`, and `AGENTS.md` defer to the `zn work` pull-loop (`c0253`, `./zn work fanout`) as the single orchestration contract. |  |  |  |
| f0727:AC5: Go hygiene (`gofmt`, `go vet`, `sigguard`, `work`/`modtest`/`goaffected`/`handoff`) and promoted `c0692` doc acceptance test pass. |  |  |  |
| f0727:AC6: none |  |  |  |
| f0727:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/cmd/work/cmd.go |  |
| z-nile/go/internal/cmd/work/fanout.go |  |
| z-nile/go/internal/cmd/work/fanout_run.go |  |
| z-nile/go/internal/cmd/work/fanout_test.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/hot_parity_test.go |  |
| z-nile/go/internal/cmd/work/work.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt |  |
