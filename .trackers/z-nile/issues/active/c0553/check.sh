#!/usr/bin/env bash
# Acceptance checks for c0553. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0553 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0553"

run_cmd_dispatch() {
  local cmds_go="$ZN_ROOT/z-nile/go/cmd/zn/commands.go"
  local reach="$ZN_ROOT/z-nile/reach-check.luau"
  if [[ -d $HERE/acceptance ]]; then
    [[ -f $cmds_go ]] || {
      echo "missing $cmds_go (requires c0447)" >&2
      return 1
    }
    local name
    for name in sync land approve go-status; do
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
    (cd "$ZN_ROOT/z-nile/go" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off perl -e '$SIG{HUP} = "DEFAULT"; exec @ARGV' go test -count=1 ./cmd/zn) || return 1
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

check "AC1: Go sync and land pass unit tests and black-box sync, captureScope, approvedDrift, race-retry spend, broker, and watch-kick checks" \
  lune run tests/run -- "$A/sync-land.spec.luau"
check "AC2: Go approve passes unit tests and black-box placement, waiting, approverun, approvalfacts v2, themefacts, single-ticket, and walkthrough checks" \
  lune run tests/run -- "$A/approve.spec.luau"
check "AC3: Go go-status passes unit tests and black-box goreach scanning, dual-command, and gostatus formatting parity checks" \
  lune run tests/run -- "$A/gostatus.spec.luau"
check "AC4: cmd/zn dispatches sync, land, approve, and go-status natively, enforces GuardRepoRoot and host refusal, preserves sync refresh and approve env guards, and keeps Luau and commands.go clean" \
  run_cmd_dispatch
check "AC5: c0447 go-parity harness passes across sync, land, approve, and go-status" \
  run_parity_cmds
check "AC6: Wave B3 Go packages pass gofmt, go vet, stdlib-only/no-CGO, doc-comments, and live-spec watch checks" \
  lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
