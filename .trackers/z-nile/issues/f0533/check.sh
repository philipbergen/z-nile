#!/usr/bin/env bash
# Acceptance checks for f0533. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0533 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0533"
FENCE="$PWD/lib/fence.sh"

# go test of acceptance files from z-nile/go inside the signal jail, as the gate runs every Go test (on macOS no signal leaves
# the sandbox), with the tests' temporary folders (their fixtures, fake CLIs, HOME and the built zn) inside z-nile/.cache,
# where only fakes may start
accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0533-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 900s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "f0533's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  (
    cd go || exit 1
    local pkgs=(./internal/dream ./internal/cmd/dream ./cmd/zn)
    [[ -z $(gofmt -l internal/dream internal/cmd/dream cmd/zn) ]] || {
      echo "gofmt -l is not empty" >&2
      exit 1
    }
    local imports
    imports=$(go list -f '{{join .Imports "\n"}}' ./internal/dream) || exit 1
    if grep -qxE 'os|os/exec|io/fs|net|syscall' <<<"$imports"; then
      echo "internal/dream is not pure: it imports $(grep -xE 'os|os/exec|io/fs|net|syscall' <<<"$imports" | tr '\n' ' ')" >&2
      exit 1
    fi
    if grep -E '^znile/' <<<"$imports" | grep -qvx 'znile/internal/taste'; then
      echo "internal/dream imports a z-nile package other than internal/taste" >&2
      exit 1
    fi
    # a system tool or model CLI is named by its bare name only, never by an absolute path
    local abs
    abs=$(find internal/dream internal/cmd/dream -name '*.go' ! -name '*_test.go' -exec grep -HnE '"/[^"]*/(launch[c]tl|crontab|claude|agy|agent|cursor-agent|grok|kimi)"' {} + || true)
    [[ -z $abs ]] || {
      echo "an absolute path to a scheduler or model CLI in the packages' sources:" >&2
      echo "$abs" >&2
      exit 1
    }
    # every named in-package case exists (a -run that matches nothing passes, so the names are listed first)
    local listed name t
    # shellcheck source=/dev/null
    source "$FENCE" || exit 1
    mkdir -p "$PWD/../.cache" && t=$(mktemp -d "$PWD/../.cache/f0533-hygiene.XXXXXX") || exit 1
    listed=$(TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -list '.*' ./internal/cmd/dream ./cmd/znlive)
    local lrc=$?
    [[ $lrc -eq 0 ]] || { rm -rf "$t"; exit 1; }
    for name in TestScheduleCronFirstOn TestScheduleCronOnTwice TestScheduleCronKeepsForeignLines \
      TestScheduleCronFailedListWritesNothing TestScheduleCronQuoteInPath TestScheduleCronStatus TestScheduleLaunchdOnStatusOff \
      TestScheduleLaunchdOffBootoutFails TestScheduleLaunchdOnBootoutFails TestScheduleLaunchdForeignPlist TestAuditDeadline \
      TestLiveSpecsWatchEveryGoSource; do
      grep -qx "$name" <<<"$listed" || {
        echo "go test -list does not name $name" >&2
        rm -rf "$t"
        exit 1
      }
    done
    local rc=0
    GOTELEMETRY=off go vet "${pkgs[@]}" &&
      TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/dream ./internal/cmd/dream &&
      TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestLiveSpecsWatchEveryGoSource$' ./cmd/znlive || rc=1
    rm -rf "$t"
    exit $rc
  )
}

check "AC1: zn dream writes only .cache/dream/<date>.md, replaces it on rerun, reads origin/main, keeps to its 1d or 7d window with both ends in, and refuses another" \
  accept "$A/fixture_test.go" "$A/report_test.go" "$A/window_test.go"
check "AC2: Lesson candidates by normalized text or cited lesson in two or more deliveries, in c0291 note form, new first" \
  accept "$A/fixture_test.go" "$A/lessons_test.go"
check "AC3: Taste candidates from two or more Claude sessions or tickets with guess ruling changes in the window, quoting only the correction line" \
  accept "$A/fixture_test.go" "$A/taste_test.go"
check "AC4: Doc audit lists dead paths and unknown ./zn subcommands with doc and line, skipping fenced, planned, placeholder and extensionless spans, and marks a tool-named file may not exist yet" \
  accept "$A/fixture_test.go" "$A/audit_test.go"
check "AC5: the model step's pairs print quoted with their places and diff, the seed is found or missed, on the light review alias with its cap, and a refused .models.toml skips it" \
  accept "$A/fixture_test.go" "$A/taste_test.go" "$A/audit_test.go" "$A/model_test.go" -run 'TestF0533(ContradictionPairsAndSeed|SeedMissed|RefusedModelsSkipTheAudit)$'
check "AC6: the model step sees only doc copies outside the checkout, a tool call breaking any scan rule discards the answer, and no CLI prints doc audit skipped" \
  accept "$A/fixture_test.go" "$A/taste_test.go" "$A/audit_test.go" "$A/model_test.go" -run 'TestF0533(ModelStepSeesOnlyDocCopies|ReadOutsideDiscardsTheAnswer|NoCLISkipsTheAudit)$'
check "AC7: Eval cases proposes f0529 cases (input.md, gold.md, notes.md) from defects, verdict changes (head from the round's Inputs line, with a keep line) and guess changes in the window, or not ready, and writes no suite file or ref" \
  accept "$A/fixture_test.go" "$A/evalcases_test.go"
check "AC8: dream schedule on, status and off install, report and remove one nightly job through fakes, leave a foreign job, and refuse a real tool in a check run" \
  accept "$A/fixture_test.go" "$A/schedule_test.go"
check "AC9: no .luau in acceptance, internal/dream's own files are pure, no absolute tool path, gofmt, go vet, the named package tests listed and passing, and the live watch test listed and passing" \
  hygiene
check "AC10: zz-rules allows ./zn dream in the main checkout and has its row, and the README Roadmap has the f0533 row" \
  accept "$A/fixture_test.go" "$A/docs_test.go"

finish
