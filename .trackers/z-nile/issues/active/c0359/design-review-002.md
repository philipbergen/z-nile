# Review 002: c0359 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0359` (base `3a3a02bee1056b5caa4eb66199d2fa3b8f539972`, `design-review-001.md`, `design-refute-001.md`, `harvest.md`, `c0359.md`, `guesses.md`, `check.sh`, `acceptance/ac1_static_workflow_test.go`, `acceptance/ac2_stagegate_checkluau_test.go`, `acceptance/ac3_dispatch_judgepr_test.go`, `acceptance/ac4_docs_test.go`); repo `HEAD` `7cf625289625150354ed3b1bf0d2b13a88879187` (`.github/workflows/deploy.yml`, `z-nile/tests/acceptance/c0172/deploy.spec.luau`, `z-nile/tests/acceptance/c0172/merge.spec.luau`, `z-nile/go/internal/cmd/stagegate/stagegate.go`, `z-nile/go/internal/cmd/dispatch/gate.go`, `z-nile/go/internal/gittest/gittest.go`, `z-nile/go/internal/cmd/stateutil/execenv.go`).

Round 1 resolution:
- F1 (`ac2` missing-tool env + `Gate.static` delegation + E6): fixed (see F2 below for one minor `else if` gap in the new AST check).
- F2 (R11 merge-commit diff + `ac1` YAML decode & execution): R11 fixed; the rewritten `acceptance/ac1_static_workflow_test.go` introduces the defects in F1 below.
- F3 (`c0172/deploy.spec.luau` whole-file merge-base pin): fixed (`pin_deploy_spec` matches `deploy.spec.luau` byte-for-byte on the single reviewed hunk and passes `stylua --check` and `selene --quiet`).
- F4 (`ac3` `gittest.RealGit`, `GateRaft` `selene`, 2nd `diff-tree` shim, `backstop` reachability, E6): fixed.
- F5 (`zz-rules/SKILL.md` `origin/main...HEAD` in PR worktree + `"missing CI"`): fixed.
- `harvest.md`: covers all 5 findings with matching `erred`/`upstream` attribution (`./zn lessons --uncovered` and `--unattributed` pass under `ZN_LESSONS_HARVEST=1`).

### F1 [high] Round 2's rewritten `ac1_static_workflow_test.go` ignores `step.If`, drops check-step `step.Env`, and mis-checks `fetch-depth`
Where: `.cache/plumbing/c0359/.trackers/z-nile/issues/c0359/acceptance/ac1_static_workflow_test.go:47-86,139-156,236-269`
Evidence:
1. **`step.If` bypass (`ac1_static_workflow_test.go:21,232-269`)**: `ghStep` parses `If string` (`json:"if"`), and lines 232-234 reject a `draft`/`false` condition on `job.If`, yet the step loop at lines 236-263 never inspects `step.If` on the checkout, setup, or check step. A `.github/workflows/static.yml` whose check step sets `if: false`, `if: github.event.pull_request.draft == false`, or `if: github.event_name == 'workflow_dispatch'` passes every assertion in `TestC0359AC1_StaticWorkflow` because `c0359RunCheckScript` executes `step.Run` unconditionally.
2. **Broken `fetch-depth` type assertion (`ac1_static_workflow_test.go:249-253`)**:
   ```go
   depth, _ := step.With["fetch-depth"].(float64)
   if depth == 0 && step.With["fetch-depth"] != nil {
       sawCheckout = true
   }
   ```
   Because `, ok` is discarded, any non-numeric `fetch-depth` (for example `fetch-depth: "1"` or `fetch-depth: true`) yields zero-valued `depth == 0` while `step.With["fetch-depth"] != nil` is true, wrongly setting `sawCheckout = true`.
