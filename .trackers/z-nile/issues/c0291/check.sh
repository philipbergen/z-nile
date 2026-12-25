#!/usr/bin/env bash
# Acceptance checks for c0291. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0291 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0291"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local run_re=$1 log
  log=$(mktemp) || return 1
  trap 'rm -f "$log"' RETURN
  local unfmt
  unfmt=$(gofmt -l "$A/notes_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "gofmt needed: $unfmt"
    return 1
  fi
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0291_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -run "$run_re" "$A/notes_test.go") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  local pass_re="${run_re#^}"
  pass_re="${pass_re%\$}"
  grep -qE -- "^--- PASS: ${pass_re}( |$)" "$log" && ! grep -qE -- "^--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

check "AC1: distinct notes merge cleanly and preserve name order, --full composes them, note-only words match, and check edits or colliding note names still conflict" gotest '^TestC0291AC1_NotesMergeAndRead$'
check "AC2: lessons --check passes valid notes and refuses orphan, empty-orphan, nested, misnamed, empty notes, and empty lesson bodies with notes" gotest '^TestC0291AC2_NotesCheckValidation$'
check "AC3: the prep gate accepts valid lesson note paths and refuses deeper, non-.md, instruction, misnamed, and non-slug paths" gotest '^TestC0291AC3_PrepGateLessonPaths$'
check "AC4: zz-rules Items and ## Lessons state the note-file format and no SKILL.md keeps the old sentence" gotest '^TestC0291AC4_DocsStateNoteFormat$'
check "AC5: lessons --check exits 0 on the repository tree" ../zn lessons --check

finish
