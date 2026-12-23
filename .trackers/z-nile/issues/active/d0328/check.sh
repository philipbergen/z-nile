#!/usr/bin/env bash
# Acceptance checks for d0328. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered Go tests: here before `./zn done`, promoted to its project's tests/acceptance/d0328 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0328"
FENCE="$PWD/lib/fence.sh"
GO="$ZN_ROOT/z-nile/go"
WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

goenv() { env GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off "$@"; }

prepare() {
  [[ -n $WORK && -x $WORK/zn ]] && return 0
  mkdir -p "$ZN_ROOT/.cache" || return 1
  WORK=$(mktemp -d "$ZN_ROOT/.cache/d0328-check.XXXXXX") || return 1
  cp -R "$GO" "$WORK/go" &&
    mkdir -p "$WORK/go/internal/d0328accept" &&
    cp "$A"/*_test.go "$WORK/go/internal/d0328accept/" &&
    goenv go -C "$WORK/go" build -buildvcs=false -o "$WORK/zn" ./cmd/zn
}

accept() {
  local want=$1 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0328 acceptance must hold no .luau files"; return 1; }
  prepare || return 1
  log="$WORK/${want//[^A-Za-z0-9]/_}.log"
  (source "$FENCE" && cd "$WORK/go" && D0328_ZN="$WORK/zn" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" ./internal/d0328accept) >"$log" 2>&1
  rc=$?
  local name="${want#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    return 1
  fi
}

hygiene() {
  local bad
  bad=$(gofmt -l "$GO/internal/cmd/guardutil" "$GO/internal/cmd/spend" "$GO/internal/cmd/spendutil" "$A"/*.go) || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0328 acceptance must hold no .luau files" >&2; return 1; }
  (source "$FENCE" && cd "$GO" && goenv go vet ./internal/cmd/guardutil ./internal/cmd/spend ./internal/cmd/spendutil && goenv go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/cmd/guardutil ./internal/cmd/spendutil ./internal/cmd/spend)
}

check "AC1: ./zn spend run from a .worktree/prep_d0328 directory measures model, tokens, and AI time from the real Claude project folder" accept '^TestD0328AC1_SpendMeasuresWorktreeClaudeSession$'
check "AC2: guardutil.SessionSpan and guardutil.SessionRunning strip trailing '/' and map only '/' and '.' to '-' without matching trailing '-', unmapped '.', or mapped '_' decoys" accept '^TestD0328AC2_SessionSpanAndRunningMapOnlySlashAndDot$'
check "AC3: hygiene: gofmt, vet, sigguard, zero Luau in acceptance, and guardutil/spendutil/spend tests pass" hygiene

finish
