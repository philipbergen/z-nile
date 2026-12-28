#!/usr/bin/env bash
# Acceptance checks for c0842. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0842 after it
A="$HERE/acceptance"
SEQ=0
if [[ -d $A ]]; then
  SEQ=1
else
  A="$PWD/tests/acceptance/c0842"
fi
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  w="$PWD/.cache/c0842-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module c0842accept\n\ngo 1.24\n' >"$w/go.mod"
  cp "$A/remove_god_wording_test.go" "$w/remove_god_wording_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0842-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      C0842_REPO_ROOT="$ZN_ROOT" GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    echo "run_go_ac failed: name=${name} rc=${rc}"
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

run_ac3() {
  if ((SEQ == 1)); then
    local base
    base=$(git merge-base origin/main HEAD) || {
      echo "cannot resolve merge-base with origin/main"
      return 1
    }
    git diff --quiet "$base" -- app/elk.bundled.js || {
      echo "app/elk.bundled.js must remain unchanged (Non-goal)"
      return 1
    }
  fi
  run_go_ac '^TestAC3_AppNodeChecksPass$'
}

check "AC1: z-nile/app/live.js and tributaries.toml have zero god wording and z-nile/app/index.html has only the single #/god -> plan router alias" \
  run_go_ac '^TestAC1_NoGodWordingExceptSingleRouterAlias$'
check "AC2: SURFACES registers plan at #/plan (Grand Plan), R.plan replaces R.god, #/god redirects to #/plan, and token-bearing routes preserve owner token" \
  run_go_ac '^TestAC2_PlanRouteAndGodRedirect$'
check "AC3: all five app node checks pass against z-nile/app (and elk.bundled.js stays unchanged while sequestered)" \
  run_ac3

finish
