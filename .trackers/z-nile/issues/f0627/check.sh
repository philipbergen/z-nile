#!/usr/bin/env bash
# Acceptance checks for f0627. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0627 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0627"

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
# checking its digest, and fails unless its TestF0627 cases ran and passed. The tests' temporary folders are under .cache too;
# nothing is written outside it. ZN_ROOT (ac.sh) is the checkout the docs test reads, read only.
gotest() { # <sha256> <test file> <package dir>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/f0627-go-$$-$RANDOM" rc
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && mkdir -p "$w/$3" && cp "$A/$2" "$w/$3/f0627_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && TMPDIR="$w.tmp" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -timeout 600s -v -run '^TestF0627' "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    # never a vacuous pass: the file's cases ran
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestF0627' "$w.out"; then
      echo "no TestF0627 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w" "$w.tmp"
  return "$rc"
}
# AC8: the touched Go packages are gofmt-clean and vet clean, their own tests pass (internal/handoff's pin the parts, the cap and the
# two sentences, and run WriterProblems over the module), the embedded z-work copy and the watch lists hold, and the acceptance
# holds no Luau.
tidy() {
  local p=(internal/handoff internal/cmd/stop internal/cmd/done internal/cmd/guardutil internal/cmd/trace internal/dispatch)
  local bad
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0627's acceptance holds Luau: z-nile work is Go only" >&2; return 1; }
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/f0627-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    cd go &&
      GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -timeout 900s "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -run '^TestDefaultWorkSkill$' ./internal/cmd/work &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -run '^TestLiveSpecsWatchEveryGoSource$' ./cmd/znlive
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}
T1=d97253851002f30eec6e52720b4741d910e6a4d6722e4e05df2b8024adc5ce97
T2=ab79cdcb0d401d86c4dbc0b201096f6890c5b447747e5476038927d9f4a83549
T3=7a7caf7e9011120754c26f1fdadf5a28247d5d9716116dd10ebeac7fe510a8d3
T4=7f5593103d0a779882530737085336ceb625e80786fb42bf4381c55d3476cb3d
T5=5b1fe871f0b805b92d1c649cdab1cd48e01b1e7027d4f2e178f8749a416d1470
T6=0898758a9df02fa91ff21cc3a7f7f9b696b639c20d13ef5c1c51b5a12a118705
T7=cd8de322201e974a20ba3ac3a5d3c78cef2d9c08b1611bdf027bb04324ce184b

check "AC1: handoff.md has dated entries of the four parts in order, at most 60 lines each, appended oldest first, and handoff.Parse names every rule an entry breaks; Render and NoteProblems give and check the four parts of a note that stands in for it" \
  gotest "$T1" handoff_test.go internal/handoff
check "AC2: handoff.WriterProblems fails a package that names escalation.md or a discarded worktree without using the four parts, and the module passes it" \
  gotest "$T2" writers_test.go internal/handoff
check "AC3: internal/handoff imports only pure standard packages and documents every exported identifier" \
  gotest "$T3" hygiene_test.go internal/handoff
check "AC4: ./zn stop names the top layer's handoff.md, warns when it has none or breaks the format, never refuses for it, and says nothing for a raft with no layer or a raise-stop" \
  gotest "$T4" stop_handoff_test.go internal/cmd/stop
check "AC5: ./zn done removes the raft's handoff.md from the landing, wherever on the layer it was committed, so main never carries one" \
  gotest "$T5" done_handoff_test.go internal/cmd/done
check "AC6: the dispatched raft step's prompt carries the read-first and write-at-stop sentences, and no other step's prompt changes" \
  gotest "$T6" prompt_handoff_test.go internal/dispatch
check "AC7: zz-execute, z-work, z-stop, the raft prompt and the README carry the sentences and say who writes at each stop, what stop prints and how the landing removes it" \
  gotest "$T7" docs_test.go internal/handoff
check "AC8: the touched Go packages are gofmt-clean and vet clean, their own tests pass, the z-work copy and the watch lists hold, and the acceptance holds no Luau" \
  tidy

finish
