#!/usr/bin/env bash
# Acceptance checks for f0484. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0484 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0484"

run_go_ac6() {
  source lib/goenv.sh
  cd go
  local unfmt
  unfmt="$(gofmt -l internal/web internal/livecmd 2>/dev/null || gofmt -l internal/web)"
  if [[ -n $unfmt ]]; then
    echo "gofmt needed: $unfmt" >&2
    return 1
  fi
  local pkgs=(./internal/web ./cmd/znlive)
  [[ -d internal/livecmd ]] && pkgs+=(./internal/livecmd)
  GOCACHE="$ZN_ROOT/.cache/go-build" go vet "${pkgs[@]}" &&
    GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 "${pkgs[@]}"
}

check "AC1: zn import creates tickets with origin and normalized origin-snapshot.md, refuses missing sign-in, and delegates GitHub to f0430" lune run tests/run -- "$A/bridge-import.spec.luau"
check "AC2: pure bridge config, source classification, normalization, bounded diff, and ledger/drift modules pass" lune run tests/run -- "$A/bridge-pure.spec.luau"
check "AC3: milestone comments post once to eligible sources, never block on failures, retry oldest-first, and surface owed in zn status" lune run tests/run -- "$A/bridge-milestones.spec.luau"
check "AC4: zn bridge sync refreshes source_change drift in approvals.json and units.json without changing ticket files or contract.hash" lune run tests/run -- "$A/bridge-sync.spec.luau"
check "AC5: browser New Idea modal paste detection and escaped source-changed notices on idea, design, and landing approval pages pass" lune run tests/run -- "$A/bridge-ui.spec.luau"
check "AC6: Go gofmt, go vet, and go test pass with reviewed routes and approval-recording guards intact" run_go_ac6
check "AC7: bridge guards and existing regression specs stay green" lune run tests/run -- "$A/bridge-guards.spec.luau" tests/acceptance/c0077/cache-paths.spec.luau tests/acceptance/c0193/tree.spec.luau tests/acceptance/c0193/scanners.spec.luau tests/acceptance/c0081/publish-guard.spec.luau tests/acceptance/c0053/publish.spec.luau tests/acceptance/c0191/boundcmd.spec.luau tests/tooling/app-cli.spec.luau tests/tooling/approval-facts.spec.luau tests/tooling/units-facts.spec.luau

finish
