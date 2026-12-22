#!/usr/bin/env bash
# Acceptance checks for c0409. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0409 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0409"
FENCE="$PWD/lib/fence.sh"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0409-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && C0409_TOP="$ZN_ROOT" TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 120s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene_and_fence() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0409's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$A") ]] || {
    echo "gofmt -l $A is not empty" >&2
    return 1
  }
  lune run tests/run -- tests/tooling/repo-fence.spec.luau
}

check "AC1: c0246/paths.spec.luau probes fs.isFile for src/four/Sub/default.project.json (expecting 1 on case-insensitive disks, 0 and no src/four/Sub/ line on case-sensitive disks), keeps the other four nested-project assertions unconditional, and carries -- c0409 override:" \
  accept "$A/paths_case_test.go" -run '^TestC0409AC1_PathsSpecCaseProbe$'
check "AC2: c0246/paths.spec.luau passes on this host" \
  lune run tests/run -- tests/acceptance/c0246/paths.spec.luau
check "AC3: acceptance folder is Go-only and gofmt-clean, and repo-fence.spec.luau passes" \
  hygiene_and_fence

finish
