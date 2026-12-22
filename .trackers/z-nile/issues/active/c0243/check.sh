#!/usr/bin/env bash
# Acceptance checks for c0243. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0243 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0243"
FENCE="$PWD/lib/fence.sh"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0243-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && C0243_TOP="$ZN_ROOT" TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 120s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

ac1() {
  accept "$A/portability_test.go" -run '^TestC0243AC1_CicdModePortable$' || return 1
  (cd "$ZN_ROOT/pickman" && lune run tests/run -- ../z-nile/tests/acceptance/c0172/cicd.spec.luau)
}

ac2() {
  accept "$A/portability_test.go" -run '^TestC0243AC2_SweeperOrphanPortable$' || return 1
  lune run tests/run -- tests/acceptance/c0076/sweeper.spec.luau
}

hygiene_and_fence() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0243's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$A") ]] || {
    echo "gofmt -l $A is not empty" >&2
    return 1
  }
  lune run tests/run -- tests/tooling/repo-fence.spec.luau
}

check "AC1: cicd.spec.luau reads the lease file mode portably via POSIX perl stat() (no BSD stat -f), marks its override, asserts mode 600, and passes" \
  ac1
check "AC2: sweeper.spec.luau keeps the parent-1 fast path on macOS/ppid-1, accepts the non-macOS subreaper interlock, pins survival, marks its override, and passes" \
  ac2
check "AC3: fence.SWEEPER in launcher form under a simulated Linux subreaper exits 70, prints no jail on linux / nothing swept, and leaves the candidate process alive" \
  accept "$A/portability_test.go" -run '^TestC0243AC3_SweeperLinuxSubreaper$'
check "AC4: acceptance folder is Go-only and gofmt-clean, and repo-fence.spec.luau passes with both edited specs" \
  hygiene_and_fence

finish