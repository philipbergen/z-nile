#!/usr/bin/env bash
# Acceptance checks for f0615. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered files: here before `./zn done`, promoted to its project's tests/acceptance/f0615 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0615"
FENCE="$PWD/lib/fence.sh"

# Every check but AC5 is a `go test` case (z-nile is Go only, owner ruling 2026-12-15). Each acceptance file is
# black-box: it runs as a command-line test from z-nile/go together with helpers_test.go, inside the signal jail, and
# reaches the module only through go build, go test and z-nile/check.sh, in throwaway copies under t.TempDir().
# AC5 is two measurements: the single-leaf affected run as the gate runs it, and the gobudget checkpoint.

# blackbox <n> <file>: AC n's tests in <file>; each must run and pass, none skip.
blackbox() {
  local n=$1 file=$2 log rc
  log=$(mktemp "${TMPDIR:-/tmp}/f0615-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0615_TOP="$ZN_ROOT" F0615_ACCEPTANCE="$A" \
    pickman_signal_jail -- go test -count=1 -v -timeout 1500s -run "^TestF0615AC${n}_" "$A/$file" "$A/helpers_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestF0615AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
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

now_ms() { perl -MTime::HiRes=time -e 'printf "%.0f\n", time()*1000'; }

# AC5. (1) The single-leaf affected run, timed as the gate runs it: the selector, sigguard, then go test of what the
# selector chose, with a warm build cache (compiling is not testing). (2) The checkpoint the owner's split asks for
# (2026-12-16, answer D): one gobudget attempt over the whole uncached module with --cpu, every package passing, its
# report printed for the Verification log. The under-12-second verdict is f0643's, so an over-budget attempt passes here
# and a failing package or a missing report does not.
leaf_and_checkpoint() {
  source "$FENCE" && source "$PWD/lib/goenv.sh" || return 1
  local g="$PWD/go" leaf cache sel t0 ms out rc
  [[ -d $g/cmd/goaffected && -d $g/cmd/gobudget ]] || {
    echo "z-nile/go/cmd/goaffected or z-nile/go/cmd/gobudget does not exist yet"
    return 1
  }
  cache=$(go_shared_cache "$ZN_ROOT/.cache/go-build")
  (cd "$g" && GOCACHE="$cache" GOTELEMETRY=off go build ./cmd/goaffected ./cmd/sigguard ./cmd/gobudget &&
    GOCACHE="$cache" GOTELEMETRY=off go test -count=1 -run '^$' ./cmd/sigguard ./internal/modtest) >/dev/null 2>&1 || true

  leaf="${g#"$ZN_ROOT"/}/cmd/sigguard/main.go" # repository-relative, as the selector takes changed paths
  t0=$(now_ms)
  sel=$(cd "$g" && GOCACHE="$cache" GOTELEMETRY=off go run ./cmd/goaffected --repo-root "$ZN_ROOT" "$leaf") || {
    echo "cmd/goaffected failed on a leaf change"
    return 1
  }
  [[ $(printf '%s\n' $sel) == $'./cmd/sigguard\n./internal/modtest' ]] || {
    echo "a change to $leaf must select ./cmd/sigguard and ./internal/modtest, got: $sel"
    return 1
  }
  (cd "$g" && GOCACHE="$cache" GOTELEMETRY=off go run ./cmd/sigguard .) || return 1
  # shellcheck disable=SC2086 # the selection is one package per word
  (cd "$g" && GOCACHE="$cache" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 $sel) || return 1
  ms=$(($(now_ms) - t0))
  echo "single-leaf affected Go run (selector, sigguard, go test $(printf '%s ' $sel)): ${ms}ms (budget < 3000ms)"
  if ((ms >= 3000)); then
    echo "FAIL: ${ms}ms is not under 3000ms. The budget is defined on the owner's 18-core Mac (G5); this machine has $(getconf _NPROCESSORS_ONLN) CPUs, load $(uptime | sed 's/.*averages*: //')"
    return 1
  fi

  out=$(cd "$g" && GOCACHE="$cache" GOTELEMETRY=off pickman_signal_jail -- go run ./cmd/gobudget --cpu --attempts 1 2>&1)
  rc=$?
  printf '%s\n' "$out"
  # for the Verification log (check prints only failures). A name at the top of .cache may be a link a spec swapped in:
  # remove the name (never a link's target), then create it exclusively, so a write never goes through a link (F6).
  report="$ZN_ROOT/.cache/f0615-gobudget.txt"
  rm -f "$report"
  if ! (set -C && printf '%s\n' "$out" >"$report"); then
    echo "FAIL: could not create $report exclusively"
    return 1
  fi
  if ((rc == 2)) || grep -q ': FAILED' <<<"$out" || ! grep -q '^gobudget: attempt 1:' <<<"$out" ||
    ! grep -q '^gobudget: slowest by CPU:' <<<"$out"; then
    echo "FAIL: the gobudget checkpoint must run every package green and print its full report (exit $rc)"
    return 1
  fi
}

ac1() { blackbox 1 ac1_goaffected_test.go && suites ./internal/goaffected ./internal/modtest; }
ac3() { blackbox 3 ac3_parallel_test.go && suites ./internal/gittest ./internal/modtest; }
ac6() { blackbox 6 ac6_gobudget_test.go && suites ./internal/gobudget; }

check "AC1: goaffected selects the exact reverse-dependency closure, scopes tests and testdata, adds watched rows and the always-run package, fails closed, and modtest names an unwatched outside read or walk-up" ac1
check "AC2: check.sh narrows the Go test stage in --affected/--static, runs it for a watched-file-only change and not for an unrelated one, keeps ./... in --full, and keeps the old rule when the selector fails (saying so) or is absent" blackbox 2 ac2_gate_test.go
check "AC3: every test in z-nile/go is parallel or says why, Template users clean up, gittest.Template behaves, and the campaign's one-time facts hold" ac3
check "AC4: z-nile/go is gofmt-, vet- and sigguard-clean and stdlib-only, the new packages document every exported name, and zz-test and zz-arch say it" blackbox 4 ac4_docs_hygiene_test.go
check "AC5: the single-leaf affected Go run finishes under 3s as the gate runs it, and one gobudget --cpu attempt over the whole uncached module is all green and reported" leaf_and_checkpoint
check "AC6: gobudget warms, stops at the first attempt within budget, names slow and failing packages, waits for the load as told, wraps for --cpu, and exits 0/1/2" ac6

finish
