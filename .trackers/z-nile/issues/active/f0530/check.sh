#!/usr/bin/env bash
# Acceptance checks for f0530. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0530 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0530"

# go test of acceptance files from z-nile/go, with the tests' temporary folders (their fixtures and the built zn) inside z-nile/.cache
accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0530-gotest.XXXXXX") || return 1
  (cd go && TMPDIR="$t" GOTELEMETRY=off go test -count=1 -timeout 600s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "f0530's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  (
    cd go || exit 1
    local pkgs=(./internal/briefs ./internal/cmd/checkdesign ./internal/cmd/land ./internal/dispatch ./internal/cmd/work)
    [[ -z $(gofmt -l internal/briefs internal/cmd/checkdesign internal/cmd/land internal/dispatch) ]] || {
      echo "gofmt -l is not empty" >&2
      exit 1
    }
    [[ -z $(go list -f '{{join .Imports "\n"}}' ./internal/briefs | grep -E '^znile/|\.') ]] || {
      echo "internal/briefs imports more than the standard library" >&2
      exit 1
    }
    [[ $(go list -f '{{join .Imports "\n"}}' ./internal/cmd/checkdesign ./internal/cmd/land | grep -cx 'znile/internal/briefs') == 2 ]] || {
      echo "check-design and land must both read the notes through znile/internal/briefs" >&2
      exit 1
    }
    GOTELEMETRY=off go vet "${pkgs[@]}" && GOTELEMETRY=off go test -count=1 -timeout 600s "${pkgs[@]}"
  )
}

check "AC1: check-design and status prepared refuse a normal or risky design with no readable Simpler line under ## Steelman" \
  accept "$A/fixture_test.go" "$A/steelman_design_test.go"
check "AC2: land refuses a non-easy tracker: new capture with no Premise holding evidence or none found, before the gate" \
  accept "$A/fixture_test.go" "$A/steelman_capture_test.go"
check "AC3: check-design refuses a malformed Avoid section, project docs keep the Avoid rule, and README records f0437 G40" \
  accept "$A/fixture_test.go" "$A/avoid_test.go"
check "AC4: template, z-idea, z-design, zz-review, README and the final review's brief state Steelman and the Avoid lists" \
  accept "$A/fixture_test.go" "$A/docs_test.go"
check "AC5: no .luau in acceptance/, internal/briefs is stdlib-only and the one reader, gofmt, go vet and the package tests pass" \
  hygiene

finish