3. **Discarded `step.Env` breaks conforming workflows (`ac1_static_workflow_test.go:139-156,260-262`)**: line 261 keeps only `checkScript = step.Run` and drops `step.Env`. This repository's only existing workflow (`.github/workflows/deploy.yml`) passes `${{ github.event.pull_request.* }}` values via step `env:` rather than interpolating `${{ ... }}` directly into `run:` (the standard GitHub Actions pattern to avoid shell injection). If an executor writes the check step with `env: { EVENT_NAME: ${{ github.event_name }}, BASE_SHA: ${{ github.event.pull_request.base.sha }}, HEAD_SHA: ${{ github.event.pull_request.head.sha }} }` and reads `$EVENT_NAME` / `$BASE_SHA` under `set -euo pipefail`, every subtest in sequestered `TestC0359AC1_StaticWorkflow` fails with `unbound variable`.
Critique: All three defects sit in Round 2's newly rewritten sequestered test: items 1 and 2 allow a wrong workflow (skipped check step or shallow string `fetch-depth`) to pass AC1, and item 3 causes a conforming workflow following `deploy.yml`'s own `env:` convention to fail a sequestered acceptance test during execution. Simply forbidding `step.Env` would reject safer workflow syntax; forwarding `step.Env` with expression substitution accepts both inline `${{ ... }}` and `step.env:` styles without pinning variable names.
Consequences:
- Checking `strings.TrimSpace(step.If) != ""` for every step in `jobs.static` is safe because R8–R11 define an unconditional 3-step job (checkout, `z-nile/setup.sh --tools`, check); any step-level `if:` is rejected immediately.
- Checking `depth, ok := step.With["fetch-depth"].(float64); if ok && depth == 0` ensures only numeric `0` satisfies `fetch-depth: 0` (if `fetch-depth` is omitted or `"1"` or `true`, `sawCheckout` stays false).
- Forwarding `checkStep.Env` into `c0359RunCheckScript` with the same three `${{ ... }}` substitutions applied to each `env` value (replacing `"${{ github.event_name }}"` -> `event`, `"${{ github.event.pull_request.base.sha }}"` -> `prBase`, `"${{ github.event.pull_request.head.sha }}"` -> `prHead`) works whether the workflow uses `step.Env` or inline `${{ ... }}` in `step.Run` (note: substitute `step.Env` values directly to `event`/`prBase`/`prHead`, not `$GITHUB_EVENT_NAME`, because `cmd.Env` values are not shell-expanded; and apply `step.Env` entries after the defaults so an explicit `GITHUB_EVENT_NAME` / `PR_BASE` / `PR_HEAD` still resolves to `event`/`prBase`/`prHead`). While editing `c0359CleanEnv`, also keep `GIT_CEILING_DIRECTORIES` (skip `k == "GIT_CEILING_DIRECTORIES"` in the `strings.HasPrefix(k, "GIT_")` strip at line 65) so the outer fence ceiling remains intact.
Recommendation:
1. Update `acceptance/ac1_static_workflow_test.go`:
   - Inside the `job.Steps` loop, fail if `strings.TrimSpace(step.If) != ""` on any step.
   - Change line 250-252 to `if depth, ok := step.With["fetch-depth"].(float64); ok && depth == 0 { sawCheckout = true }`.
   - Capture the full `checkStep` (both `Run` and `Env`) and pass `checkStep.Env` into `c0359RunCheckScript`, expanding `${{ github.event_name }}`, `${{ github.event.pull_request.base.sha }}`, and `${{ github.event.pull_request.head.sha }}` to `event`, `prBase`, and `prHead` inside each `checkStep.Env` value before passing them to `c0359CleanEnv` (and keep `GIT_CEILING_DIRECTORIES` in `c0359CleanEnv`).
2. Re-run the `E6` stub-fixture check for `ac1_static_workflow_test.go` using a `static.yml` stub that passes expressions via `step.env:` (under `./zn run --time 60`) and confirm `gofmt -l acceptance/` is empty.
Erred: zz-test
Upstream: z-design

### F2 [low] `ac2_stagegate_checkluau_test.go` AST loop uses `else if`, skipping `"stylua"`/`"selene"` check inside `(Gate).static`
Where: `.cache/plumbing/c0359/.trackers/z-nile/issues/c0359/acceptance/ac2_stagegate_checkluau_test.go:167-181`
Evidence:
Lines 167-180 inspect each `FuncDecl` in `stagegate.go`:
```go
if fn.Name.Name == "static" {
    ...
} else if fn.Name.Name != "CheckLuau" {
    if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
        if lit.Value == `"stylua"` || lit.Value == `"selene"` {
            t.Errorf("stagegate.go func %s invokes %s directly outside CheckLuau", fn.Name.Name, lit.Value)
        }
    }
}
```
Because the second branch is `else if`, when `fn.Name.Name == "static"` the string-literal check is skipped. The comment on line 153 says `no function other than CheckLuau invokes stylua/selene`, yet `(Gate).static` itself could call `CheckLuau` and still retain a direct `"stylua"`/`"selene"` invocation without tripping the AST check.
Critique: Minor gap in Round 2's new AST delegation check; changing `else if` to an independent `if fn.Name.Name != "CheckLuau"` makes the check enforce its own stated invariant on `(Gate).static` too.
Consequences: none
Recommendation: In `acceptance/ac2_stagegate_checkluau_test.go:173`, split `} else if fn.Name.Name != "CheckLuau" {` into a separate `if fn.Name.Name != "CheckLuau" {` block so `(Gate).static` is also checked for direct `"stylua"`/`"selene"` literals.
Erred: zz-test
Upstream: z-design

Verdict: changes
