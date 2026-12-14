#!/usr/bin/env bash
# Acceptance checks for c0522. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0522 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0522"

run_cmd_dispatch() {
  local cmds_go="$ZN_ROOT/z-nile/go/cmd/zn/commands.go"
  local reach="$ZN_ROOT/z-nile/reach-check.luau"
  if [[ -d $HERE/acceptance ]]; then
    [[ -f $cmds_go ]] || {
      echo "missing $cmds_go (requires c0447)" >&2
      return 1
    }
    local name
    for name in new status close fold unfold recombine release guess rework; do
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
  (cd "$ZN_ROOT/z-nile/go" && perl -e '$SIG{HUP} = "DEFAULT"; exec @ARGV' go test -count=1 ./cmd/zn) || return 1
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

check "AC1: Go stateutil, new, status, and close pass unit tests and payload-less native Go parity" \
  lune run tests/run -- "$A/new-status-close.spec.luau"
check "AC2: Go fold, unfold, recombine, and release pass unit tests and payload-less native Go parity" \
  lune run tests/run -- "$A/raft-lifecycle-cmds.spec.luau"
check "AC3: Go guess and rework pass unit tests and payload-less native Go parity" \
  lune run tests/run -- "$A/guess-and-rework.spec.luau"
check "AC4: cmd/zn dispatches all 9 Wave B commands natively, keeps host allowlist and native new/status, and preserves Luau and commands.go" \
  run_cmd_dispatch
check "AC5: c0447 go-parity harness passes across all 9 commands" \
  run_parity_cmds
check "AC6: Wave B Go packages pass gofmt, go vet, stdlib-only/no-CGO, doc-comments, and live-spec watch checks" \
  lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
