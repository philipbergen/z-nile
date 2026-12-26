# Harvest: c0359

- design-review-001 F1 (erred zz-test, upstream z-design): one-off: `ac2` missing-tool env omitted `git` and `ROKIT_ROOT` and skipped stub-testing `ac2` and `Gate.static` delegation
- design-review-001 F2 (erred z-design): one-off: R11 left `$BASE`/`$HEAD` implicit for merge commits and `ac1` used raw text matching instead of YAML decoding and executing the check script
- design-review-001 F3 (erred z-design): z-design/an-ac-that-runs-the-edited-spec-pins-its-text
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: `ac3` hardcoded `/usr/bin/git` with `t.Skip` and omitted the 2nd-`diff-tree` failure, `GateRaft` `selene`, and `backstop` reachability cases
- design-review-001 F5 (erred z-design): one-off: documented hand-merge command used two-dot `origin/main HEAD` without warning about the main checkout and omitted `"missing CI"` from the R14 forbidden-string reminder
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: rewritten `ac1_static_workflow_test.go` omitted `step.If` rejection, discarded `, ok` on `fetch-depth` float64 assertion, dropped `step.Env` forwarding, and stripped `GIT_CEILING_DIRECTORIES`
- design-review-002 F2 (erred zz-test, upstream z-design): one-off: `ac2_stagegate_checkluau_test.go` AST check used `else if` so `(Gate).static` itself skipped the `"stylua"`/`"selene"` literal check
- review-001 F1 (erred zz-execute, upstream z-design): one-off: `static.yml` piped `printf '%s\n' "$changed"` to `grep -Eq` under `set -euo pipefail`, causing SIGPIPE (exit 141) fail-open on >64 KiB diffs touching `stylua.toml`/`selene.toml`
