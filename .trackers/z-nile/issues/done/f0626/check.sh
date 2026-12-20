#!/usr/bin/env bash
# Acceptance checks for f0626. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0626 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0626"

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
# checking its digest, and fails unless its TestF0626 cases ran and passed. Nothing is written outside .cache.
gotest() { # <sha256> <test file> <package dir>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/f0626-go-$$-$RANDOM" rc
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && cp "$A/$2" "$w/$3/f0626_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -v -run '^TestF0626' "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    # never a vacuous pass: the file's cases ran
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestF0626' "$w.out"; then
      echo "no TestF0626 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w"
  return "$rc"
}
# AC6: the touched packages are gofmt-clean and vet clean, zz-stats documents the section, and the acceptance holds no Luau.
tidy() {
  local p=(internal/trust internal/cmd/trustfacts internal/cmd/rulings internal/cmd/metrics)
  local bad
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  (cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}") || return 1
  grep -q 'Trust streaks' skills/zz-stats/SKILL.md || { echo "zz-stats does not document the trust streaks section" >&2; return 1; }
  grep -q 'ApprovedUnchanged' skills/zz-stats/SKILL.md || { echo "zz-stats does not name the shared definition trust.ApprovedUnchanged" >&2; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0626's acceptance holds Luau" >&2; return 1; }
}
T1=f95239555ff5f70077d1174abee142a1a0285e7e96adcaae6a3d0f91fea520ba
T2=81383b3489f4e34d9a632f34ad9a15d45f349c7676b022d1ddaa080a0edc083a
T3=e1d6d499092a50665bf54d3fbb59e83e6465ede1d6f2f4b906e2457c9f1f62af
T4=3c351fe6bdfe1c23a9a104427b4fcdc6387eb64ce78b3d9e1479baa491d1fda0
T5=42f305e54a9765658ad9902c59d28ec95488f7ec1adfc7268717267e01f3f38b

check "AC1: internal/trust puts each guess and ticket in its category, says when a guess is approved unchanged, orders the rulings by time, file and row, counts each approval and guess approved unchanged, resets on a change as the Design says, and marks a category ready at 10 in a row" \
  gotest "$T1" trust_test.go internal/trust
check "AC2: internal/trust imports only pure standard packages and nothing of z-nile, and documents every exported identifier" \
  gotest "$T2" hygiene_test.go internal/trust
check "AC3: internal/cmd/rulings reads rework.md entries as change and rework rulings with their guess, stage and number, keeps an approval row's guesses hash, leaves Files and Load to approval.md, and names a rework.md that does not parse" \
  gotest "$T3" rulings_trust_test.go internal/cmd/rulings
check "AC4: internal/cmd/trustfacts reads an issue's risk, guesses and rulings, finds the version of guesses.md each approval approved, and reads no ticket from a folder with no ruling" \
  gotest "$T4" trustfacts_test.go internal/cmd/trustfacts
check "AC5: ./zn metrics prints the trust streaks after the lead-time section: per category the current and longest streak, the last reset and the ready mark, what it read and could not count, changes nothing in the checkout, and names a rework.md that does not parse" \
  gotest "$T5" metrics_trust_test.go internal/cmd/metrics
check "AC6: the touched Go packages are gofmt-clean and vet clean, zz-stats documents the trust streaks section and trust.ApprovedUnchanged, and the acceptance holds no Luau" \
  tidy

finish
