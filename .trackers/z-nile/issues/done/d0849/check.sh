#!/usr/bin/env bash
# Acceptance checks for d0849. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0849 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0849"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local want=$1 name log rc unformatted w
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0849 acceptance must hold no .luau files"; return 1; }
  w="$PWD/.cache/d0849-go-$$"
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf 'module znile\n\ngo 1.24\n' >"$w/go.mod"
  ln -s "$ZN_ROOT/z-nile/go/internal" "$w/internal" || { rm -rf "$w"; return 1; }
  cp "$A/d0849_test.go" "$w/d0849_test.go" || { rm -rf "$w"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0849-go.XXXXXX") || { rm -rf "$w"; return 1; }
  (
    source "$FENCE" &&
      cd "$w" &&
      D0849_REPO_ROOT="$ZN_ROOT" D0849_APP_DIR="$ZN_ROOT/z-nile/app" \
        D0849_HARNESS_PATH="$ZN_ROOT/z-nile/tests/tooling/app-page-harness.js" \
        GOTELEMETRY=off GOTOOLCHAIN=local \
        pickman_signal_jail -- go test -count=1 -v -timeout 150s -run "$want" .
  ) >"$log" 2>&1
  rc=$?
  rm -rf "$w"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 100 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: questions.Parse restricts option extraction to alternatives/options subsections while preserving evidence, other headings, fenced blocks, and headingless legacy docs" \
  run_go_ac '^TestAC1_ParseRestrictsOptionsToAlternativesSubsection$'
check "AC2: questions.Parse preserves option description and nested detail/trade-off bullets (including numbered options in alternatives) with backwards-compatible Key/Label/Cost and ApplyAnswers" \
  run_go_ac '^TestAC2_ParsePreservesOptionDescriptionAndDetails$'
check "AC3: renderOwnerQuestionForm renders sec.prompt, q.raw, opt.label, opt.description, and opt.details via safe markdown with XSS escaping, zero nested interactives, and working submission" \
  run_go_ac '^TestAC3_OwnerQuestionFormRendersSafeMarkdownAndOptionDetails$'
check "AC4: existing f0482, f0580, and internal/questions regressions pass" \
  run_go_ac '^TestAC4_ExistingQuestionRegressionsGreen$'

finish
