# Trace: R0435

Commit: 6b5c340017b3e33d8cfebe9c5756260bfc8e5931

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0727:P1: Throughput-maximizing fan-out z-work: eagerly descend the ticket tree, fan out designs in parallel, batch-raft into cohesive rafts, and execute independent rafts in parallel | .trackers/z-nile/issues/active/f0727/f0727.md:22-48 (initial capture revised in 3511b5aa05 moving automatic multi-ticket rafting into Non-goals, approved by Phil Bergen) | .trackers/z-nile/issues/active/f0727/check.sh:43-46 | z-nile/go/internal/cmd/work/fanout.go:282-566, z-nile/go/internal/cmd/work/fanout_run.go:147-237, z-nile/go/internal/cmd/work/cmd.go:205-355 |
| f0727:AC1: `zn work fanout --dry-run --json` fans out unblocked, unclaimed `idea` and `design` issues without open `questions.md`, respects `--concurrency`, and obeys existing model routing. | .trackers/z-nile/issues/active/f0727/f0727.md:141-155 | .trackers/z-nile/issues/active/f0727/check.sh:43 | z-nile/go/internal/cmd/work/fanout.go:484-557, z-nile/go/internal/cmd/work/cmd.go:205-294, z-nile/go/internal/cmd/work/work.go:142, z-nile/go/internal/cmd/work/workread.go:1278, z-nile/go/internal/cmd/work/hot.go:450 |
| f0727:AC2: `zn work fanout` plans and runs disjoint ready rafts concurrently while excluding overlapping, mixed-convention, unknown-path, and unapproved-upstream rafts (including active `--on`). | .trackers/z-nile/issues/active/f0727/f0727.md:94-140 | .trackers/z-nile/issues/active/f0727/check.sh:44 | z-nile/go/internal/cmd/work/fanout.go:80-171, z-nile/go/internal/cmd/work/fanout.go:242-267, z-nile/go/internal/cmd/work/fanout.go:329-481, z-nile/go/internal/cmd/work/fanout_run.go:147-237 |
| f0727:AC3: Per-item stops (`questions.md`, `pending approval`, `failing check.sh`) isolate the stopped item and its transitive dependents across waves while unrelated items complete. | .trackers/z-nile/issues/active/f0727/f0727.md:101-106, .trackers/z-nile/issues/active/f0727/f0727.md:164-196 | .trackers/z-nile/issues/active/f0727/check.sh:45 | z-nile/go/internal/cmd/work/fanout.go:173-239, z-nile/go/internal/cmd/work/fanout.go:293-327, z-nile/go/internal/cmd/work/fanout_run.go:55-237, z-nile/go/internal/cmd/work/workread.go:723, z-nile/go/internal/cmd/work/hot.go:409 |
| f0727:AC4: `z-nile/skills/z-work/SKILL.md` (and embedded `z-work.md`), `z-nile/skills/zz-rules/SKILL.md`, and `AGENTS.md` defer to the `zn work` pull-loop (`c0253`, `./zn work fanout`) as the single orchestration contract. | .trackers/z-nile/issues/active/f0727/f0727.md:240-243 | .trackers/z-nile/issues/active/f0727/check.sh:46 | z-nile/go/cmd/zn/main.go:159-160, z-nile/go/internal/cmd/stateutil/render.go:128-129, z-nile/go/internal/cmd/work/cmd.go:27 |
| f0727:AC5: Go hygiene (`gofmt`, `go vet`, `sigguard`, `work`/`modtest`/`goaffected`/`handoff`) and promoted `c0692` doc acceptance test pass. | .trackers/z-nile/issues/active/f0727/f0727.md:364 | .trackers/z-nile/issues/active/f0727/check.sh:47 | z-nile/go/internal/cmd/work/fanout_test.go:1-898, z-nile/go/internal/cmd/work/hot_parity_test.go:145-413, z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt:33 |
| f0727:AC6: none | .trackers/z-nile/issues/active/f0727/f0727.md:376-377 (Judged section is none) | .trackers/z-nile/issues/active/f0727/check.sh:47 | z-nile/go/internal/cmd/work/fanout.go:1-14 |
| f0727:AC7: none | .trackers/z-nile/issues/active/f0727/f0727.md:379-380 (Observed section is none) | .trackers/z-nile/issues/active/f0727/check.sh:47 | z-nile/go/internal/cmd/work/fanout.go:1-14 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0727:AC4, f0727:AC5 |
| z-nile/go/internal/cmd/stateutil/render.go | f0727:AC4, f0727:AC5 |
| z-nile/go/internal/cmd/work/cmd.go | f0727:P1, f0727:AC1, f0727:AC2, f0727:AC3, f0727:AC4, f0727:AC5 |
| z-nile/go/internal/cmd/work/fanout.go | f0727:P1, f0727:AC1, f0727:AC2, f0727:AC3, f0727:AC5, f0727:AC6, f0727:AC7 |
| z-nile/go/internal/cmd/work/fanout_run.go | f0727:P1, f0727:AC2, f0727:AC3, f0727:AC5 |
| z-nile/go/internal/cmd/work/fanout_test.go | f0727:AC1, f0727:AC2, f0727:AC3, f0727:AC5 |
| z-nile/go/internal/cmd/work/hot.go | f0727:AC1, f0727:AC3, f0727:AC5 |
| z-nile/go/internal/cmd/work/hot_parity_test.go | f0727:AC1, f0727:AC3, f0727:AC5 |
| z-nile/go/internal/cmd/work/work.go | f0727:AC1, f0727:AC3, f0727:AC5 |
| z-nile/go/internal/cmd/work/workread.go | f0727:AC1, f0727:AC3, f0727:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt | f0727:AC4, f0727:AC5 |
