# Trace: R0488

Commit: 9c7f67775f2b4e73042568cec17dcd7c24d5e854

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0776:P1: `./zn audit` on `origin/main` fails at `z-nile/go/internal/cmd/audit/audit.go:845` because `.trackers/z-nile/rafts/done/R0414/R0414.md` carries the retired tributary `fixes-and-wording` copied verbatim from `d0587` by `z-nile/go/internal/cmd/ready/ready.go:337-338` without validating against `tributaries.toml`. | .trackers/z-nile/issues/active/d0776/d0776.md:44 | .trackers/z-nile/issues/active/d0776/check.sh:64 | z-nile/go/internal/cmd/ready/ready.go:625 |
| d0776:S1: Update `z-nile/go/internal/cmd/ready/ready.go` so single-issue ready validates the member's `tributary` against the project's `tributaries.toml` via `query.CheckTributaryUnit` and refuses undefined names before claiming, failing closed when `tributaries.toml` defines tributaries. | .trackers/z-nile/issues/active/d0776/d0776.md:62 | .trackers/z-nile/issues/active/d0776/check.sh:64 | z-nile/go/internal/cmd/ready/ready.go:128 |
| d0776:S2: Change the `tributary` field on `.trackers/z-nile/rafts/done/R0414/R0414.md` and `.trackers/z-nile/issues/done/d0587/d0587.md` from `fixes-and-wording` to `gate` so `./zn audit` passes for `R0414`. | .trackers/z-nile/issues/active/d0776/d0776.md:92 | .trackers/z-nile/issues/active/d0776/check.sh:65 | z-nile/go/internal/cmd/ready/ready.go:625 (data fix in R0414.md and d0587.md) |
| d0776:AC1: ./zn ready <issue-id> refuses a prepared unrafted issue with an undefined tributary, invalid tributaries.toml, or missing tributaries.toml with a non-empty tributary without advancing origin/main, and readies issues with a defined or empty tributary | .trackers/z-nile/issues/active/d0776/d0776.md:62 | .trackers/z-nile/issues/active/d0776/check.sh:64 | z-nile/go/internal/cmd/ready/ready.go:257 |
| d0776:AC2: .trackers/z-nile/rafts/done/R0414/R0414.md and .trackers/z-nile/issues/done/d0587/d0587.md carry tributary: gate and ./zn audit reports no tributaries error for R0414 | .trackers/z-nile/issues/active/d0776/d0776.md:92 | .trackers/z-nile/issues/active/d0776/check.sh:65 | z-nile/go/internal/cmd/ready/ready.go:625 (data fix in R0414.md and d0587.md) |
| d0776:AC3: Go hygiene passes (gofmt, vet, sigguard, and ready package unit tests) | .trackers/z-nile/issues/active/d0776/d0776.md:95 | .trackers/z-nile/issues/active/d0776/check.sh:66 | z-nile/go/internal/cmd/ready/ready_test.go:472 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/budget/budget_test.go | d0776:AC1 |
| z-nile/go/internal/cmd/ready/ready.go | d0776:P1, d0776:S1, d0776:S2, d0776:AC1, d0776:AC2 |
| z-nile/go/internal/cmd/ready/ready_test.go | d0776:S1, d0776:AC1, d0776:AC3 |
