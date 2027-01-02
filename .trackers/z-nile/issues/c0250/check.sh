#!/usr/bin/env bash
# Acceptance checks for c0250. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0250 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0250"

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
# Runs one sequestered Go test file (or -run filter) from a copy of z-nile/go under the home's .cache, beside the named
# package's own files, after checking its digest, and fails unless at least one matching TestC0250 case ran and passed.
gotest() { # <sha256> <test file> <package dir> [run regex]
  same "$1" "$A/$2" || return 1
  local run="${4:-^TestC0250}"
  local w="$PWD/.cache/c0250-go-$$-$RANDOM" rc
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && mkdir -p "$w/$3" && cp "$A/$2" "$w/$3/c0250_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && TMPDIR="$w.tmp" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -timeout 600s -v -run "$run" "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestC0250' "$w.out"; then
      echo "no TestC0250 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w" "$w.tmp"
  return "$rc"
}
# AC13: touched Go packages are gofmt-clean and vet-clean, their own tests pass (including f0627's WriterProblems),
# the embedded z-work copy and live watch lists hold, and acceptance/ holds no Luau.
tidy() {
  local p=(
    internal/escalation
    internal/handoff
    internal/publish
    internal/trackerindex
    internal/cmd/cli
    internal/cmd/stateutil
    internal/cmd/status
    internal/cmd/escalation
    internal/cmd/audit
    internal/cmd/query
    internal/cmd/fold
    internal/cmd/work
    internal/cmd/board
    internal/cmd/deliveryutil
    internal/cmd/guardutil
    internal/dispatch
    internal/cmd/dispatch
    cmd/zn
  )
  local bad
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0250's acceptance holds Luau: z-nile work is Go only" >&2; return 1; }
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/c0250-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    cd go &&
      GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -timeout 900s "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -run '^TestDefaultWorkSkill$' ./internal/cmd/work &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 -run '^TestLiveSpecsWatchEveryGoSource$' ./cmd/znlive
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

T_ESC=dc9476a99f6c4f3017d02ad703c0cfe34f989d02ca902db5d024e32d88e228f4
T_STATUS=fd57f2de63015454ff18a290501f4d223002aa712eeabf4794504e0f17a854e5
T_PUB=8e847eaa67ef10fa205af520b6c5e71951e65de1f83b4a2445c93b867fc85645
T_CLI=c05a2b84989778cbebb4a80ed74c9e937e3f0478a9c9fa51dbd0d79485f987b3
T_DISP=95a81f91aeaa62760f9b468f65f96b99f844fd01c11d0e6d436fddd2869d957f
T_DCLI=17181b50b69626a25490a87a62c954804d4e721bb594fc655f48b7593125abb4
T_WBQ=a25ab38cb2e9d8076c8f25af39bc224db60e93e846cb7c0a826ec77122a28a9e
T_AUDIT=8e780e6d78d80f10d6d9c4945b438d6b536de1b6f79c874173f51740c1a739d7
T_DOCS=18dd39122d826ea67c8b61989b4d68f34980228872c17542a53c916a007bf316

ac1() {
  gotest "$T_STATUS" status_test.go internal/cmd/stateutil '^TestC0250StatusBlockedAndEdges$' &&
    gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIStatusRefusesBlockAndUnblock$'
}
ac6() {
  gotest "$T_ESC" escalation_test.go internal/escalation '^TestC0250EscalationResolutionAndRulings$' &&
    gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIResolveDecisionsAndRulings$'
}
ac8() {
  gotest "$T_DISP" dispatch_block_test.go internal/dispatch '^TestC0250Dispatch' &&
    gotest "$T_DCLI" dispatch_cli_test.go internal/cmd/dispatch '^TestC0250DispatchCLIBehavior$'
}
ac10() {
  gotest "$T_WBQ" work_board_quota_test.go internal/cmd/escalation '^TestC0250BoardColumnAndQuotaCapHours$' &&
    gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIBoardListStatusRaftPlanFold$'
}

check "AC1: \`blocked\` is a status with the edges \`preparing>blocked\`, \`active>blocked\`, \`blocked>new\` and \`blocked>prepared\`, stamped and parsed like the others; \`./zn status\` neither blocks nor unblocks." ac1
check "AC2: \`internal/escalation\` parses and checks a note (every section, every option naming a decision, exactly one recommendation, f0627 handoff parts for rafts), stamps its header and one resume command per option, keeps the reason and decision lists closed, and maps each decision from \`preparing\` and from \`active\` to its status and edits." \
  gotest "$T_ESC" escalation_test.go internal/escalation '^TestC0250Escalation(ReasonsAndDecisions|ParseAndCheck|Stamp|Plan)$'
check "AC3: \`./zn block <issue> <reason>\` on a \`preparing\` issue publishes one commit with the \`blocked-…\` status, \`blocked: <reason>\` and \`escalation.md\`, and refuses an unknown reason, a bad note, a note that already holds a resolution, the main checkout, a member of an active raft (naming its raft and \`--layer\`) and the reason \`tripwire\` in an agent session; on a blocked item whose note is missing or unreadable it re-files the note without a move." \
  gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIBlockPreparingIssue$'
check "AC4: \`./zn block <R> <reason>\` on an active raft moves it and its active members to the backlog blocked (a member in \`done/\` stays), adds the note to the raft's folder, enforces f0627 handoff parts, removes the prompt and claim file, names the parked branches and PRs and comments on the Layer's PR; a second block keeps the resolved note as \`escalation-NNN.md\`; the Layer is \`--layer\`, required when two or more members are still in \`active/\`, or else the only member still there, never the current branch, a done \`--layer\` is refused." \
  gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIBlockActiveRaftAndArchive$'
check "AC5: \`./zn resolve\` is refused with \`ZN_DISPATCH\` or \`ZN_HEADLESS\` set, requires \`--said\` in an agent session and records it quoted, requires none in a terminal, refuses a resolve from the session that filed the block and an item that is not blocked, needs one \`--rule\` per open id of a \`review-exhausted\` note, and quotes \`--said\` in an agent session's Decided line." \
  gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIResolveGuards$'
check "AC6: each decision moves the item as the table says, appends \`## Resolution\`, removes \`blocked:\`, appends exactly one \`unblocked\` row to \`provenance.md\` and keeps \`rank:\`; \`amend-design\` and \`split\` on a raft take the \`Layer:\` member out of the raft, and \`split\` makes a new backlog issue and a \`Scope decision\` line; \`abort\` on a raft leaves it \`prepared\` and names the parked branches and PRs; the rulings are recorded and \`./zn rulings\` writes them as \`Ruled (user, …)\` lines; a raft the Layer leaves empty moves to \`done/\` or \`retired/\`; on a draft raft \`approve\` and \`amend-design\` act as \`retry\` and \`split\` is refused." \
  ac6
check "AC7: \`approve\` on a raft writes the Decided line in the \`Layer:\` member, and \`ready\` refuses until that member is approved again; \`retry\` makes the raft \`prepared\`, and \`ready\` and \`start\` resume at the blocked layer on its parked branch; \`resolve approve\` re-records the member's \`grouped:\` so that \`ready\` passes after the user's approve; a raft with a landed member resumes at layer 2 and leaves the done member byte for byte unchanged." \
  gotest "$T_CLI" cli_block_resolve_test.go internal/cmd/escalation '^TestC0250CLIReadyAndResumeAfterResolve$'
check "AC8: a dispatched step that blocks stops the chain with exit 3 naming \`resolve\`; \`dispatch.Next\` stops first on a blocked item; \`dispatch retry\` is refused while blocked, with or without an answer flag; c0256's item \`questions.md\` path and capture path stay beside the block (F4(a)); the dispatch prompt tells item steps to write \`escalation.md\` and run \`./zn block\` (with \`--layer\` for rafts) and never \`./zn done\`; \`NestedStop\` names the raft folder for an active raft's layer; \`ResumeStep\` returns \`z-run\`, \`z-raft\` or \`z-design\`." \
  ac8
check "AC9: a blocked raft is not claimable, \`oneReason\` and \`ForRaft\` say so, \`RaftFact.Questions\` stays intact beside \`Blocked\`, and \`ReadyCheckReason\` refuses a blocked raft first." \
  gotest "$T_WBQ" work_board_quota_test.go internal/cmd/escalation '^TestC0250WorkAndReadycheckBlocked$'
check "AC10: the board's first column is \`blocked\`, \`board.ColumnOf(\"blocked\", _)\` maps to it, blocked cards carry reason and question, \`./zn list\` and \`./zn status\` print blocked items first, and \`raft-plan\` skips and \`fold\` refuses issues listed in a blocked raft." \
  ac10
check "AC11: \`quota_cap_hours\` is read from \`[dispatch]\` in \`.models.toml\`, unset returns 0, and a value that is not a whole number of at least 1 is refused naming \`dispatch.quota_cap_hours\`." \
  gotest "$T_WBQ" work_board_quota_test.go internal/cmd/escalation '^TestC0250BoardColumnAndQuotaCapHours$'
check "AC12: \`zz-rules\`, \`z-work\` (and its embedded \`z-work.md\`), \`z-design\`, \`z-raft\`, \`z-stop\`, \`zz-execute\`, \`zz-review\`, \`templates/prompt.md\` and \`README.md\` say block and resolve, follow F2(a) and F4(a), define \`review-exhausted\` without a hardcoded round count, say \`quota_cap_hours\`, and mark c0250 \`exists\`." \
  gotest "$T_DOCS" docs_test.go internal/escalation '^TestC0250DocsBlockAndResolve$'
check "AC13: the touched Go packages are gofmt-clean and vet-clean, their own tests pass (including f0627's \`WriterProblems\` and \`TestDefaultWorkSkill\`), the live watch lists hold, and \`acceptance/\` holds no Luau." \
  tidy
check "AC14: the publish rule for a \`blocked\` or \`resolve\` commit accepts only its listed edits and refuses an edited Scope line, a removed Decided line, lost tail lines, a Decided line outside the Problem, \`raft:\` changed on a non-member, disallowed frontmatter keys, a rewritten \`escalation-NNN.md\`, an edited note body, a second \`## Resolution\`, a review changed outside \`Grouped:\` and an unparseable new note." \
  gotest "$T_PUB" publish_test.go internal/publish '^TestC0250PublishEscalation'
check "AC15: \`./zn audit\` reports a \`blocked\` item without \`blocked:\` or a readable unresolved note, \`blocked:\` on an item that is not blocked, and a reason outside the list, each naming the command that clears it." \
  gotest "$T_AUDIT" audit_test.go internal/cmd/audit '^TestC0250AuditBlockedInvariants$'
finish
