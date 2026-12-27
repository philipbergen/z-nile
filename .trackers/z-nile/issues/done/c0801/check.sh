#!/usr/bin/env bash
# Acceptance checks for c0801. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0801 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0801"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

gotest_file() { # <package dir under go/internal> <src file path> <overlay name> <pattern> <pass prefix> <want cases>
  local pkg=$1 src=$2 oname=$3 pattern=$4 prefix=$5 want=$6 w="$PWD/.cache/c0801-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/$pkg/$oname" "$src" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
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

ac2() {
  gotest_file cmd/guardutil "$PWD/tests/acceptance/f0661/rotation_test.go" c0801_f0661_rotation_test.go '^TestF0661' TestF0661 17 &&
    gotest_file cmd/work "$PWD/tests/acceptance/f0661/work_test.go" c0801_f0661_work_test.go '^TestF0661' TestF0661 3 &&
    gotest_file cmd/guardutil "$PWD/tests/acceptance/f0505/ac2_fallback_lists_test.go" c0801_f0505_ac2_test.go '^TestF0505AC2_' TestF0505AC2_ 1
}

docs() {
  local rules=skills/zz-rules/SKILL.md models="$ZN_ROOT/.models.toml" s
  for s in "strict preference order" "first entry" "entry=<i>/<n>" "[clis.<cli>.review]" "a review on the model that wrote the text is allowed, not preferred"; do
    grep -qF -- "$s" "$rules" || { echo "$rules lacks: $s" >&2; return 1; }
  done
  ! grep -qF "a list rotates: the entry at (activity ordinal + ticket number) mod its length" "$rules" || {
    echo "$rules still documents ticket-index rotation" >&2
    return 1
  }
  for s in "strict preference order" "same-model=yes" "(review.light)" "(review.heavy)"; do
    grep -qF -- "$s" "$models" || { echo "$models lacks: $s" >&2; return 1; }
  done
  ! grep -qF "# A level may be a list: it rotates by ticket" "$models" || {
    echo "$models still documents ticket-index rotation" >&2
    return 1
  }
}

hygiene() {
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  local cache
  cache=$(go_cache) || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/cmd/guardutil ./internal/cmd/dispatch ./internal/cmd/idea ./internal/cmd/model ./internal/cmd/work ./internal/cmd/approve ./internal/cmd/query ./internal/setup)
}

check "AC1: guardutil resolves multi-entry model lists in strict preference order (first entry for writers and aliases, first non-author entry for reviews, regardless of turn)" gotest_file cmd/guardutil "$A/preference_order_test.go" c0801_preference_order_test.go '^TestC0801AC1_' TestC0801AC1_ 1
check "AC2: promoted f0661 and f0505 Go acceptance specs pass under strict preference order" ac2
check "AC3: promoted Luau acceptance specs narrowed for strict preference order pass end to end" lune run tests/run -- tests/acceptance/f0661/cli.spec.luau tests/acceptance/f0661/narrowed.spec.luau tests/acceptance/c0494/lineup-invariants.spec.luau tests/acceptance/c0500/promoted-specs.spec.luau tests/acceptance/c0492/docs-wording.spec.luau tests/acceptance/f0612/model-defaults.spec.luau
check "AC4: zz-rules and .models.toml document strict preference order and keep c0492 wording pins" docs
check "AC5: Go hygiene and unit tests pass for touched packages" hygiene

finish
