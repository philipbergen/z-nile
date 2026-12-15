#!/usr/bin/env bash
# Acceptance checks for f0532. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0532 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0532"

# The digest of files as prep wrote them, ids masked so `./zn ready` and `./zn done` path rewrites cannot change it.
digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }
same() { # <sha256> <files...>
  local want=$1 got
  shift
  got=$(digest "$@")
  [[ $got == "$want" ]] && return 0
  echo "digest mismatch for $* : got $got" >&2
  return 1
}
# Runs one sequestered Go test file from a copy of z-nile/go under the home's .cache, beside the named package's own files, after
# checking its digest, and fails unless its TestF0532 cases ran and passed. Nothing is written outside .cache.
gotest() { # <sha256> <test file> <package dir>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/f0532-go-$$-$RANDOM" rc
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && cp "$A/$2" "$w/$3/f0532_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -v -run '^TestF0532' "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    # never a vacuous pass: the file's cases ran
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestF0532' "$w.out"; then
      echo "no TestF0532 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w"
  return "$rc"
}
# AC6: the touched packages are gofmt-clean and vet clean, and the skills document the section and the attempts log.
tidy() {
  local p=(internal/leadtime internal/cmd/leadfacts internal/cmd/rulings internal/cmd/metrics internal/cmd/dispatch internal/cmd/spendutil)
  local bad
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  (cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}") || return 1
  grep -q 'Lead time by bucket' skills/zz-stats/SKILL.md || { echo "zz-stats does not document the lead-time section" >&2; return 1; }
  grep -q 'attempts\.tsv' skills/zz-rules/SKILL.md || { echo "zz-rules' Run state does not name attempts.tsv" >&2; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0532's acceptance holds Luau" >&2; return 1; }
}
L1=5f75d151a6309832fd191ecf99e9cfb1b22d426e8011b9ae500fb02c92d0dbf8
L2=b3850b1a5f0ef3f384ba6fe067b4f324362861b35f4c64d20b93ea963a376564
L3=7ec414ad1b3bf5ca4fc0e6c54fc82282a5a0effe4fb211c8da49b19aa141d413
L4=42d2e788fc23a4d1d9f5d3e3fc17b9a05566e59f1d36154482e2d0cd2d4a79c8
L5=f6962c14079f14526c6caeee9abe1c83c754333e6075abfa2cbb22c8d0bdc9da

check "AC1: internal/leadtime gives every second of a window to exactly one bucket by precedence, the rest to quota wait unavailable or unclassified, sums shares over the summed lead time, names no bottleneck while any ticket is unavailable, and builds the approval, Open-to-the-human, dispatch and spend spans as the Design says" \
  gotest "$L1" leadtime_test.go internal/leadtime
check "AC2: the dispatcher logs every attempt it records, with its start, end and questions flag, in attempts.tsv beside state.json, marks attempts-since once in the dispatch home, and leaves state.json's shape as it was" \
  gotest "$L2" dispatch_times_test.go internal/cmd/dispatch
check "AC3: ./zn metrics prints the lead-time section after the rework lines: a row per registered project and one for all, each bucket's share, the bottleneck or why there is none, the tickets not counted, the quota availability and the spend rows with no span, and changes nothing in the checkout" \
  gotest "$L3" metrics_leadtime_test.go internal/cmd/metrics
check "AC4: internal/cmd/rulings reads approval.md's rows as rulings in time, file and row order, reads no ruling from a missing file and names the file that does not parse" \
  gotest "$L4" rulings_test.go internal/cmd/rulings
check "AC5: internal/leadtime imports only pure standard packages and nothing of z-nile, and documents every exported identifier" \
  gotest "$L5" hygiene_test.go internal/leadtime
check "AC6: the touched Go packages are gofmt-clean and vet clean, zz-stats documents the lead-time section, zz-rules names attempts.tsv, and the acceptance holds no Luau" \
  tidy

finish
