#!/usr/bin/env bash
# Acceptance checks for c0521. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0521 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0521"

run_cli_parity() {
  local parity="$ZN_ROOT/z-nile/go-parity.luau"
  [[ -f $parity ]] || {
    echo "missing $parity (requires c0447)" >&2
    return 1
  }
  (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/go-parity" -- "$A/cli-parity.spec.luau")
}

check "AC1: Go internal/cmd/run implements bounded.pl, cpu.sh, and measure.pl parity on proc and fsx" \
  lune run tests/run -- "$A/run-cmd.spec.luau"
check "AC2: Go internal/cmd/gatequeue implements full gatequeue.pl and ./zn gate-queue parity on proc.AcquireLock" \
  lune run tests/run -- "$A/gatequeue-cmd.spec.luau"
check "AC3: Go internal/cmd/reap implements reap.luau and cmd/reap.luau parity" \
  lune run tests/run -- "$A/reap-cmd.spec.luau"
check "AC4: cmd/zn routes run, gate-queue, and reap natively in Go and passes c0447 go-parity on cli-parity.spec.luau" \
  run_cli_parity
check "AC5: unjailed live macOS parity confirms identical ./zn reap option refusals and --dry-run orphan detection" \
  "$ZN_ROOT/zn" run --time 120 -- lune run "$A/reap-parity.luau"
check "AC6: z-nile/go wave-a packages pass gofmt, go vet, stdlib-only/no-CGO, doc comments, cmd/zn routing, and reach-check" \
  lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
