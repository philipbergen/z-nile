#!/usr/bin/env bash
# Acceptance checks for f0618. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered files: here before `./zn done`, promoted to its project's tests/acceptance/f0618 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0618"
FENCE="$PWD/lib/fence.sh"

# Every check is a `go test` case (z-nile is Go only). The in-package probes reach znile/internal/*, which no module
# outside znile may import, so they run in one copy of z-nile/go under z-nile/.cache, made once per run: AC1's in
# internal/gitx, AC2-AC6's in internal/porttest with porttest_helpers_test.go (porttest's fixtures drive the zn built
# from this tree under <checkout>/.cache/port). The black-box files run as command-line tests from z-nile/go. Every go
# test runs inside the signal jail, as the gate runs them.
WORK=""
trap '[[ -n $WORK ]] && rm -rf "$WORK"' EXIT

copy() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/f0618-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac1_gitx_plumbing_test.go" "$WORK/go/internal/gitx/f0618_ac1_test.go" || return 1
  local f
  for f in porttest_helpers ac2_close_rework ac3_approve ac4_capture ac5_prep_raft ac6_dispatch; do
    cp "$A/${f}_test.go" "$WORK/go/internal/porttest/f0618_${f}_test.go" || return 1
  done
}

# gotest <log> <dir> <go test args...>: go test in dir, in the jail; prints the log's tail when it fails.
gotest() {
  local log=$1 dir=$2
  shift 2
  (source "$FENCE" && cd "$dir" && GOTELEMETRY=off F0618_TOP="$ZN_ROOT" pickman_signal_jail -- go test "$@") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
}

# probes <n> <package>: AC n's in-package tests in the copy; each must run and pass, none skip.
probes() {
  local n=$1 pkg=$2
  copy || return 1
  gotest "$WORK/ac$n.log" "$WORK/go" -count=1 -v -timeout 1800s -run "^TestF0618AC${n}_" "./$pkg" || return 1
  grep -q -- "--- PASS: TestF0618AC${n}_" "$WORK/ac$n.log" && ! grep -qE -- "--- (FAIL|SKIP): " "$WORK/ac$n.log" || {
    tail -n 80 "$WORK/ac$n.log"
    return 1
  }
}

# blackbox <n> <file>: a command-line test of this AC from z-nile/go; it must run and pass.
blackbox() {
  local n=$1 file=$2 log
  copy || return 1
  log="$WORK/ac$n-$file.log"
  gotest "$log" "$PWD/go" -count=1 -v -timeout 1800s -run "^TestF0618AC${n}_" "$A/$file" || return 1
  grep -q -- "--- PASS: TestF0618AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

# suites <package>...: the packages' own suites, in the copy.
suites() {
  copy || return 1
  gotest "$WORK/suites.log" "$WORK/go" -count=1 "$@"
}

ac1() { probes 1 internal/gitx && suites ./internal/gitx ./internal/publish ./internal/plumbing ./internal/cmd/doctor; }
ac2() { probes 2 internal/porttest && suites ./internal/cmd/closecmd ./internal/cmd/rework; }
ac3() { probes 3 internal/porttest && suites ./internal/cmd/approve; }
ac4() { probes 4 internal/porttest && suites ./internal/cmd/land ./internal/cmd/idea ./internal/cmd/guess ./internal/cmd/newcmd ./internal/cmd/stage; }
ac5() {
  probes 5 internal/porttest && blackbox 5 ac5_staged_check_test.go &&
    suites ./internal/plumbing ./internal/cmd/stage ./internal/cmd/status ./internal/cmd/land ./internal/cmd/fold \
      ./internal/cmd/unfold ./internal/cmd/recombine ./internal/cmd/check ./internal/cmd/checkdesign ./internal/cmd/lessons
}
ac6() { probes 6 internal/porttest && suites ./internal/trackerstate ./internal/dispatch ./internal/cmd/dispatch ./internal/publish; }

ac7() {
  blackbox 7 ac7_hygiene_test.go || return 1
  # the code-building commands keep their worktrees, and the guards over every Go source hold
  suites ./internal/cmd/worktree ./internal/cmd/start ./internal/cmd/finish ./internal/cmd/done || return 1
  gotest "$WORK/guards.log" "$WORK/go" -count=1 -run 'TestNoGoSourceRecordsAnApproval|TestRoutesAreTheReviewedSet|TestNoRouteOrMethodCanApprove|TestTheCoreHasNoApproveOp' ./internal/web || return 1
  gotest "$WORK/watch.log" "$WORK/go" -count=1 -run 'TestLiveSpecsWatchEveryGoSource' ./cmd/zn || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (cd "$PWD/go" && go vet ./... && go run ./cmd/sigguard .) || return 1
  # the c0594 goldens and their test twins move in lockstep: every golden and both shared .go files are byte-identical
  local g name
  for g in "$PWD/tests/acceptance/c0594"/golden-*.txt; do
    name=${g##*/}
    cmp "$g" "$PWD/go/internal/porttest/testdata/port/$name" || {
      echo "c0594 twin mismatch: $name"
      return 1
    }
  done
  for name in port_cases_run_test.go port_cases_test.go; do
    cmp "$PWD/tests/acceptance/c0594/$name" "$PWD/go/internal/porttest/$name" || {
      echo "c0594 twin mismatch: $name"
      return 1
    }
  done
  gotest "$WORK/port.log" "$WORK/go" -count=1 -timeout 1800s -run '^TestPort' ./internal/porttest || return 1
  # the skill-doc pins f0618's doc edits must keep (they extend the skills, never rewrite a pinned sentence)
  local pins=() p
  for p in tests/acceptance/c0467/slim-skills.spec.luau tests/acceptance/c0117/docs.spec.luau; do
    [[ -f $p ]] && pins+=("$p")
  done
  ((${#pins[@]} == 0)) || ZN_LUAU_SPECS=run lune run tests/run -- "${pins[@]}"
}

check "AC1: internal/gitx batched plumbing and merge-tree, internal/plumbing staging and prep validation, and the Git 2.38 floor" ac1
check "AC2: worktree-free zn close and zn rework from the main checkout with --carry and every guard kept" ac2
check "AC3: worktree-free zn approve on origin/main, refs/zn/pending-approve retry, stale drop, --apply, queue, staged refusal" ac3
check "AC4: worktree-free capture (new issue, idea, guess --stage, land --capture) under the capture-completion rules" ac4
check "AC5: worktree-free z-design and z-raft with staged checks, coherence reviews, recombine and fail-closed land" ac5
check "AC6: worktree-free dispatch steps, broker prep/raft landing without PRs, auto_merge gate, vetMain, retry" ac6
check "AC7: non-goals, Go hygiene, approval and live-watch guards, guard tables, c0594 twins, skill docs and doc pins" ac7

finish
