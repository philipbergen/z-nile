#!/usr/bin/env bash
# Acceptance checks for c0633. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0633 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0633"

# The five dispatch goldens c0633 masks, and the two folders that hold c0594's goldens and golden test.
FIVE=(chain-design design-step files-a-review new new-in-a-project)
GOLDEN_DIRS=(tests/acceptance/c0594 go/internal/porttest/testdata/port)
TEST_DIRS=(tests/acceptance/c0594 go/internal/porttest)
goenv() { env GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off "$@"; }

# The digest of files as prep wrote them, ids masked so `./zn ready`, `./zn done` and a compaction cannot change it.
digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }
same() { # <sha256> <files...>
  local want=$1 got
  shift
  got=$(digest "$@")
  [[ $got == "$want" ]] && return 0
  echo "digest mismatch for $* : got $got" >&2
  return 1
}

# Runs the named sequestered Go test files beside port_golden_test.go in a copy of z-nile/go under the home's .cache,
# and fails unless every case the pattern names ran and passed. Nothing is written outside .cache.
gotest() { # <pattern> <want cases> <test files...>
  local pattern=$1 want=$2 w="$PWD/.cache/c0633-go-$$-$RANDOM" rc f n
  shift 2
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" || return 1
  for f in "$@"; do cp "$A/$f" "$w/internal/porttest/c0633_$f" || return 1; done
  (cd "$w" && goenv go test -count=1 -v -run "$pattern" ./internal/porttest) >"$w.out" 2>&1
  rc=$?
  cat "$w.out"
  n=$(grep -c -- '^--- PASS: TestC0633' "$w.out")
  if [[ $rc == 0 && $n != "$want" ]]; then # never a vacuous pass: every named case ran
    echo "$n TestC0633 cases passed, want $want" >&2
    rc=1
  fi
  rm -rf "$w" "$w.out"
  return "$rc"
}

M1=5fa010073e51606d2ffb43fe9cfa78e6f5a0f7631955f560814b316de2c10591 # mask_test.go
M2=f5924bf08a98baaa511765f6d68a34028d9047df68a40054d29fee014617fcd9 # edits_test.go, insert-mask.txt, insert-call.txt

# AC1: while sequestered, every edited file is its base (the merge base with origin/main) with exactly c0633's change, and
# nothing else in the two folders changed; always, both copies of each edited file are the same and each golden holds the
# mask once.
edits() {
  local f d n bad=0
  for n in "${FIVE[@]}"; do
    f="golden-dispatch__$n.txt"
    cmp "${GOLDEN_DIRS[0]}/$f" "${GOLDEN_DIRS[1]}/$f" || bad=1
    for d in "${GOLDEN_DIRS[@]}"; do
      [[ $(grep -o '<QUESTIONS> ' "$d/$f" | wc -l | tr -d ' ') == 1 ]] || { echo "$d/$f does not hold the mask once" >&2; bad=1; }
    done
  done
  cmp "${TEST_DIRS[0]}/port_golden_test.go" "${TEST_DIRS[1]}/port_golden_test.go" || bad=1
  ((bad == 0)) || return 1
  [[ $A == "$HERE/acceptance" ]] || return 0 # promoted: the base comparison ran before done
  same "$M2" "$A/edits_test.go" "$A/insert-mask.txt" "$A/insert-call.txt" || return 1
  local base b="$PWD/.cache/c0633-base-$$" want got
  base=$(git -C "$ZN_ROOT" merge-base HEAD origin/main) || return 1
  want=$(
    for d in "${TEST_DIRS[@]}"; do echo "$d/port_golden_test.go"; done
    for d in "${GOLDEN_DIRS[@]}"; do for n in "${FIVE[@]}"; do echo "$d/golden-dispatch__$n.txt"; done; done
  )
  got=$(git diff --relative --name-only "$base" -- "${TEST_DIRS[@]}")
  [[ $(sort <<<"$got") == $(sort <<<"$want") ]] || {
    echo "the files changed under the two folders since $base are not exactly c0633's twelve:" >&2
    diff <(sort <<<"$want") <(sort <<<"$got") >&2
    return 1
  }
  rm -rf "$b"
  while read -r f; do # laid out by path from the home, as C0633_TREE (the home) is
    mkdir -p "$b/$(dirname "$f")" && git show "$base:./$f" >"$b/$f" || return 1
  done <<<"$want"
  C0633_BASE="$b" C0633_TREE="$PWD" C0633_INSERTS="$A" gotest '^TestC0633EditsOnTheBase$' 1 mask_test.go edits_test.go
  local rc=$?
  rm -rf "$b"
  return "$rc"
}

# AC2: the mask's rules, each by its named case.
rules() {
  same "$M1" "$A/mask_test.go" || return 1
  gotest '^TestC0633(MasksTheSpan|SentenceInsideKeepsTheGolden|ChangeOutsideFails|MissingAnchorFails|SpanStillSaysWhatItMust|OtherCasesUnmasked|OnlyTheFiveGoldensHoldTheMask|GoldenTestCallsTheMask)$' 8 mask_test.go
}

