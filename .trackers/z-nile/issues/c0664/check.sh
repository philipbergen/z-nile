#!/usr/bin/env bash
# Acceptance checks for c0664. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0664 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0664"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0664-gotest.XXXXXX") || return 1
  (cd go && TMPDIR="$t" GOTELEMETRY=off go test -count=1 -timeout 600s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0664's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  (
    cd go || exit 1
    local pkgs=(./internal/cmd/skills ./internal/goaffected ./internal/modtest)
    [[ -z $(gofmt -l internal/cmd/skills internal/goaffected) ]] || {
      echo "gofmt -l is not empty" >&2
      exit 1
    }
    GOTELEMETRY=off go vet "${pkgs[@]}" && GOTELEMETRY=off go test -count=1 -timeout 600s "${pkgs[@]}"
  )
}

ac3() {
  accept -run '^TestAC3_GoAffectedWatchesSkills$' "$A/matrix_test.go" && hygiene
}

check "AC1: checklists/{feature,defect,chore}.md and zz-review Design mode carry the 4-line Producer / Consumer / Lifecycle Matrix while z-idea does not" \
  accept -run '^TestAC1_ChecklistsAndReviewContainMatrix$' "$A/matrix_test.go"
check "AC2: internal/cmd/skills/matrix_test.go passes with positive and negative checks for the matrix" \
  accept -run '^TestAC2_SkillsUnitTestPinsMatrix$' "$A/matrix_test.go"
check "AC3: goaffected watches z-nile/skills for internal/cmd/skills, acceptance/ has no .luau files, and gofmt/go vet/go test pass" \
  ac3

finish
