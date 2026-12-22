#!/usr/bin/env bash
# Acceptance checks for f0731. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0731 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0731"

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
# Runs one sequestered Go test file from a copy of go/ under the home's .cache, beside the named package's own files,
# inside pickman_signal_jail, and fails unless its TestF0731 case ran and passed.
gotest() { # <sha256> <test file> <package dir> <run pattern>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/f0731-go-$$-$RANDOM" rc
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && mkdir -p "$w/$3" && cp "$A/$2" "$w/$3/f0731_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && TMPDIR="$w.tmp" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$4" "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestF0731' "$w.out"; then
      echo "no TestF0731 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w" "$w.tmp"
  return "$rc"
}
# AC5: stdlib-only internal/obsolescence, no Luau in acceptance/, gofmt, go vet, go test, and modtest (watch list + guards).
tidy() {
  local p=(internal/obsolescence internal/cmd/deliveryutil internal/cmd/done)
  local bad imports
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0731's acceptance holds Luau: z-nile work is Go only" >&2; return 1; }
  [[ -d go/internal/obsolescence ]] || { echo "missing go/internal/obsolescence" >&2; return 1; }
  imports=$(cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go list -f '{{range .Imports}}{{println .}}{{end}}' ./internal/obsolescence) || return 1
  if printf '%s\n' "$imports" | grep -qE '^(znile/|os/exec$)'; then
    echo "internal/obsolescence must import only pure standard library packages, found:" >&2
    printf '%s\n' "$imports" | grep -E '^(znile/|os/exec$)' >&2
    return 1
  fi
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/f0731-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    cd go &&
      GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 900s "${p[@]/#/./}" ./internal/modtest
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

T1=676087ea627591120479b95b4451a4935e6b41e0954bf07b5d67bc3f51061178
T2=eb714b2366e390af6db986fb4099f036ff8333962f19bcf68b47ccf0d0129f9f
T3=2e5c3657e8f500fc0a5801d874b7de8d1531f619662586f7a9094c94d88a41db
T4=7619638a0a9ce031751318ec9a592c4aae82e5fe521d143f78f2dbd6a62a0349

check "AC1: obsolescence.Scan flags explicit-supersede, target-deleted, duplicate-title, and targets-covered candidates with priority deduplication and exclusions" \
  gotest "$T1" scan_test.go internal/obsolescence '^TestF0731Scan$'
check "AC2: ParseDiffTree excludes .trackers/, FormatStdout and FormatPRSection stay empty on 0 candidates, and MergePRSection replaces idempotently with escaped table cells" \
  gotest "$T2" format_test.go internal/obsolescence '^TestF0731Format$'
check "AC3: RunObsolescenceSweep scans backlog roots read-only across path conventions and UpdateObsolescencePR edits --state all PRs preserving body and warning on gh failure" \
  gotest "$T3" adapter_test.go internal/cmd/deliveryutil '^TestF0731Adapter$'
check "AC4: done runs the sweep post-push without modifying backlog tickets, prints candidates to stdout, and updates the landed PR body strictly post-push" \
  gotest "$T4" done_test.go internal/cmd/done '^TestF0731Done$'
check "AC5: internal/obsolescence is stdlib-only, acceptance has no Luau, touched packages pass gofmt, go vet, go test, and internal/modtest" \
  tidy

finish
