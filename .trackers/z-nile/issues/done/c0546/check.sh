#!/usr/bin/env bash
# Acceptance checks for c0546. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0546 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0546"

run_cli_parity() {
  local parity="$ZN_ROOT/z-nile/go-parity.luau"
  [[ -f $parity ]] || {
    echo "missing $parity (requires c0447)" >&2
    return 1
  }
  (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/go-parity" -- "$A/cli-parity.spec.luau")
}

run_hygiene() {
  local cmds_go="$ZN_ROOT/z-nile/go/cmd/zn/commands.go"
  [[ -f $cmds_go ]] || {
    echo "missing $cmds_go (requires c0447)" >&2
    return 1
  }
  if [[ -d $HERE/acceptance ]]; then
    local name
    for name in find members list stamp guesses prompt raft-plan rounds workstreams; do
      [[ -f "$ZN_ROOT/z-nile/engine/cmd/${name}.luau" ]] || {
        echo "missing legacy engine cmd: $name" >&2
        return 1
      }
      if grep -qF "\"$name\"" "$cmds_go"; then
        echo "commands.go must not list $name before Wave 5 (c0524)" >&2
        return 1
      fi
    done
  fi
  lune run tests/run -- "$A/go-hygiene.spec.luau" &&
    (cd go && GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 ./cmd/zn)
}

check "AC1: Go internal/cmd/cli and internal/cmd/query (find, members, stamp, raft-plan, prompt) match Luau parity" \
  lune run tests/run -- "$A/cli-and-basic-cmds.spec.luau"
check "AC2: Go internal/cmd/query list, tributaries, item-codes audit, and workstreams match Luau parity" \
  lune run tests/run -- "$A/list-and-workstreams.spec.luau"
check "AC3: Go internal/cmd/query guesses, approval contract, stack order, rounds, and .models.toml [rounds] match Luau parity" \
  lune run tests/run -- "$A/guesses-and-rounds.spec.luau"
check "AC4: cmd/zn routes all 9 query commands natively in Go and passes c0447 go-parity on cli-parity.spec.luau" \
  run_cli_parity
check "AC5: z-nile/go wave-a2 packages pass gofmt, go vet, stdlib-only/no-CGO, doc comments, cmd/zn routing, and reach-check" \
  run_hygiene

finish
