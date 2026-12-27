#!/usr/bin/env bash
# Acceptance checks for f0803. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0803 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0803"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_file() { # <package dir under go/internal> <src file path> <overlay name> <pattern> <pass prefix> <want cases> [build_zn]
  local pkg=$1 src=$2 oname=$3 pattern=$4 prefix=$5 want=$6 build_zn=${7:-0} w="$PWD/.cache/f0803-go-$$-$RANDOM" cache rc n zn_bin=""
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  if [[ $build_zn == 1 ]]; then
    zn_bin="$w/zn"
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
      go -C "$PWD/go" build -o "$zn_bin" ./cmd/zn || { rm -rf "$w"; return 1; }
  fi
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/$pkg/$oname" "$src" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false ZN_F0803_BIN="$zn_bin" \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -overlay "$w/overlay.json" -run "$pattern" "./internal/$pkg") >"$w/out" 2>&1
  rc=$?
  cat "$w/out"
  n=$(grep -c -- "^--- PASS: $prefix" "$w/out")
  if ((rc != 0)) || [[ $n != "$want" ]] || grep -q -- '--- SKIP:' "$w/out"; then
    echo "$n $prefix cases passed (want $want), exit $rc" >&2
    rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

approval_both_check() {
  local doc origin_doc
  doc="$(cd "$ZN_ROOT" && ./zn find f0803)/f0803.md"
  grep -q '^approval: both$' "$ZN_ROOT/$doc" || {
    echo "$ZN_ROOT/$doc missing approval: both in frontmatter" >&2
    return 1
  }
  origin_doc="$( (cd "$ZN_ROOT" && git ls-tree -r --name-only origin/main -- .trackers/z-nile/issues) | grep -E '/f0803/f0803\.md$' | head -n 1 )"
  if [[ -n $origin_doc ]]; then
    git -C "$ZN_ROOT" show "origin/main:$origin_doc" | grep -q '^approval: both$' || {
      echo "origin/main:$origin_doc missing approval: both in frontmatter" >&2
      return 1
    }
  fi
  gotest_file cmd/model "$A/consent_test.go" f0803_consent_test.go '^TestF0803AC5_' TestF0803AC5_ 1 0
}

hygiene_and_specs() {
  local cache out rc=0
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  cache=$(go_cache) || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" vet ./... || return 1
  GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go -C "$PWD/go" run ./cmd/sigguard . || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s \
      ./internal/trackerfmt ./internal/boundcmd ./internal/publish ./internal/trackerstate \
      ./internal/cmd/guardutil ./internal/cmd/query ./internal/cmd/rework \
      ./internal/cmd/model ./internal/cmd/work ./internal/cmd/dispatch \
      ./internal/cmd/commit ./internal/cmd/spend ./internal/cmd/idea ./cmd/zn ./internal/modtest) || return 1
  out=$(env ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0488/treehash.spec.luau 2>&1) || rc=$?
  printf '%s\n' "$out"
  if ((rc != 0)) || printf '%s\n' "$out" | grep -qE -- 'skipped |0 passed'; then
    echo "c0488/treehash.spec.luau failed or skipped (exit $rc)" >&2
    return 1
  fi
}

check "AC1: zn model --consent enforces human-terminal guards, one-step-down rows, and publish/trackerstate ledger invariants" gotest_file cmd/model "$A/consent_test.go" f0803_consent_test.go '^TestF0803AC1_' TestF0803AC1_ 1 1
check "AC2: substitution never replaces final-review, unverified CLIs are blocked from ultra and final-review, malformed/stale consent and fallback stay fail-closed" gotest_file cmd/model "$A/consent_test.go" f0803_consent_test.go '^TestF0803AC2_' TestF0803AC2_ 1 1
check "AC3: substituted runs record substitution on zn model output, spend/commit rows, and deduplicated guesses" gotest_file cmd/model "$A/consent_test.go" f0803_consent_test.go '^TestF0803AC3_' TestF0803AC3_ 1 1
check "AC4: interactive work next prompts with missing tier, eligible stand-in, and exact consent command while headless/non-TTY exits 1" gotest_file cmd/work "$A/work_gap_test.go" f0803_work_gap_test.go '^TestF0803AC4_' TestF0803AC4_ 1 1
check "AC5: f0803 sets approval: both and trackerfmt enforces pre-code plus post-code approval" approval_both_check
check "AC6: Go hygiene, touched package unit tests, and c0488/treehash.spec.luau pass" hygiene_and_specs

finish
