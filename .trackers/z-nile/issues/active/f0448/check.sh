#!/usr/bin/env bash
# Acceptance checks for f0448. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0448 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0448"
FENCE="$PWD/lib/fence.sh"

_f0448_go() {
  local test_name="$1"
  local need_bin="${2:-0}"
  local tmpdir="" bin="" log="" rc=0 unformatted=""
  unformatted=$(gofmt -l "$A/f0448_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0448 acceptance must hold no .luau files"; return 1; }
  tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/f0448-run.XXXXXX") || return 1
  log="$tmpdir/test.log"
  if ((need_bin == 1)); then
    bin="$tmpdir/zn"
    (cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1 || {
      cat "$log"
      rm -rf "$tmpdir"
      return 1
    }
  fi
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0448_TOP="$ZN_ROOT" F0448_ZN_BIN="$bin" \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^${test_name}\$" "$A/f0448_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -cE -- "^--- PASS: ${test_name}( |$)" "$log") -ne 1 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -rf "$tmpdir"
    return 1
  fi
  rm -rf "$tmpdir"
}

ac1() { _f0448_go TestF0448AC1_DefectIdeaCompleteness 1; }
ac2() { _f0448_go TestF0448AC2_ChecklistAndDocs 0; }
ac3() { _f0448_go TestF0448AC3_ThreeStageReworkEscape 1; }
ac4() { _f0448_go TestF0448AC4_DefectSiblingsGate 1; }
ac5() {
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 180s \
    ./internal/trackerfmt ./internal/cmd/idea ./internal/cmd/land \
    ./internal/cmd/checkdesign ./internal/cmd/lessons ./internal/cmd/deliveryutil \
    ./internal/cmd/status ./internal/cmd/stagegate ./internal/cmd/done ./internal/cmd/metrics)
}

check "AC1: defect idea stage requires failing Reproduction and Root cause lines at status preparing and land --capture, leaving features and chores unchanged" ac1
check "AC2: defect checklist rewrites Reproduction and Root cause without altering other items, and z-idea and zz-rules document the new rules" ac2
check "AC3: defects with reworks require three-stage rework 1 harvest entries (idea, design, implementation) across lessons, status prepared, stagegate, ready, and done" ac3
check "AC4: defects require a concrete unfenced Siblings answer in Design at check-design, status prepared, and stagegate, leaving features and chores unchanged" ac4
check "AC5: existing Go unit tests in touched packages pass" ac5

finish
