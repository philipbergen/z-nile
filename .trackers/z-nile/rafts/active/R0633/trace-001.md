# Trace: R0633

Commit: f84e9a5e2accce919aeec9a83bb47e6f7968ff89

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0251:P1: A review by the same model that wrote the work shares its blind spots. Reviews should be heterogeneous. c0117 only fixes which model reviews per CLI (Opus through `claude` or `agent`, `grok-4.7-xhigh` through `grok`). |  |  |  |
| c0251:P2: What should happen: `.models.toml` names a review pool; the dispatcher picks the first member whose model family differs from the author's recorded model and from the previous round's reviewer, so rounds rotate. Same-family review (Opus on Opus) is allowed but is only the fallback: it runs when no different-family CLI can (out of tokens or quota, CLI missing) and never blocks the chain. Every review records its model and whether it was a fallback; the board flags fallback reviews so the human can ask for a cross-model re-review. zz-review and the skills' "reviewer runs on Opus" rule change to match. |  |  |  |
| c0251:P3: Part of the z-nile vision (z-nile/README.md, section How it should work). To be delivered in the raft **R-vision** as one **stacked PR set**, one layer per ticket in this order: c0248, c0249, c0250, c0251, c0252, c0253, c0254. |  |  |  |
| c0251:S1: A `family` key per model in `.models.toml`. |  |  |  |
| c0251:S2: A pure picker over (pool, author, prior reviewers, available CLIs). |  |  |  |
| c0251:AC1: `[families]` prefix table parses, merges across layers, resolves longest matching prefix (`FamilyOf`), checks `SameFamily`, and refuses invalid shapes or duplicate prefixes across families. |  |  |  |
| c0251:AC2: Pure 3-tier review pool picker (`OrderReviewPool`) stably partitions candidates by author and prior reviewer families (Tier 1, Tier 2, Tier 3 non-exact then exact) without dropping Tier 3. |  |  |  |
| c0251:AC3: `[review] frontier` parses, merges (closer replaces whole), matches bare and `@effort` entries (`IsFrontier`), and `CheckFrontier` reports `no-frontier-review` when no review model qualifies. |  |  |  |
| c0251:AC4: `zn dispatch` proactively selects Tier 1 cross-family reviewers, prints `pool:`/`try:`/`pick:` on `--dry-run`, filters `PriorReviewers` (ignoring refutes and aborted attempts), rejects `--frontier` outside `zz-review --mode final`, allows filing an extra frontier round (`PlanFiling` with `Frontier: true`), and returns `ExitQuota` (`7`) when all frontier models hit quota. |  |  |  |
| c0251:AC5: `zn done` enforces `origin/main`'s `[review] frontier` landing quality floor over completed `>= minRound` reviews (`CompletedReviewModels` + `checkFrontierFloor`) and refuses weak/refute/aborted-only reviews with `no-frontier-review` naming the raft. |  |  |  |
| c0251:AC6: Root `.models.toml` seeds `[families]` and `[review] frontier` with the owner's lineup, `z-nile/README.md` and `z-nile/skills/zz-review/SKILL.md` are updated, and Go hygiene (`gofmt`, `go vet`, `sigguard`, touched package tests) passes. |  |  |  |
| c0251:AC7: None. |  |  |  |
| c0251:AC8: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| .models.toml |  |
| z-nile/go/internal/cmd/dispatch/chain.go |  |
| z-nile/go/internal/cmd/dispatch/cmd.go |  |
| z-nile/go/internal/cmd/dispatch/frontier_pool_test.go |  |
| z-nile/go/internal/cmd/dispatch/land.go |  |
| z-nile/go/internal/cmd/dispatch/spend.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/guardutil/families.go |  |
| z-nile/go/internal/cmd/guardutil/families_test.go |  |
| z-nile/go/internal/cmd/guardutil/frontier.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
| z-nile/go/internal/cmd/guardutil/reviewpool.go |  |
| z-nile/go/internal/cmd/guardutil/rotation.go |  |
| z-nile/go/internal/cmd/spendutil/reviewrec.go |  |
| z-nile/go/internal/cmd/spendutil/reviewrec_test.go |  |
| z-nile/go/internal/dispatch/chain.go |  |
| z-nile/go/internal/dispatch/filing.go |  |
| z-nile/go/internal/dispatch/filing_frontier_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt |  |
