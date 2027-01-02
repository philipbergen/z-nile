#!/usr/bin/env bash
# Acceptance checks for c0896. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0896"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 base_file=${3:-} cache tmp log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted" >&2; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0896 acceptance must hold no .luau files" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/c0896-${ac}.XXXXXX") || return 1
  log="$tmp/test.log"
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        C0896_TOP="$ZN_ROOT" C0896_TARGET="" C0896_BASE_FILE="$base_file" \
        ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
        pickman_signal_jail -- go test -count=1 -timeout 240s -v -run "$want" "$A/board_no_open_test.go"
  ) >"$log" 2>&1
  rc=$?
  local name="${want#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rc=1
  fi
  rm -rf "$tmp"
  return "$rc"
}

ac2() {
  local base_file="" tmp="" rc=0
  if [[ $A == "$HERE/acceptance" ]]; then
    local base
    base=$(git -C "$ZN_ROOT" merge-base HEAD origin/main) || return 1
    mkdir -p "$PWD/.cache"
    tmp=$(mktemp -d "$PWD/.cache/c0896-base.XXXXXX") || return 1
    base_file="$tmp/cli_block_resolve_test.go"
    git -C "$ZN_ROOT" show "$base:z-nile/tests/acceptance/c0250/cli_block_resolve_test.go" >"$base_file" || { rm -rf "$tmp"; return 1; }
  fi
  gotest ac2 '^TestC0896AC2_FixturePreservedAndFormatted$' "$base_file" || rc=$?
  [[ -z $tmp ]] || rm -rf "$tmp"
  return "$rc"
}

check "AC1: c0250's board fixture wraps {{MARKED}} in <script>{{MARKED}}</script> and TestC0250CLIBoardListStatusRaftPlanFold passes with -O without invoking open or xdg-open" \
  gotest ac1 '^TestC0896AC1_BoardTestDoesNotLaunchBrowserAndWrapsMarked$'
check "AC2: z-nile/tests/acceptance/c0250/cli_block_resolve_test.go is gofmt-clean, retains all TestC0250CLI* cases, and (while sequestered) changes only the two targeted lines from merge-base" \
  ac2

finish
