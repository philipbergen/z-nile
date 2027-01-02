#!/usr/bin/env bash
# Acceptance checks for f0889. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0889 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0889"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted tmpbin="" znbin="${F0889_ZN:-}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0889 acceptance must hold no .luau files"; return 1; }
  if [[ -z $znbin ]]; then
    tmpbin=$(mktemp "${TMPDIR:-/tmp}/f0889-zn.XXXXXX") || return 1
    (cd "$PWD/go" && GOTELEMETRY=off go build -buildvcs=false -o "$tmpbin" ./cmd/zn) || { rm -f "$tmpbin"; return 1; }
    znbin="$tmpbin"
  fi
  log=$(mktemp "${TMPDIR:-/tmp}/f0889-ac${ac}.XXXXXX") || { [[ -z $tmpbin ]] || rm -f "$tmpbin"; return 1; }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0889_TOP="$ZN_ROOT" F0889_ZN="$znbin" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  [[ -z $tmpbin ]] || rm -f "$tmpbin"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  cmp -s "$PWD/skills/z-work/SKILL.md" "$PWD/go/internal/cmd/work/z-work.md" || {
    echo "z-nile/skills/z-work/SKILL.md and z-nile/go/internal/cmd/work/z-work.md differ"
    return 1
  }
  grep -q -- '--ai-concurrency' "$PWD/skills/z-work/SKILL.md" && grep -q -- '--local-concurrency' "$PWD/skills/z-work/SKILL.md" || {
    echo "z-nile/skills/z-work/SKILL.md missing dual-lane fanout flags"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/cmd/work ./internal/modtest)
}

check "AC1: zn work fanout assigns ai and local lanes, enforces default caps ai=6 and local=2 without cross-lane starvation, and reports lanes and caps" gotest 1 fanout_dual_lane_test.go '^TestF0889AC1_'
check "AC2: --ai-concurrency and --local-concurrency override caps independently, standalone --concurrency caps total with default lane caps, and conflicting/invalid flags exit non-zero" gotest 2 fanout_dual_lane_test.go '^TestF0889AC2_'
check "AC3: live zn work fanout enforces dual-lane concurrency bounds and standalone --concurrency total cap in a wave" gotest 3 fanout_dual_lane_test.go '^TestF0889AC3_'
check "AC4: path-overlap exclusion, unknown-path serialization, approval gates, and model-capability guards remain enforced across both lanes" gotest 4 fanout_dual_lane_test.go '^TestF0889AC4_'
check "AC5: Go hygiene passes and z-work skill and embedded copy stay byte-for-byte identical with dual-lane flags documented" ac5

finish
