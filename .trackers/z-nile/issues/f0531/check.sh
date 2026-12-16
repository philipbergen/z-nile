#!/usr/bin/env bash
# Acceptance checks for f0531. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0531 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0531"

# go test of acceptance files from z-nile/go, with the tests' temporary folders (their fixtures and the built zn) inside z-nile/.cache
accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0531-gotest.XXXXXX") || return 1
  (cd go && TMPDIR="$t" GOTELEMETRY=off go test -count=1 -timeout 600s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "f0531's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  (
    cd go || exit 1
    local pkgs=(./internal/taste ./internal/cmd/taste ./internal/cmd/approve ./internal/boundcmd ./internal/dispatch ./internal/cmd/work ./internal/porttest)
    [[ -z $(gofmt -l internal/taste internal/cmd/taste internal/cmd/approve internal/boundcmd internal/dispatch) ]] || {
      echo "gofmt -l is not empty" >&2
      exit 1
    }
    [[ -z $(go list -f '{{join .Imports "\n"}}' ./internal/taste | grep -E '^znile/|\.') ]] || {
      echo "internal/taste imports more than the standard library" >&2
      exit 1
    }
    [[ $(go list -f '{{join .Imports "\n"}}' ./internal/cmd/taste ./internal/cmd/approve | grep -cx 'znile/internal/taste') == 2 ]] || {
      echo "taste mine and approve --ruling must both write candidate lines through znile/internal/taste" >&2
      exit 1
    }
    GOTELEMETRY=off go vet "${pkgs[@]}" &&
      GOTELEMETRY=off go test -count=1 -timeout 600s "${pkgs[@]}" &&
      GOTELEMETRY=off go test -count=1 -timeout 600s -run '^TestLiveSpecsWatchEveryGoSource$' ./cmd/znlive
  )
}

check "AC1: taste mine prints the latest N owner rulings on origin/main newest first with their source, default 30, and writes nothing" \
  accept "$A/fixture_test.go" "$A/mine_test.go"
check "AC2: approve --ruling ... --taste appends one candidate line to .cache/taste-candidates.md and the hook reads its value as data" \
  accept "$A/fixture_test.go" "$A/ruling_test.go"
check "AC3: taste.md has its sections, cites owner rulings, and the gate's Go test fails over 60 lines or when it is missing" \
  accept "$A/fixture_test.go" "$A/tastefile_test.go"
check "AC4: z-design, z-work, zz-review, z-approve, zz-rules, zz-arch, the README and the final brief state the taste rules" \
  accept "$A/fixture_test.go" "$A/docs_test.go"
check "AC5: no .luau in acceptance/, internal/taste is stdlib-only and the one candidate writer, gofmt, go vet and the package tests pass" \
  hygiene

finish
