#!/usr/bin/env bash
# Acceptance checks for c0523. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0523 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0523"

run_cmd_dispatch() {
  local cmds_go="$ZN_ROOT/z-nile/go/cmd/zn/commands.go"
  local reach="$ZN_ROOT/z-nile/reach-check.luau"
  if [[ -d $HERE/acceptance ]]; then
    [[ -f $cmds_go ]] || {
      echo "missing $cmds_go (requires c0447)" >&2
      return 1
    }
    local name
    for name in worktree worktree-prune focus check promote-check ready stop start commit finish restack salvage done; do
      [[ -f "$ZN_ROOT/z-nile/engine/cmd/${name}.luau" ]] || {
        echo "missing legacy engine cmd: $name" >&2
        return 1
      }
      if grep -qF "\"$name\"" "$cmds_go"; then
        echo "commands.go must not list $name before Wave 5 (c0524)" >&2
        return 1
      fi
    done
    [[ -f $reach ]] || {
      echo "missing $reach (requires c0447)" >&2
      return 1
    }
    (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/reach-check") || return 1
  fi
  lune run tests/run -- "$A/cmd-dispatch.spec.luau"
}

run_parity_cmds() {
  local parity="$ZN_ROOT/z-nile/go-parity.luau"
  [[ -f $parity ]] || {
    echo "missing $parity (requires c0447)" >&2
    return 1
  }
  (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/go-parity" -- "$A/parity-cmds.spec.luau")
}

check "AC1: Go deliveryutil, worktree, worktree-prune, focus, check, and promote-check pass unit tests and payload-less native Go parity" \
  lune run tests/run -- "$A/worktree-focus-check.spec.luau"
check "AC2: Go ready, stop, and start pass unit tests and payload-less native Go parity" \
  lune run tests/run -- "$A/ready-stop-start.spec.luau"
check "AC3: Go commit, finish, restack, salvage, and done pass unit tests and payload-less native Go parity" \
  lune run tests/run -- "$A/commit-finish-restack-salvage-done.spec.luau"
check "AC4: cmd/zn dispatches all 13 commands natively, enforces GuardRepoRoot and host refusal, and preserves Luau and commands.go" \
  run_cmd_dispatch
check "AC5: c0447 go-parity harness passes across all 13 delivery commands" \
  run_parity_cmds
check "AC6: Wave C Go packages pass gofmt, go vet, stdlib-only/no-CGO, doc-comments, and live-spec watch checks" \
  lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
