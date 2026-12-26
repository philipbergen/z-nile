#!/usr/bin/env bash
# Acceptance checks for c0316. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0316 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0316"
FENCE="$PWD/lib/fence.sh"

_c0316_go() {
  local test_name="$1"
  local need_bin="${2:-0}"
  local tmpdir="" bin="" log="" rc=0 unformatted=""
  unformatted=$(gofmt -l "$A/c0316_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0316 acceptance must hold no .luau files"; return 1; }
  tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/c0316-run.XXXXXX") || return 1
  log="$tmpdir/test.log"
  if ((need_bin == 1)); then
    bin="$tmpdir/zn"
    (cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1 || {
      cat "$log"
      rm -rf "$tmpdir"
      return 1
    }
  fi
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0316_TOP="$ZN_ROOT" C0316_ITEM_DIR="$HERE" C0316_ZN_BIN="$bin" \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^${test_name}\$" "$A/c0316_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -c -- "^--- PASS: ${test_name}" "$log") -ne 1 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -rf "$tmpdir"
    return 1
  fi
  rm -rf "$tmpdir"
}

ac1() { _c0316_go TestC0316AC1_DocsAndFirstLesson 0; }
ac2() { _c0316_go TestC0316AC2_EscapeEntriesAndCheck 1; }
ac3() { _c0316_go TestC0316AC3_UncoveredAndEscapesCLI 1; }
ac4() { _c0316_go TestC0316AC4_GatesAndTrace 1; }
ac5() { _c0316_go TestC0316AC5_StopReadyWorkNextAndLand 1; }
ac6() { _c0316_go TestC0316AC6_MetricsEscapesReport 1; }
ac7() {
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 180s \
    ./internal/publish ./internal/cmd/stateutil ./internal/cmd/work \
    ./internal/cmd/lessons ./internal/cmd/trace ./internal/cmd/stop ./internal/cmd/metrics \
    ./internal/cmd/spendutil ./internal/cmd/deliveryutil ./internal/cmd/land \
    ./internal/cmd/status ./internal/cmd/done ./internal/cmd/stagegate) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0111/lessons-cli.spec.luau \
    tests/acceptance/c0136/cli.spec.luau \
    tests/acceptance/c0264/intent.spec.luau \
    tests/acceptance/c0457/boilerplate.spec.luau \
    tests/acceptance/c0552/parity-cmds.spec.luau \
    tests/acceptance/c0259/readme.spec.luau \
    tests/acceptance/c0467/slim-skills.spec.luau
}

check "AC1: README, AGENTS.md, skills, template, and the first lesson carry the statement, pointers, and rules" ac1
check "AC2: harvest.md accepts escape entries, derives finding stage from c0136 lines, counts only changed approval hashes, and lessons --check enforces validity" ac2
check "AC3: lessons --uncovered prints findings then escapes (unchanged when no escapes exist) and --escapes prints escapes only" ac3
check "AC4: status prepared, stagegate, and done refuse unharvested findings/escapes, defects missing reworks, and unparseable harvest/approval files, and allow late harvest without staling trace" ac4
check "AC5: stop counts started rafts by changed top layer tip, ready and work next refuse unharvested stops, and land accepts reworks on captures" ac5
check "AC6: metrics prints the escapes grid (including diagonal and not harvested) before Rework and marks the 20% target as history" ac6
check "AC7: existing Go package tests and promoted docs/lessons/metrics specs stay green" ac7

finish
