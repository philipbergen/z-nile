#!/usr/bin/env bash
# Acceptance checks for c0321. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0321 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0321"
FENCE="$PWD/lib/fence.sh"

# The digest of files as prep wrote them, ids masked so `./zn ready` and `./zn done` path rewrites cannot change it.
digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }
same() { # <sha256> <files...>
  local want=$1 got
  shift
  got=$(digest "$@")
  [[ $got == "$want" ]] && return 0
  echo "digest mismatch for $* : got $got" >&2
  return 1
}

# Runs one sequestered Go test file (or -run filter) from a copy of z-nile/go under the home's .cache, jailed via
# pickman_signal_jail, failing unless at least one matching TestC0321 case ran and passed with no FAIL/SKIP.
gotest() { # <sha256> <test file> <package dir> <run regex>
  same "$1" "$A/$2" || return 1
  local run="$4"
  local w="$PWD/.cache/c0321-go-$$-$RANDOM" rc=0
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && mkdir -p "$w/$3" && cp "$A/$2" "$w/$3/c0321_$2" || {
    rm -rf "$w" "$w.tmp"
    return 1
  }
  (source "$FENCE" && cd "$w" && TMPDIR="$w.tmp" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run" "./$3") >"$w.out" 2>&1 || rc=$?
  cat "$w.out"
  if [[ $rc == 0 ]]; then
    if ! grep -qE -- '--- PASS: TestC0321' "$w.out" || grep -qE -- '--- (FAIL|SKIP):' "$w.out"; then
      echo "expected passing TestC0321 case with no FAIL/SKIP" >&2
      rc=1
    fi
  fi
  rm -rf "$w" "$w.tmp" "$w.out"
  return "$rc"
}

# Runs a standalone black-box Go test file against z-nile/go/cmd/zn (when need_bin=1), jailed via pickman_signal_jail.
standalone_go() { # <sha256> <test file> <run regex> <need_bin 0|1>
  same "$1" "$A/$2" || return 1
  local run="$3" need_bin="$4"
  local w="$PWD/.cache/c0321-sa-$$-$RANDOM" bin="" rc=0
  rm -rf "$w"
  mkdir -p "$w" || return 1
  if ((need_bin == 1)); then
    bin="$w/zn"
    (cd "$PWD/go" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$w/build.log" 2>&1 || {
      cat "$w/build.log"
      rm -rf "$w"
      return 1
    }
  fi
  (source "$FENCE" && cd "$PWD/go" && TMPDIR="$w" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    C0321_ZN_BIN="$bin" ZN_ROOT="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run" "$A/$2") >"$w/test.log" 2>&1 || rc=$?
  cat "$w/test.log"
  if [[ $rc == 0 ]]; then
    if ! grep -qE -- '--- PASS: TestC0321' "$w/test.log" || grep -qE -- '--- (FAIL|SKIP):' "$w/test.log"; then
      echo "expected passing TestC0321 case with no FAIL/SKIP" >&2
      rc=1
    fi
  fi
  rm -rf "$w"
  return "$rc"
}

# AC8: touched Go packages are gofmt-clean and vet-clean, their tests pass (incl. f0627 WriterProblems and TestDefaultWorkSkill), and acceptance/ holds no Luau.
tidy() {
  local p=(
    internal/escalation
    internal/cmd/escalation
    internal/handoff
    internal/cmd/lessons
    internal/cmd/deliveryutil
    internal/cmd/audit
    internal/publish
    internal/dispatch
    internal/cmd/dispatch
    internal/cmd/work
    cmd/zn
  )
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0321 acceptance holds .luau files: z-nile work is Go only" >&2; return 1; }
  local bad
  bad=$(gofmt -l "$A") || return 1
  [[ -z $bad ]] || { echo "acceptance not gofmt-clean: $bad" >&2; return 1; }
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "go packages not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/c0321-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    source "$FENCE" && cd go &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 -timeout 600s "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 -run '^TestDefaultWorkSkill$' ./internal/cmd/work &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 -run '^TestNoteWritersUseTheParts$' ./internal/handoff
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

T_ESC=08f4666053a565dfc4f713dcd5416b7bd767b9c38f7d984adad6c65292ad38e3
T_CLI=fe2358b3770de010d07b2560fcf03864ed2e20e10820a379ef6ebdaf22fe046a
T_DISP=964d670bbcde5114006803458cd655e66cf5d791776a47d5a6001f5795e39215
T_DCMD=b85d8987c6ca9126c6b3ae73fbe100baf2a43902d001e3e3259fc0fd93c50acb
T_DOCS=e47fe365ce38cd331c8474a2872427970df382aef0b7bd079b27e4eb9094d127

check "AC1: \`internal/escalation\` enforces closed \`Stages\` (rejecting \`idea\`), closed \`Avoidables\`, \`AvoidableReason\` on \`design\`, and \`Check cost:\` in \`Parse\`, \`Check\`, and \`Stamp\`." \
  gotest "$T_ESC" escalation_fields_test.go internal/escalation '^TestC0321AC1_EscalationStageAndAvoidableSchema$'
check "AC2: \`zn block\` records \`Stage:\`, \`Avoidable:\`, \`Avoidable reason:\`, and \`Check cost:\` from flags or draft headers (incl. staged \`\$ZN_STAGE_DIR\`) and refuses missing, \`idea\`, bare main checkout, or mismatched combinations." \
  standalone_go "$T_CLI" cli_block_stage_test.go '^TestC0321AC2_CLIBlockRecordsStageAndVerdict$' 1
check "AC3: \`escalation.IsQuestionEscape\` classifies implementation, verification, merge, avoidable design, and check-cost questions as escapes, and \`escalation.QuestionNumber\` keeps archive numbers stable." \
  gotest "$T_ESC" escalation_fields_test.go internal/escalation '^TestC0321AC3_QuestionEscapeAndNumbering$'
check "AC4: \`lessons\` parses \`escape question <n>\` (refusing \`upkeep:\`, non-escape, and missing \`<n>\`), lists uncovered question escapes in \`--uncovered\` and \`--escapes\`, avoids retired/copied double-counting, fails closed on unreadable \`escalation*.md\`, and gates landing via \`deliveryutil.HarvestProblem\`." \
  standalone_go "$T_CLI" cli_block_stage_test.go '^TestC0321AC4_LessonsAndGatesQuestionEscapes$' 1
check "AC5: \`internal/dispatch\` instructs item steps to record \`Stage:\`, \`Avoidable:\`, \`Avoidable reason:\`, and \`Check cost:\` via \`escalation.md\` and \`zn block\` while keeping \`z-ticket\` on \`questions.md\` and \`Facts.Questions\` for c0256." \
  gotest "$T_DISP" dispatch_questions_test.go internal/dispatch '^TestC0321AC5_DispatchPromptAndNext$'
check "AC6: \`internal/cmd/dispatch\` refuses an item step leaving \`questions.md\` without blocking (moving it to \`questions-refused-1.md\`) while captures keep their \`questions.md\` stop." \
  gotest "$T_DCMD" dispatch_cmd_test.go internal/cmd/dispatch '^TestC0321AC6_CmdDispatchRefusesItemQuestions$'
check "AC7: \`zz-rules\`, \`z-work\` (byte-identical to \`z-work.md\`), \`z-design\`, \`zz-execute\`, and \`zz-review\` record the question-escape rules, \`- escape question <n>\`, \`not-avoidable\` and check-cost challenges, and unrecorded-question failures while keeping idea-stage questions excluded and c0316/c0667 anchors intact." \
  standalone_go "$T_DOCS" docs_test.go '^TestC0321AC7_SkillsAndReviewRules$' 0
check "AC8: touched Go packages (incl. \`cmd/zn\` and \`internal/handoff\`) are gofmt-clean and vet-clean, their tests pass (including f0627 \`TestNoteWritersUseTheParts\` and \`TestDefaultWorkSkill\`), and \`acceptance/\` holds no \`.luau\` files." \
  tidy
finish