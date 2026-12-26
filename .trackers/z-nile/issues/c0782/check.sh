#!/usr/bin/env bash
# Acceptance checks for c0782. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0782 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0782"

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
# inside pickman_signal_jail, and fails unless the named TestC0782 case ran and passed.
gotest() { # <sha256> <test file> <package dir> <run pattern>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/c0782-go-$$-$RANDOM" rc
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && mkdir -p "$w/$3" && cp "$A/$2" "$w/$3/c0782_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && TMPDIR="$w.tmp" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$4" "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestC0782' "$w.out"; then
      echo "no TestC0782 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w" "$w.tmp"
  return "$rc"
}
# AC5: stdlib-only internal/trackerfmt, no Luau in acceptance/, gofmt, go vet, go test, and modtest.
tidy() {
  local p=(internal/trackerfmt internal/cmd/query internal/cmd/done internal/cmd/approve internal/cmd/work)
  local bad imports
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0782's acceptance holds Luau: z-nile work is Go only" >&2; return 1; }
  imports=$(cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go list -f '{{range .Imports}}{{println .}}{{end}}' ./internal/trackerfmt) || return 1
  if printf '%s\n' "$imports" | grep -qE '^(znile/internal/cmd/|os/exec$)'; then
    echo "internal/trackerfmt must stay pure (no internal/cmd/ or os/exec), found:" >&2
    printf '%s\n' "$imports" | grep -E '^(znile/internal/cmd/|os/exec$)' >&2
    return 1
  fi
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/c0782-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    cd go &&
      GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 600s "${p[@]/#/./}" ./internal/modtest
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

T1=191023012424550019e04f6f12e66d4e55f930954a3e93cdcee0b6785a31e410
T2=4f3d5f0257f261f69245b407b381bfbdd07aa34c43490d44ec42e2b2dc182f33

check "AC1: query.CheckRaftAcceptance allows declared digest-only edits to done/<id>/check.sh for multiline pinned, gotest, and same-with-||-return formats with bare or backticked Overrides" \
  gotest "$T1" done_check_digest_test.go internal/cmd/query '^TestC0782AC1$'
check "AC2: query.CheckRaftAcceptance refuses done/<id>/check.sh edits for prose-only mentions, non-chore targets, feature-to-chore self-promotion, undeclared hashed files, changed Overrides, chores outside bindIssues, isolated active/backlog/moved check.sh, and symlinks" \
  gotest "$T1" done_check_digest_test.go internal/cmd/query '^TestC0782AC2$'
check "AC3: query.CheckRaftAcceptance refuses non-digest line edits, mismatched digest hex, valid digest updates whose hashed files did not change, and renamed digest variables, naming the broken rule" \
  gotest "$T1" done_check_digest_test.go internal/cmd/query '^TestC0782AC3$'
check "AC4: zn done --stage succeeds for a declared digest-only done/<id>/check.sh override and refuses undeclared or mismatched overrides" \
  gotest "$T2" done_cmd_digest_test.go internal/cmd/done '^TestC0782AC4$'
check "AC5: internal/trackerfmt stays pure, acceptance/ has no Luau, and touched Go packages plus modtest pass gofmt, go vet, and go test under pickman_signal_jail" \
  tidy

finish