# AC3: the real comparison, on a zn built from a copy of this tree: the five goldens pass with f0504's sentence added
# inside the span; one of them passes as built and fails, on its golden or its mask, when a byte or a sentence is added
# just outside the span or its start is gone (AC4 runs every golden as built).
# A one-time proof: it runs while the ticket is sequestered.
proof() {
  [[ $A == "$HERE/acceptance" ]] || return 0 # promoted: the proof ran before done
  local w="$PWD/.cache/c0633-proof-$$" rc=0
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/go/" && cp "$w/go/internal/dispatch/prompt.go" "$w/prompt.go" || return 1
  variant() { # <label> <pass|fail> <cases> <perl substitution, or "">
    local p="$w/go/internal/dispatch/prompt.go" c
    cp "$w/prompt.go" "$p"
    if [[ -n $4 ]]; then
      perl -0pi -e "$4" "$p"
      ! cmp -s "$p" "$w/prompt.go" || { echo "$1: the change did not apply to prompt.go" >&2; return 1; }
    fi
    (cd "$w/go" && goenv go build -buildvcs=false -o "$w/zn" ./cmd/zn) || return 1
    (cd "$w/go" && ZN_PORT_BIN="$w/zn" ZN_PORT_GOLDEN= ZN_PORT_CAPTURE= ZN_PORT_AGAIN= ZN_PORT_KEEP= \
      goenv go test -count=1 -timeout 1800s -v -run "^TestPortGolden\$/^dispatch/($3)\$" ./internal/porttest) >"$w/log" 2>&1
    for c in ${3//|/ }; do
      if [[ $2 == pass ]]; then
        grep -qF -- "--- PASS: TestPortGolden/dispatch/$c (" "$w/log" || { echo "$1: dispatch/$c did not pass" >&2; grep -E -e '--- FAIL|differs|first difference|golden:|now: |panic|timed out|\.go:[0-9]+:' "$w/log" | head -30 >&2; return 1; }
      else
        grep -qF -- "--- FAIL: TestPortGolden/dispatch/$c (" "$w/log" && grep -qE -e "dispatch/$c( differs from|: the questions.md span)" "$w/log" || { echo "$1: dispatch/$c did not fail on its golden or its mask" >&2; return 1; }
      fi
    done
    echo "$1: dispatch/{${3//|/,}} $2 as they must"
  }
  local all="${FIVE[*]}" one="new-in-a-project"
  all="${all// /|}"
  variant "as built" pass "$one" "" &&
    variant "f0504's sentence inside the span" pass "$all" 's/(?=\QA review that leaves a refutation\E)/Word each question and option as the `## Choice prompts` section of `z-nile\/skills\/zz-rules\/SKILL.md` says. /' &&
    variant "a byte just before the span" fail "$one" 's/(?=\QWhen a decision still needs the user\E)/ /' &&
    variant "a sentence just before the span" fail "$one" 's/(?=\QWhen a decision still needs the user\E)/Read the handoff first. /' &&
    variant "a byte just after the span" fail "$one" 's/\QA review that leaves a refutation or\E/A review that leaves a refutation, or/' &&
    variant "the span's start gone" fail "$one" 's/\QWhen a decision still needs the user\E/When a decision needs the user/' || rc=1
  rm -rf "$w"
  return "$rc"
}

# AC4: c0594's golden test and its copy are gofmt-clean and vet clean, every golden passes on a zn built from this tree,
# and the acceptance holds no Luau.
tidy() {
  local bad w="$PWD/.cache/c0633-tidy-$$" rc
  bad=$(gofmt -l go/internal/porttest tests/acceptance/c0594/*.go "$A"/*.go) || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  (cd go && goenv go vet ./internal/porttest) || return 1
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0633's acceptance holds Luau" >&2; return 1; }
  mkdir -p "$w" && (cd go && goenv go build -buildvcs=false -o "$w/zn" ./cmd/zn) || return 1
  (cd go && ZN_PORT_BIN="$w/zn" ZN_PORT_GOLDEN= ZN_PORT_CAPTURE= ZN_PORT_AGAIN= \
    goenv go test -count=1 -timeout 2400s -run '^TestPortGolden$' ./internal/porttest) >"$w/log" 2>&1
  rc=$?
  ((rc == 0)) || grep -E -e '--- FAIL|first difference|golden:|now: |panic|timed out|\.go:[0-9]+:' "$w/log" | head -40 >&2
  rm -rf "$w"
  return "$rc"
}

check "AC1: both copies of c0594's golden test are their base with exactly c0633's two insertions, the five dispatch goldens in both folders are their base with exactly the questions.md span replaced by one placeholder, nothing else in those folders changed, and both copies stay the same" edits
check "AC2: the mask keeps the golden when the span changes or gains a sentence, fails a change outside the span, a missing, doubled or misplaced anchor and a span over two lines, fails a span that no longer names questions.md, 2 to 3 alternatives, a recommendation or the stop, leaves every other case as it is, and TestPortGolden applies it to every record before comparing" rules
check "AC3: on a zn built from this tree the five dispatch goldens pass with f0504's sentence inside the span, and dispatch/new-in-a-project passes as built and fails on its golden or its mask with a byte or a sentence added just before the span, a byte added just after it, or its start gone" proof
check "AC4: c0594's golden test and its copy are gofmt-clean and vet clean, every golden passes on a zn built from this tree, and the acceptance holds no Luau" tidy

finish
