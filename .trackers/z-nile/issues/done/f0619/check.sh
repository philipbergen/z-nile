#!/usr/bin/env bash
# Acceptance checks for f0619. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered Go tests: here before `./zn done`, promoted to its project's tests/acceptance/f0619 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0619"
GO="$ZN_ROOT/z-nile/go"
WORK="$ZN_ROOT/.cache/f0619/check-$$"
trap 'rm -rf "$WORK"' EXIT

# A scratch copy of the module under test with the sequestered tests in internal/f0619accept, and znlive built from it:
# the tests run there, never in the real module.
prepare() {
  [[ -x $WORK/znlive ]] && return 0
  mkdir -p "$WORK" && cp -R "$GO" "$WORK/go" && mkdir -p "$WORK/go/internal/f0619accept" &&
    cp "$A"/*_test.go "$WORK/go/internal/f0619accept/" &&
    go -C "$WORK/go" build -buildvcs=false -o "$WORK/znlive" ./cmd/znlive
}

# accept <pattern> <count>: the tests the pattern names ran, at least <count> of them passed, none failed or skipped.
accept() {
  prepare || return 1
  local log="$WORK/${1//[^A-Za-z0-9]/_}.log" passed
  (cd "$WORK/go" && F0619_ZNLIVE="$WORK/znlive" go test -count=1 -timeout 900s -v -run "$1" ./internal/f0619accept) >"$log" 2>&1
  local rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log")"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < $2)); then
    grep -E '^(=== RUN|--- |\s+\S+_test\.go:[0-9]+:|FAIL|ok )' "$log" | head -80
    echo "want $2 passing tests matching $1, got $passed (go test exit $rc)"
    return 1
  fi
}

# named <package> <count> <pattern>: the builder's own Go tests the design names, a second net under the black-box ones.
named() {
  local log="$WORK/named-${1//[^A-Za-z0-9]/_}.log" passed
  mkdir -p "$WORK"
  (go -C "$GO" test -count=1 -race -v -run "$3" "$1") >"$log" 2>&1
  local rc=$?
  passed="$(grep -cE -- "^--- PASS: ($3)" "$log")"
  ((rc == 0 && passed >= $2)) || {
    tail -n 40 "$log"
    echo "want $2 passing tests matching $3 in $1, got $passed (go test exit $rc)"
    return 1
  }
}

ac7() {
  named ./internal/mergetrain 7 'TestTrainChains|TestTrainRequeues|TestTrainGeneration|TestTrainLandingPath|TestTrainSlowPush|TestTrainOwnerGone|TestTrainClose' &&
    named ./internal/cmd/dispatch 1 'TestRunGateLandingLimit'
}

hygiene() {
  [[ -z "$(gofmt -l "$GO")" ]] || { gofmt -l "$GO"; return 1; }
  go -C "$GO" vet ./... || return 1
  go -C "$GO" run ./cmd/sigguard . || return 1
  # the train imports no command package and nothing outside the standard library and znile itself
  local outside
  outside="$(go -C "$GO" list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/mergetrain)" || return 1
  outside="$(grep -v '^$' <<<"$outside")"
  ! grep -q '^znile/internal/cmd/' <<<"$outside" || { echo "internal/mergetrain imports a command package"; return 1; }
  ! grep -qv '^znile/' <<<"$outside" || { echo "internal/mergetrain imports a module outside the standard library: $outside"; return 1; }
  go -C "$GO" test -count=1 ./internal/web ./internal/live ./internal/wire ./internal/livecmd ./internal/gitx ./internal/mergetrain \
    ./internal/cmd/done ./internal/cmd/dispatch ./internal/dispatch ./internal/cmd/guardutil ./cmd/znlive || return 1
}

docs() {
  local rules="$ZN_ROOT/z-nile/skills/zz-rules/SKILL.md" exec="$ZN_ROOT/z-nile/skills/zz-execute/SKILL.md" arch="$ZN_ROOT/z-nile/skills/zz-arch/SKILL.md"
  local f want
  for want in \
    "$rules|the \`run\` gate, always a human's unless \`auto_merge\` names \`run\`" \
    "$rules|./zn done <R-id> --match-head <head>" \
    "$rules|its top layer's pull request (\`<R-id>/<n>/<id>\`), which stays a draft" \
    "$rules|znlive's merge train" \
    "$rules|./zn done <R-id> --direct" \
    "$rules|ZN_TRAIN=off" \
    "$rules|./zn live train-status" \
    "$rules|./zn live train-cancel --raft <R-id>" \
    "$exec|lands through znlive's merge train" \
    "$arch|internal/mergetrain"; do
    f="${want%%|*}"
    grep -qF -- "${want#*|}" "$f" || { echo "${f#"$ZN_ROOT"/} does not say: ${want#*|}"; return 1; }
  done
  # the owner's opt-in stays the owner's: this raft leaves the root .models.toml as it found it
  git -C "$ZN_ROOT" diff --quiet "$(git -C "$ZN_ROOT" merge-base origin/main HEAD)" HEAD -- .models.toml ||
    { echo "the root .models.toml changed"; return 1; }
}

check "AC1: concurrent rafts land through znlive's train as chained two-parent binds of done's one shape; the daemon writes only objects" accept '^TestAC1' 2
check "AC2: speculative slots: a conflict or a failed check fails that slot alone, the slots behind re-queue, a moved main rebuilds every slot on it, a pushed landing stays landed, a watch file ahead rebuilds the bind behind, cancel and queue bounds" accept '^TestAC2' 9
check "AC3: slots verify in parallel with done's own gate, each on the commit that then lands" accept '^TestAC3' 3
check "AC4: pull requests reconcile after the push and never hold the next landing; gh failures warn; every landing records its duration" accept '^TestAC4' 3
check "AC5: refusals come before the train, the daemon never advances main, a named daemon's root is --repo-root only, opt-outs land directly, a bound raft is finished not landed twice" accept '^TestAC5' 6
check "AC6: the run gate lands only under auto_merge run, through zn done pinned to the judged head, never gh pr merge; .models.toml accepts run" accept '^TestAC6' 4
check "AC7: the builder's train, wire and gate tests pass, and the dispatcher's own limit on the landing it runs" ac7
check "AC8: hygiene: gofmt, vet, sigguard, the approval and route guards, stdlib-only train, the touched packages' tests" hygiene
check "AC9: the skills document the train, its opt-outs and the run gate; the root .models.toml is unchanged" docs

finish
