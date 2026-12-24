#!/usr/bin/env bash
# Acceptance checks for f0744. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0744 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0744"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0744 acceptance must hold no .luau files"; return 1; }
  "$ZN_ROOT/zn" version >/dev/null || return 1
  log=$(mktemp "${TMPDIR:-/tmp}/f0744-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0744_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/decisions_test.go") >"$log" 2>&1
  rc=$?
  local name="${want#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local unformatted
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0744 acceptance must hold no .luau files"; return 1; }
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" &&
    GOTELEMETRY=off go vet ./... &&
    GOTELEMETRY=off go run ./cmd/sigguard . &&
    pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/decisions ./internal/cmd/decision ./internal/cmd/land ./internal/cmd/guardutil ./internal/cmd/trace ./internal/trackerstate &&
    pickman_signal_jail -- go test -count=1 -timeout 300s -run '^TestNativeGoCommands$' ./cmd/zn &&
    pickman_signal_jail -- go test -count=1 -timeout 300s -run '^TestLiveSpecsWatchEveryGoSource$' ./cmd/znlive)
}

check "AC1: ./zn decision add|none|show|check manages canonical decisions.md with sentinel semantics, --ref validation, typed JSON output, and strict refusals" gotest 1 '^TestF0744AC1_DecisionCLI$'
check "AC2: ./zn land accepts valid append-only decisions.md, refuses malformed or rewritten entries, and leaves guesses.md independent" gotest 2 '^TestF0744AC2_CaptureScopeAndApprovalIndependence$'
check "AC3: z-idea, z-design, zz-execute, zz-review, and zz-rules document decisions.md with the fixed fields and preserve guesses.md, Choice prompts, and explainer.html" gotest 3 '^TestF0744AC3_SkillsDocumentWalkthrough$'
check "AC4: Go formatting, vet, sigguard, decision/land/guardutil/trace/trackerstate suites, TestNativeGoCommands, and TestLiveSpecsWatchEveryGoSource pass with no Luau in acceptance/" ac4

finish
