#!/usr/bin/env bash
# Acceptance checks for f0647. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0647 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0647"
FENCE="$PWD/lib/fence.sh"

# run_probe <n>: copy z-nile/go to a throwaway dir under TMPDIR (outside the repo), inject f0647_test.go into internal/cmd/run,
# and run TestF0647AC<n>_ inside the signal jail.
run_probe() (
  local n=$1 work="" log rc
  trap '[[ -n $work ]] && rm -rf -- "${work:?}"' EXIT
  work=$(mktemp -d "${TMPDIR:-/tmp}/f0647-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$work/go" || return 1
  cp "$A/f0647_test.go" "$work/go/internal/cmd/run/f0647_test.go" || return 1
  log="$work/ac$n.log"
  (source "$FENCE" && cd "$work/go" && GOTELEMETRY=off \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^TestF0647AC${n}_" ./internal/cmd/run) >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0647AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    return 1
  fi
)

ac4() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && \
    pickman_signal_jail -- go test -count=1 ./internal/cmd/run ./internal/modtest)
}

check "AC1: direct SIGXCPU maps to exit 125 while direct exit 1 at >=90% CPU keeps exit 1 with a note" run_probe 1
check "AC2: Rokit shim single-process exit 1 maps to 125, multi-process keeps exit 1 with note, legacy ClassifyExit stays compatible, and EffectiveCPU<=0 never triggers" run_probe 2
check "AC3: wall-clock, own 124, starter-gone, signal, and below-90% exits stay distinct and real Run separates multi-child exit 1 from SIGXCPU" run_probe 3
check "AC4: z-nile/go is gofmt-, vet-, and sigguard-clean and internal/cmd/run and internal/modtest pass" ac4

finish
