#!/usr/bin/env bash
# Acceptance checks for d0775. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0775 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0775"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

copy() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/d0775-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac1_promote_test.go" "$WORK/go/internal/cmd/check/d0775_ac1_promote_test.go" || return 1
  cp "$A/ac2_done_test.go" "$WORK/go/internal/cmd/done/d0775_ac2_done_test.go" || return 1
  cp "$A/ac3_bindvet_test.go" "$WORK/go/internal/trackerstate/d0775_ac3_bindvet_test.go" || return 1
}

lint_acceptance() {
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0775 acceptance must hold no .luau files"; return 1; }
}

probes() {
  local n=$1 pkg=$2 log extra_path=""
  lint_acceptance || return 1
  copy || return 1
  if ((n == 1 || n == 2)); then
    mkdir -p "$WORK/stubs" || return 1
    for tool in lune stylua selene luau-lsp rojo; do
      printf '#!/usr/bin/env bash\necho "%s 1.0.0"\n' "$tool" >"$WORK/stubs/$tool" && chmod 755 "$WORK/stubs/$tool" || return 1
    done
    extra_path="$WORK/stubs:"
  fi
  log="$WORK/ac$n-${pkg//\//_}.log"
  (source "$FENCE" && cd "$WORK/go" && PATH="${extra_path}${PATH}" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestD0775AC${n}_" "./$pkg") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -q -- "--- PASS: TestD0775AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

ac4() {
  local log rc
  lint_acceptance || return 1
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/d0775-ac4.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0775_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestD0775AC4_" "$A/ac4_r0371_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestD0775AC4_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f -- "$log"
    return 1
  fi
  rm -f -- "$log"
}

ac5() {
  local unformatted hwork log rc
  lint_acceptance || return 1
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  mkdir -p "$PWD/.cache" || return 1
  hwork=$(mktemp -d "$PWD/.cache/d0775-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/modtest ./internal/trackerstate ./internal/proofcache ./internal/watchmap ./internal/cmd/deliveryutil ./internal/cmd/done ./internal/cmd/check ./internal/cmd/audit) >"$log" 2>&1
  rc=$?
  if ((rc != 0)); then
    tail -n 80 "$log"
  fi
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: PromotedItems includes the raft itself, promote-check includes raft acceptance on non-early/final runs, omits it on early/partial runs, and disables proof-cache read/write when omitted" probes 1 internal/cmd/check
check "AC2: non-early done promotes raft acceptance, synthesizes watch.txt for raft specs, runs raft specs, rolls back newly created empty dirs across member and raft, skips on early landing, and gates proof-cache reuse" probes 2 internal/cmd/done
check "AC3: VetBindCommit accepts valid raft acceptance promotion (including cross-project and valid synthesized watch.txt) and rejects tampered, dropped, duplicated-in-done, extra, wrong-home, active-leftover, or invalid synthesized watch.txt cases" probes 3 internal/trackerstate
check "AC4: R0371 acceptance is promoted to z-nile/tests/acceptance/R0371 with watch.txt passing watch-check and completed audit with zero R0371 errors" ac4
check "AC5: Go formatting, vet, sigguard, and affected package tests pass with no .luau files in acceptance/" ac5

finish