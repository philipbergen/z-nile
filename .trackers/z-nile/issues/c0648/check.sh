#!/usr/bin/env bash
# Acceptance checks for c0648. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0648 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0648"
GO="$ZN_ROOT/z-nile/go"
WORK="$ZN_ROOT/.cache/c0648/check-$$"

# The black-box Go cases (places_test.go) run the zn binary built from this tree by a plain `go build`, each in a
# fixture repository of its own under WORK (the checkout's .cache). A case passes only when `go test -v` names it PASS:
# a filter that matched nothing, or a skipped case, fails.
build_zn() {
  mkdir -p "$WORK" || return 1
  [[ -x $WORK/zn ]] || go -C "$GO" build -buildvcs=false -o "$WORK/zn" ./cmd/zn
}
go_case() { # <test name>
  local log="$WORK/$1.log"
  build_zn || return 1
  (cd "$A" && ZN_C0648_BIN="$WORK/zn" ZN_C0648_CACHE="$WORK/fx" ZN_C0648_TOP="$ZN_ROOT" \
    go test -count=1 -timeout 600s -v -run "^$1\$" places_test.go) >"$log" 2>&1
  local rc=$?
  grep -E '^ *--- (FAIL|SKIP)|places_test\.go:[0-9]+:|^FAIL' "$log" | head -40
  [[ $rc -eq 0 ]] && grep -qF -- "--- PASS: $1 (" "$log"
}
# The tree's own Go tests that the design names (z-nile/go), each of which must run and pass.
go_unit() { # <package> <test name>...
  local pkg=$1 log
  shift
  log="$WORK/unit-${pkg//\//_}.log"
  mkdir -p "$WORK" || return 1
  local pattern
  pattern="^($(
    IFS='|'
    echo "$*"
  ))\$"
  go -C "$GO" test -count=1 -v -run "$pattern" "./$pkg" >"$log" 2>&1
  local rc=$? name missing=0
  grep -E '^ *--- (FAIL|SKIP)|_test\.go:[0-9]+:|^FAIL' "$log" | head -40
  for name in "$@"; do
    grep -qF -- "--- PASS: $name (" "$log" || {
      echo "$pkg: $name did not run and pass"
      missing=1
    }
  done
  [[ $rc -eq 0 && $missing -eq 0 ]]
}
# The Go resolver's half of AC2 (owner_test.go, package watchmap) runs beside graph.go in a copy of z-nile/go under
# WORK, so the sequestered text is what runs and the real tree is never written.
go_owner() {
  local w="$WORK/gomod" log="$WORK/owner.log"
  mkdir -p "$w" && cp -R "$GO/." "$w/" && cp "$A/owner_test.go" "$w/internal/watchmap/c0648_owner_test.go" || return 1
  (cd "$w" && ZN_C0648_CACHE="$WORK/fx" go test -count=1 -v -run '^TestC0648GameRequiresGoThroughTheMappingPlace$' \
    ./internal/watchmap) >"$log" 2>&1
  local rc=$?
  grep -E '^ *--- (FAIL|SKIP)|_test\.go:[0-9]+:|^FAIL' "$log" | head -40
  [[ $rc -eq 0 ]] && grep -qF -- "--- PASS: TestC0648GameRequiresGoThroughTheMappingPlace (" "$log"
}
both() { # AC2: the Luau graph's rule and the Go resolver's, each run even when the other fails
  local rc=0
  lune run tests/run -- "$A/graph.spec.luau" || rc=1
  go_owner || rc=1
  return $rc
}
trap 'rm -rf "$WORK"' EXIT

check "AC1: the home rule lets portal/games.project.json mount a registered game's src/shared, src/server and src/client at its three nodes, and refuses every other \$path out of a home" \
  lune run tests/run -- "$A/home.spec.luau"
check "AC2: @game resolves through the place that maps the requiring file, default.project.json first, in tests/lib/graph.luau and in the Go resolver" \
  both
check "AC3: the spec cache's project digest of a home follows the folders its places mount, and a place that does not read turns the cache off" \
  lune run tests/run -- "$A/cache.spec.luau"
check "AC4: zn affected --static adds the home that mounts a changed folder, and refuses a place that does not read" \
  go_case TestStaticProjectsFollowMounts
check "AC5: zn affected selects the specs that watch the project file mounting a changed folder" \
  go_case TestAffectedSelectsTheMountingPlacesSpecs
check "AC6: zn roots --place-dirs <home> lists each src/ folder only a place other than default.project.json maps" \
  go_case TestPlaceDirs
check "AC7: the static-cache keys of a place follow the folders it mounts, and a place that does not read gives no key" \
  go_case TestStaticCacheKeysFollowMounts
check "AC8: the proof cache's blast radius follows the mounts in both directions, read at the revision" \
  go_case TestProofBlastRadiusFollowsMounts
check "AC9: the gate type-checks each place's own folders against that place's sourcemap, and a home with one place as before" \
  lune run tests/run -- "$A/gate.spec.luau"
check "AC10: README's home rule, zz-test's Places bullet and pickman-arch say what a place may mount, where @game resolves and what a mounted folder selects" \
  lune run tests/run -- "$A/docs.spec.luau"
finish
