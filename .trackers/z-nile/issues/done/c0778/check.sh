#!/usr/bin/env bash
# Acceptance checks for c0778. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0778 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0778"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 name log rc unformatted
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0778 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0778-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0778_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "$want" "$A/narrowed_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: f0482/app-owner-ui.node.js accepts mock or live owner-idea-form/idea-submit on [data-gv-act='open-idea'] and rejects an empty modal" gotest 1 '^TestC0778AC1_F0482OpenIdeaNarrowed$'
check "AC2: f0630/godview.test.mjs AC9 accepts mock or live owner-idea-form/idea-submit, still enforces idea.attach (f0438), and rejects empty or missing-attach modals" gotest 2 '^TestC0778AC2_F0630GodviewAC9Narrowed$'
check "AC3: done/f0630/check.sh G= digest matches godview.test.mjs + page-harness.mjs + facts.mjs and all f0630 godview tests pass" gotest 3 '^TestC0778AC3_F0630DigestAndGodviewGreen$'

finish