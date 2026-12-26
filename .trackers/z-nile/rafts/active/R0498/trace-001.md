# Trace: R0498

Commit: e1fad3427ce1e9d6b855c17007aa38362cdc56a1

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0359:P1: The dispatcher's prep and raft gates (auto_merge in .models.toml) merge a PR on CI green plus the tracker-state shape, and CI (.github/workflows/deploy.yml) runs no gate, so a prep whose issue folder fails the full gate's format or lint stage (stylua --check, selene over every .tracker) lands on main and turns z-nile's static stages red for every later land, done and full gate; c0292's prep (E3, 2026-11-15) found three such dispatched prep PRs open, green and mergeable: #397 (c0230, stylua), #399 (c0301, stylua) and #408 (f0339, stylua and selene). The gate a dispatched merge passes must run at least the static stages over the PR's changed item folders, or refuse it. |  |  |  |
| c0359:AC1: `.github/workflows/static.yml` is valid YAML running `stylua --check` and `selene --quiet` over changed `.luau` files (`HEAD^1..HEAD` on merge commits, else `merge-base..HEAD`; all tracked `.luau` files on `workflow_dispatch` or `stylua.toml`/`selene.toml` change) under `set -euo pipefail`, on `pull_request` (`opened`, `synchronize`, `reopened`, `ready_for_review`) and `workflow_dispatch`, with `permissions: contents: read`, `z-nile/setup.sh --tools`, no `continue-on-error` or `// true`, and leaves `.github/workflows/deploy.yml` unchanged. |  |  |  |
| c0359:AC2: `stagegate.CheckLuau` enforces `stylua --check` and `selene --quiet` (warnings included) on added/modified `.luau` entries, skips deleted and non-`.luau` entries, fails closed on unreadable blobs or missing `stylua`/`selene`, and `stagegate.Gate.static` delegates to it. |  |  |  |
| c0359:AC3: `(*dispatcher).judgePR` enforces `stagegate.CheckLuau` on both `dispatch.GatePrep` and `dispatch.GateRaft` PRs (both `stylua` and `selene`), allows clean and deleted `.luau` files, fails closed when `diff-tree` or a tool fails, and still reaches `(*dispatcher).backstop` / `stagegate.Audit`. |  |  |  |
| c0359:AC4: `z-nile/skills/zz-rules/SKILL.md` records under `## Landing a change` that CI green is not the gate and that whoever merges by hand first runs `stylua --check` and `selene --quiet` over the PR head's changed `.luau` files (using `origin/main...HEAD` in the PR worktree), citing `2026-11-15` (`#397`, `#399`, `#408`, `#417`, `#433`) and `c0292` `E3`, while preserving `c0172/merge.spec.luau` and `c0152/docs_test.go`. |  |  |  |
| c0359:AC5: Pinned overridden `z-nile/tests/acceptance/c0172/deploy.spec.luau`, `z-nile/tests/acceptance/c0172/merge.spec.luau`, `z-nile/tests/acceptance/d0696/ac4_hygiene_test.go`, `go vet ./...`, `cmd/sigguard`, `go test ./internal/cmd/stagegate ./internal/cmd/dispatch`, and `./zn lessons --check` all pass. |  |  |  |
| c0359:AC6: none |  |  |  |
| c0359:AC7: OC1: Owner enables `static` as a required status check on `~DEFAULT_BRANCH` (`main`) in `philipbergen/z-nile`'s GitHub ruleset (alongside existing `no-force` ruleset `24154428`) via GitHub Settings → Rules → Rulesets (or `gh api` with admin credentials). Confirm via `gh api repos/philipbergen/z-nile/rulesets` that `static` is required on `main` and blocks both `gh pr merge` and the GitHub merge button while failing or pending. |  |  |  |

## Source files

| file | claims |
|---|---|
| .github/workflows/static.yml |  |
| z-nile/go/internal/cmd/dispatch/gate.go |  |
| z-nile/go/internal/cmd/dispatch/gate_test.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go |  |
