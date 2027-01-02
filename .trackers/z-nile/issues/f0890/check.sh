#!/usr/bin/env bash
# Acceptance checks for f0890. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0890 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0890"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 name log rc unformatted tmpbin="" znbin="${F0890_ZN:-}"
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0890 acceptance must hold no .luau files"; return 1; }
  if [[ -z $znbin ]]; then
    tmpbin=$(mktemp "${TMPDIR:-/tmp}/f0890-zn.XXXXXX") || return 1
    (cd "$PWD/go" && GOTELEMETRY=off go build -buildvcs=false -o "$tmpbin" ./cmd/zn) || { rm -f "$tmpbin"; return 1; }
    znbin="$tmpbin"
  fi
  log=$(mktemp "${TMPDIR:-/tmp}/f0890-ac${ac}.XXXXXX") || { [[ -z $tmpbin ]] || rm -f "$tmpbin"; return 1; }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0890_TOP="$ZN_ROOT" F0890_ZN="$znbin" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/fanout_unblocking_test.go") >"$log" 2>&1
  rc=$?
  [[ -z $tmpbin ]] || rm -f "$tmpbin"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: auto-readies standalone prepared issues and skips grouped/blocked ones" gotest 1 '^TestF0890AC1_AutoReadyStandalonePrepared$'
check "AC2: ignores empty backlog rafts even with dispatch questions.md" gotest 2 '^TestF0890AC2_IgnoreEmptyBacklogRafts$'
check "AC3: ignores stale dispatch questions.md while keeping genuine ones blocking" gotest 3 '^TestF0890AC3_IgnoreStaleDispatchQuestions$'
check "AC4: emits structured blocker metadata in --json and --dry-run" gotest 4 '^TestF0890AC4_StructuredBlockerMetadata$'

finish
