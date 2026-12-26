#!/usr/bin/env bash
# Acceptance checks for c0786. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0786 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0786"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0786 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/c0786-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0786accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/sidepane_talk_test.go" "$w/sidepane_talk_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0786-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0786_REPO_ROOT="$ZN_ROOT" GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

run_ac8_on_app() {
  local rc=0 out=""
  unset NODE_TEST_CONTEXT
  out="$(ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test --test-reporter=tap --test-name-pattern "^AC8:" "$PWD/tests/acceptance/f0630/godview.test.mjs")" || rc=$?
  printf '%s\n' "$out"
  if ((rc != 0)); then
    return "$rc"
  fi
  if ! printf '%s\n' "$out" | grep -qE '^ok [0-9]+ - AC8:'; then
    echo "AC8 test did not run and pass under node --test" >&2
    return 1
  fi
}

check "AC1: godview.test.mjs AC8 accepts live non-empty god.sidepane-talk with no mock marker, rejects empty/unregistered/wrong-owner/stray-mock slots, and keeps the other five sidepane slots strict mocks" \
  run_go_ac '^TestAC1_SidepaneTalkMockOrLive$'
check "AC2: f0630/godview.test.mjs AC8 passes on unmodified z-nile/app" \
  run_ac8_on_app

finish
