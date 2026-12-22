#!/usr/bin/env bash
# Acceptance checks for f0505. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0505 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0505"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

# Runs one sequestered Go test file overlaid into its package inside the signal jail.
gotest() { # <package dir under go/internal> <test file> <pattern> <want cases>
  local pkg=$1 file=$2 pattern=$3 want=$4 w="$PWD/.cache/f0505-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/$pkg/f0505_$file" "$A/$file" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -overlay "$w/overlay.json" -run "$pattern" "./internal/$pkg") >"$w/out" 2>&1
  rc=$?
  cat "$w/out"
  n=$(grep -c -- '^--- PASS: TestF0505' "$w/out")
  if ((rc != 0)) || [[ $n != "$want" ]] || grep -q -- '--- SKIP:' "$w/out"; then
    echo "$n TestF0505 cases passed (want $want), exit $rc" >&2
    rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

ac5() {
  local rules=skills/zz-rules/SKILL.md s
  for s in "dispatch.fallthrough" "dispatch.fallbacks" "activities.<act>.fallbacks"; do
    grep -qF -- "$s" "$rules" || { echo "$rules lacks: $s" >&2; return 1; }
  done
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  local cache
  cache=$(go_cache) || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/cmd/guardutil ./internal/cmd/dispatch ./internal/cmd/idea)
}

check "AC1: dispatch.fallthrough defaults to true when unset, disables all fallback when false, stacks across layers, and refuses invalid values" gotest cmd/guardutil ac1_fallthrough_switch_test.go '^TestF0505AC1_' 1
check "AC2: dispatch.fallbacks and activities.<act>.fallbacks validate CLI lists, stack cleanly, replace global lists, support empty [], preserve alias/rotation/review rules, and leave legacy roles unchanged" gotest cmd/guardutil ac2_fallback_lists_test.go '^TestF0505AC2_' 1
check "AC3: ./zn dispatch honors fallthrough and fallback lists on quota, skips non-quota failures, and records each attempt's own ZN_ACTOR and history" gotest cmd/dispatch ac3_dispatch_fallthrough_test.go '^TestF0505AC3_' 1
check "AC4: ./zn idea shares fallthrough and fallback lists through guardutil.FallbackSpecsAt" gotest cmd/idea ac4_idea_fallthrough_test.go '^TestF0505AC4_' 1
check "AC5: zz-rules documents fallthrough and fallback lists, and Go hygiene and affected package tests pass" ac5

finish