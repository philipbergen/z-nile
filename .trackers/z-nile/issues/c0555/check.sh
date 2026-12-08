#!/usr/bin/env bash
# Acceptance checks for c0555. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0555 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0555"

run_cmd_dispatch() {
  local cmds_go="$ZN_ROOT/z-nile/go/cmd/zn/commands.go"
  local reach="$ZN_ROOT/z-nile/reach-check.luau"
  if [[ -d $HERE/acceptance ]]; then
    [[ -f $cmds_go ]] || {
      echo "missing $cmds_go (requires c0447)" >&2
      return 1
    }
    local name
    for name in work idea watch-net watch-kick watch-bootstrap affected roots guard-bash watch-check preflight reach-check vacuous-exempt specs; do
      if grep -qF "\"$name\"" "$cmds_go"; then
        echo "commands.go must not list $name before Wave D4 cutover (c0524)" >&2
        return 1
      fi
    done
    local cmd_mod
    for cmd_mod in work idea watch-bootstrap watch-kick watch-net; do
      [[ -f "$ZN_ROOT/z-nile/engine/cmd/${cmd_mod}.luau" ]] || {
        echo "missing legacy engine cmd: z-nile/engine/cmd/${cmd_mod}.luau" >&2
        return 1
      }
    done
    local script
    for script in affected roots guard-bash watch-check reach-check vacuous-exempt specs; do
      [[ -f "$ZN_ROOT/z-nile/${script}.luau" ]] || {
        echo "missing legacy script: z-nile/${script}.luau" >&2
        return 1
      }
    done
    local mod
    for mod in work idea watchcmd boundcmd preflight goreach; do
      [[ -f "$ZN_ROOT/z-nile/engine/${mod}.luau" ]] || {
        echo "missing legacy engine module: z-nile/engine/${mod}.luau" >&2
        return 1
      }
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
  if [[ -d $HERE/acceptance ]]; then
    [[ -f $parity ]] || {
      echo "missing $parity (requires c0447)" >&2
      return 1
    }
    (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/go-parity" -- "$A/parity-cmds.spec.luau")
  elif [[ -f $parity ]]; then
    (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/go-parity" -- "$A/parity-cmds.spec.luau")
  else
    lune run tests/run -- "$A/parity-cmds.spec.luau"
  fi
}

check "AC1: Go modelstep, work, and idea packages pass unit tests and black-box behavioral checks" \
  lune run tests/run -- "$A/work-and-idea.spec.luau"
check "AC2: Go watchmap, watchcmd, affected, roots, and specs packages pass unit tests and black-box behavioral checks" \
  lune run tests/run -- "$A/watch-affected-roots.spec.luau"
check "AC3: Go boundcmd, guardbash, watchcheck, preflight, reachcheck, and vacuousexempt pass unit tests and black-box behavioral checks" \
  lune run tests/run -- "$A/gate-and-hook-checks.spec.luau"
check "AC4: cmd/zn dispatches all 13 Wave D1 commands natively, enforces GuardRepoRoot and host refusal, preserves TestWorkUI, and keeps Luau and commands.go clean" \
  run_cmd_dispatch
check "AC5: c0447 go-parity harness passes across Wave D1 commands and standalone gate/hook scripts" \
  run_parity_cmds
check "AC6: Wave D1 Go packages pass gofmt, go vet, stdlib-only/no-CGO, doc-comments, and live-spec watch checks" \
  lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
