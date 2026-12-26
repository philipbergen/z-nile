# Review 003: c0359 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0359` (base `3a3a02bee1056b5caa4eb66199d2fa3b8f539972`, `design-review-002.md`, `design-refute-002.md`, `harvest.md`, `c0359.md`, `check.sh`, `acceptance/ac1_static_workflow_test.go`, `acceptance/ac2_stagegate_checkluau_test.go`); repo `HEAD` `7cf625289625150354ed3b1bf0d2b13a88879187` (`z-nile/go/internal/cmd/stagegate/stagegate.go`, `.github/workflows/deploy.yml`).

Round 2 resolution:
- F1 (`ac1_static_workflow_test.go` `step.If`, `fetch-depth`, `step.Env`, `GIT_CEILING_DIRECTORIES`): fixed. Verified `strings.TrimSpace(step.If) != ""` rejects step-level string `if:` (and YAML boolean `if: false` fails JSON unmarshal into `string`), `depth, ok := step.With["fetch-depth"].(float64); ok && depth == 0` enforces numeric `0`, `c0359CleanEnv` retains `GIT_CEILING_DIRECTORIES`, and `c0359RunCheckScript` forwards `checkStep.Env` with `${{ ... }}` expansion alongside `step.Run`. Spot-checked `TestC0359AC1_StaticWorkflow` against a `step.env:`-style stub workflow in `.cache/.tmp/` (7/7 subtests passed) and confirmed `gofmt -l acceptance/` is empty.
- F2 (`ac2_stagegate_checkluau_test.go` AST `else if` gap): fixed. Split into an independent `if fn.Name.Name != "CheckLuau"` block so `(Gate).static` is checked for both calling `CheckLuau` and not containing direct `"stylua"`/`"selene"` string literals; confirmed no other function in `stagegate.go` holds those literals.
- `harvest.md`: covers `design-review-002` F1 and F2 with matching `erred`/`upstream` attribution.

No findings remain.

Verdict: approve
