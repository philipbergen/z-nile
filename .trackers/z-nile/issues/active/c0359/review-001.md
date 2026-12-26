Commit: 775e7c43cba030b6fc0652feb0262a20decb2f7d
Patch: 274f1ac6705c13e6b392dca8fb275beb76718edf
# Review 001: c0359 (code mode)
Inputs: 775e7c43cba030b6fc0652feb0262a20decb2f7d (.github/workflows/static.yml, z-nile/go/internal/cmd/stagegate/stagegate.go, z-nile/go/internal/cmd/stagegate/stagegate_test.go, z-nile/go/internal/cmd/dispatch/gate.go, z-nile/go/internal/cmd/dispatch/gate_test.go, z-nile/skills/zz-rules/SKILL.md, z-nile/tests/acceptance/c0172/deploy.spec.luau)

### F1 [medium] `static.yml` silently skips the full-tree check on large PRs modifying `stylua.toml` or `selene.toml` due to `pipefail` + `grep -q` SIGPIPE
Where: `.github/workflows/static.yml:27-41`
Evidence: Under `set -euo pipefail`, lines 36-38 run:
```bash
changed="$(git diff --name-only "$DIFF_BASE" HEAD)"
if printf '%s\n' "$changed" | grep -Eq '(^|/)(stylua|selene)\.toml$'; then
  git ls-files -z -- '*.luau' >"$list"
else
  git diff --name-only --diff-filter=ACMR -z "$DIFF_BASE" HEAD -- '*.luau' >"$list"
fi
```
When `$changed` exceeds the OS pipe buffer (~64 KiB, e.g. a compaction or sweep PR touching ~2,500+ paths) and `selene.toml` or `stylua.toml` matches before the pipe drains, `grep -Eq` exits `0` immediately and closes stdin, terminating `printf` with `SIGPIPE` (exit `141`). With `set -o pipefail`, the pipeline exits `141` (non-zero), so `if` silently takes the `else` branch and checks only changed `.luau` files instead of all tracked `.luau` files. Reproduced directly under bash with `set -euo pipefail` and 5,000 paths (`selene.toml` on line 1): the `if` condition evaluated false.
Critique: This is a silent fail-open on the exact config-change fallback required by R11 and AC1: a large PR that changes `stylua.toml` or `selene.toml` alongside many non-Luau files (such as tracker moves or compaction) will skip full-tree static verification and pass green. A tempting fix is to drop `-q` (`grep -E ... >/dev/null`), which drains stdin and prevents `SIGPIPE`, but still buffers the entire path list in a shell variable and pipes it through `printf`.
Consequences: Switching from an in-memory variable + pipe to a second temp file (`changed="$(mktemp)"`) requires initializing both `list` and `changed` before registering `trap 'rm -f "$list" "$changed"' EXIT` (so `set -u` never fails in the `EXIT` trap on `workflow_dispatch` or early exit), and writing `git diff --name-only "$DIFF_BASE" HEAD >"$changed"` as a standalone statement so `set -e` still fails closed if `git diff` errors. Sequestered `acceptance/ac1_static_workflow_test.go` must not be edited; all 7 of its scenarios continue to pass because `ac1` decodes the YAML and executes the step script without pinning `printf`.
Recommendation: In `.github/workflows/static.yml`, create both temp files before the trap (`list="$(mktemp)"`, `changed="$(mktemp)"`, `trap 'rm -f "$list" "$changed"' EXIT`), write `git diff --name-only "$DIFF_BASE" HEAD >"$changed"`, and test `if grep -Eq '(^|/)(stylua|selene)\.toml$' "$changed"; then`. Verify with a bounded probe (`./zn run --time 30 -- ...`) against a fixture diff containing >64 KiB of changed paths plus `selene.toml` (and a pre-existing unformatted `.luau` file) that the step fails as required, then rerun `./zn check c0359` and `z-nile/check.sh --affected` without modifying sequestered `acceptance/ac1_static_workflow_test.go`.
Erred: zz-execute
Upstream: z-design

Verdict: changes
