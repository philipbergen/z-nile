#!/usr/bin/env bash
# Acceptance checks for c0585. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0585 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0585"

check "AC1: ./zn run takes --time up to 129600, keeps --cpu at 3600, and the hook names the new limit" \
  lune run tests/run -- "$A/runner.spec.luau"
check "AC2: the Go runner keeps parity: MaxTime 129600, MaxCPU 3600, proc.MaxTimeout 36h" \
  lune run tests/run -- "$A/go-runner.spec.luau"
check "AC3: AGENTS.md, zz-rules and zz-test document the 36-hour runner limit and the re-armed 7200-second monitor" \
  lune run tests/run -- "$A/docs.spec.luau"
check "AC4: the documented monitor arm ends by its deadline: 3 past it, 0 approved, 124 at its --time, 2 on bad usage" \
  lune run tests/run -- "$A/monitor.spec.luau"
check "AC5: the overridden and at-risk bounded-runner, hook and monitor specs stay green" \
  lune run tests/run -- \
    tests/acceptance/c0191/bounded.spec.luau \
    tests/acceptance/c0191/docs.spec.luau \
    tests/acceptance/c0191/boundcmd.spec.luau \
    tests/acceptance/c0191/hooks.spec.luau \
    tests/acceptance/c0191/runner-cpu.spec.luau \
    tests/acceptance/c0521/run-cmd.spec.luau \
    tests/acceptance/c0521/cli-parity.spec.luau \
    tests/acceptance/c0560/docs.spec.luau \
    tests/acceptance/c0560/hook.spec.luau \
    tests/acceptance/c0560/poll-fixture.spec.luau \
    tests/meta/bound-every-probe.spec.luau \
    tests/tooling/bounded-review.spec.luau

finish
