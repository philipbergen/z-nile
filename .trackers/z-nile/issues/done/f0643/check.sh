#!/usr/bin/env bash
# Acceptance checks for f0643. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered files: here before `./zn done`, promoted to its project's tests/acceptance/f0643 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0643"
FENCE="$PWD/lib/fence.sh"

# AC1, AC4 and AC5 are `go test` cases (z-nile is Go only). Each acceptance file is black-box: it runs as a command-line
# test from z-nile/go together with helpers_test.go, inside the signal jail, and reaches the module only through go and
# git commands on throwaway copies under t.TempDir() (AC1 and AC4 inject a test file into a copy's package). AC2 and AC3
# are measurements of the whole module: the process-start count and gobudget's verdict. Run them one at a time.

# blackbox <n> <file>: AC n's tests in <file>; each must run and pass, none skip.
blackbox() {
  local n=$1 file=$2 log rc
  log=$(mktemp "${TMPDIR:-/tmp}/f0643-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0643_TOP="$ZN_ROOT" F0643_ACCEPTANCE="$A" \
    pickman_signal_jail -- go test -count=1 -v -timeout 1500s -run "^TestF0643AC${n}_" "$A/$file" "$A/helpers_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0643AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

# suites <package>...: the packages' own tests (the durable guards), in the signal jail.
suites() {
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 "$@")
}

# fresh <path>: remove a name under .cache (never a link's target) so the next writer creates it.
fresh() {
  rm -rf "$1"
  [[ ! -e $1 && ! -L $1 ]]
}

# AC2: one profiled run of the whole module, every package green, at most 15,000 git starts (design G2: about 150 CPU-s
# at E2's 10 ms a start under load, within the 216 CPU-s 18 cores give in 12 s; 45,728 on the tree prep measured).
starts() {
  local out="$ZN_ROOT/.cache/f0643-starts" said n
  fresh "$out" || return 1
  said=$(bash "$A/starts.sh" "$PWD/go" "$out" 2>&1)
  local rc=$?
  printf '%s\n' "$said"
  ((rc == 0)) || {
    echo "FAIL: the profiled run was not all green (starts.sh exit $rc)"
    return 1
  }
  n=$(sed -n 's/^starts: \([0-9][0-9]*\) git of .*/\1/p' <<<"$said")
  [[ -n $n ]] || {
    echo "FAIL: starts.sh printed no count"
    return 1
  }
  if ((n > 15000)); then
    echo "FAIL: $n git starts; the ceiling is 15000"
    return 1
  fi
}

# AC3: the verdict, as f0615's G5 defines the measurement: gobudget's defaults (90 s, 3 attempts, its load wait), every
# package green, its report kept for the Verification log.
verdict() {
  source "$FENCE" || return 1
  local g="$PWD/go" out rc report="$ZN_ROOT/.cache/f0643-gobudget.txt"
  out=$(cd "$g" && GOTELEMETRY=off pickman_signal_jail -- go run ./cmd/gobudget 2>&1)
  rc=$?
  printf '%s\n' "$out"
  fresh "$report" || return 1
  if ! (set -C && printf '%s\n' "$out" >"$report"); then
    echo "FAIL: could not create $report exclusively"
    return 1
  fi
  if ((rc != 0)) || grep -q ': FAILED' <<<"$out" || ! grep -q 'within the 90s budget' <<<"$out"; then
    echo "FAIL: gobudget exit $rc; the suite must be all green within 90 s (measured on the owner's 18-core Mac, G5; this machine has $(getconf _NPROCESSORS_ONLN) CPUs)"
    return 1
  fi
}

ac1() { blackbox 1 ac1_reader_test.go && suites ./internal/gitx; }
ac4() { blackbox 4 ac4_watchnet_test.go && suites ./internal/cmd/watchcmd ./cmd/gobudget; }
ac5() { blackbox 5 ac5_hygiene_test.go && suites ./internal/host ./internal/cmd/dispatch ./internal/modtest; }

check "AC1: gitx.Reader answers as rev-parse, cat-file and ls-tree do through one cat-file --batch-command, sees later writes, falls back per read, ends when idle and on Close; gitx.Recall answers again only while the files an answer depends on are unchanged; the session shares Readers per folder and closes them at its end" ac1
check "AC2: one profiled go test -count=1 ./... is all green and starts at most 15,000 git processes" starts
check "AC3: gobudget judges the uncached suite all green within 90 s and its report is kept" verdict
check "AC4: the watch net judges the Go budget after a passing round and its slow tier (within, one over-budget defect on the newest main, not judged near its limit or without its files) without changing the round, and gobudget --min-cpus exits 3 without starting go" ac4
check "AC5: z-nile/go is gofmt-, vet- and sigguard-clean and stdlib-only, the reader, memo and session are documented, zz-arch and zz-test say it, and porttest and its promoted copies are untouched" ac5

finish
