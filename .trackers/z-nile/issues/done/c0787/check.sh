#!/usr/bin/env bash
# Acceptance checks for c0787. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0787 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0787"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 file=$3 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0787 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0787-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$file") >"$log" 2>&1
  rc=$?
  local name="${want#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: Template defines gold-e light/dark tokens, philip-bergen.com fonts, zero purple hues, and zero external URLs or scripts" gotest 1 '^TestC0787AC1_GoldEThemeDarkModeAndSafety$' "$A/template_test.go"
check "AC2: Template provides hero header, #idea callout cards, responsive #choices grid with +/− markers, and grouped #changes cards" gotest 2 '^TestC0787AC2_HeroCalloutsChoicesAndGroupedChanges$' "$A/template_test.go"
check "AC3: Template keeps canonical section DOM order while using CSS Grid for side-by-side/#stacked diagrams and overflow-x: auto SVG wrappers" gotest 3 '^TestC0787AC3_DiagramGridStackedAndDOMOrder$' "$A/template_test.go"
check "AC4: Promoted f0339 template validation and watch-coverage regression test passes unchanged" gotest 4 '^TestAC3_TemplateUsageDocsAndWatchCoverage$' "$PWD/tests/acceptance/f0339/docs_and_template_test.go"
check "AC5: Filling the template's contract hash, zn-fill markers, and touched path placeholder passes ./zn explain with exit 0" gotest 5 '^TestC0787AC5_FilledTemplatePassesExplain$' "$A/template_test.go"

finish
