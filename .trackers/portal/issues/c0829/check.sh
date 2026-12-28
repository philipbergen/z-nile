#!/usr/bin/env bash
# Acceptance checks for c0829. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (portal/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0829 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0829"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: deploy.yml allows push to refs/heads/main, workflow_dispatch, and ready same-repo PRs while blocking drafts, forks, non-main pushes, and pull_request_target, and keeps PR comment gating and workflow invariants intact" \
	lune run tests/run -- "$A/deploy-if.spec.luau"
check "AC2: SETUP.md Beta publishing section documents that main pushes and manual dispatches publish alongside ready same-repo PRs instead of skipping" \
	lune run tests/run -- "$A/docs.spec.luau"

deploy_specs() {
	local po="$ZN_ROOT/portal/tests/acceptance" p="$ZN_ROOT/pickman/tests/acceptance" z="$ZN_ROOT/z-nile/tests/acceptance"
	(cd "$ZN_ROOT/portal" && lune run tests/run -- "$po/c0210/workflow.spec.luau" "$po/f0209/docs.spec.luau") || return 1
	(cd "$ZN_ROOT/pickman" && lune run tests/run -- "$p/c0015/workflow.spec.luau" "$p/c0015/docs.spec.luau" "$p/c0064/workflow.spec.luau") || return 1
	(cd "$ZN_ROOT/z-nile" && ZN_LUAU_SPECS=run lune run tests/run -- "$z/c0001/ci-workflow.spec.luau" "$z/c0048/board-workflow.spec.luau" "$z/c0120/ci.spec.luau" "$z/c0172/deploy.spec.luau" "$z/c0172/narrowed.spec.luau" "$z/c0489/layout-and-treehash.spec.luau" "$z/c0549/registry.spec.luau") || return 1
}
check "AC3: deploy-area promoted specs pass from their homes (including narrowed z-nile/tests/acceptance/c0172/deploy.spec.luau)" deploy_specs

finish
