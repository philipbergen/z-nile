#!/usr/bin/env bash
# Acceptance checks for c0788. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0788 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0788"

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
# inside pickman_signal_jail, and fails unless the named TestC0788 case ran and passed.
gotest() { # <sha256> <test file> <package dir> <run pattern>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/c0788-go-$$-$RANDOM" rc
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && mkdir -p "$w/$3" && cp "$A/$2" "$w/$3/c0788_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && TMPDIR="$w.tmp" ZN_ROOT="$ZN_ROOT" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$4" "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestC0788' "$w.out"; then
      echo "no TestC0788 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w" "$w.tmp"
  return "$rc"
}
# AC4: pure internal/explainer (stdlib only), no Luau in acceptance/, gofmt, go vet, go test, modtest, and f0339 template regression.
tidy() {
  local p=(internal/explainer internal/cmd/explain internal/cmd/approve)
  local bad imports
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0788's acceptance holds Luau: z-nile work is Go only" >&2; return 1; }
  imports=$(cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go list -f '{{range .Imports}}{{println .}}{{end}}' ./internal/explainer) || return 1
  if printf '%s\n' "$imports" | grep -qE '^(znile/internal/cmd/|os(/exec)?$)'; then
    echo "internal/explainer must stay pure (no internal/cmd/, os, or os/exec), found:" >&2
    printf '%s\n' "$imports" | grep -E '^(znile/internal/cmd/|os(/exec)?$)' >&2
    return 1
  fi
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/c0788-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    cd go &&
      GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" ZN_ROOT="$ZN_ROOT" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 600s "${p[@]/#/./}" ./internal/modtest &&
      TMPDIR="$t" ZN_ROOT="$ZN_ROOT" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -run '^TestAC3_TemplateUsageDocsAndWatchCoverage$' "$ZN_ROOT/z-nile/tests/acceptance/f0339/docs_and_template_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

T1=a8b9ce68f42a22a3a3e89ad20036a5b1adfaba2093e11a2e2647100d402097f3

check "AC1: explainer.CheckSelfContained and explainer.Check allow strictly local relative <a href=\"mockup/...\"> links and embedded data:image PNG/WebP frames" \
  gotest "$T1" mockup_slots_test.go internal/explainer '^TestC0788AC1$'
check "AC2: explainer.CheckSelfContained and explainer.Check refuse external schemes, traversal, protocol-relative, backslash, encoded bypasses, iframe, script, and non-<a> FetchAttrs" \
  gotest "$T1" mockup_slots_test.go internal/explainer '^TestC0788AC2$'
check "AC3: z-nile/templates/explainer.html defines zero-purple .wireframe and .mock-frame slots, keeps exactly 2 unmodified problems, and passes Check when uncommented" \
  gotest "$T1" mockup_slots_test.go internal/explainer '^TestC0788AC3$'
check "AC4: internal/explainer stays pure, acceptance/ holds no Luau, and touched Go packages, modtest, and f0339 template regression pass gofmt, go vet, and go test under pickman_signal_jail" \
  tidy

finish