#!/usr/bin/env bash
# Acceptance checks for f0661. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0661 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0661"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

# Runs one sequestered Go test file overlaid into its package (`go test -overlay`: the module is never written; the
# overlay map lives under the home's .cache) inside the signal jail, and fails unless exactly the named number of the
# pattern's cases passed and none was skipped.
gotest() { # <package dir under go/internal> <test file> <pattern> <want cases>
  local pkg=$1 file=$2 pattern=$3 want=$4 w="$PWD/.cache/f0661-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/$pkg/f0661_$file" "$A/$file" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -overlay "$w/overlay.json" -run "$pattern" "./internal/$pkg") >"$w/out" 2>&1
  rc=$?
  cat "$w/out"
  n=$(grep -c -- '^--- PASS: TestF0661' "$w/out")
  if ((rc != 0)) || [[ $n != "$want" ]] || grep -q -- '--- SKIP:' "$w/out"; then
    echo "$n TestF0661 cases passed (want $want), exit $rc" >&2
    rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

# the documented rule: zz-rules and the root .models.toml's header say how a list rotates, and the old first-entry rule is gone
docs() {
  local rules=skills/zz-rules/SKILL.md models="$ZN_ROOT/.models.toml" s
  for s in "a list rotates: the entry at (activity ordinal + ticket number) mod its length" "entry=<i>/<n>" \
    "the lowest member's number" "[clis.<cli>.review]" "a review on the model that wrote the text is allowed, not preferred"; do
    grep -qF -- "$s" "$rules" || { echo "$rules lacks: $s" >&2; return 1; }
  done
  ! grep -qF "S1a resolves its first entry" "$rules" || { echo "$rules still says a list resolves its first entry" >&2; return 1; }
  for s in "# A level may be a list: it rotates by ticket" "same-model=yes" "(review.light)" "(review.heavy)"; do
    grep -qF -- "$s" "$models" || { echo "$models lacks: $s" >&2; return 1; }
  done
}

ac4() { gotest cmd/guardutil rotation_test.go '^TestF0661AC4[A-Z]' 4 && gotest cmd/work work_test.go '^TestF0661AC4[A-Z]' 3; }
ac6() { gotest cmd/guardutil rotation_test.go '^TestF0661AC6[A-Z]' 1 && gotest cmd/model model_test.go '^TestF0661AC6[A-Z]' 2 && gotest setup setup_test.go '^TestF0661AC6[A-Z]' 1; }
# c0654 is folded into this ticket and closed with it
# (the working tree's list: `./zn close --carry` closes it in the layer's branch, and `./zn status` reads origin/main)
folded() { "$ZN_ROOT/zn" list closed --project z-nile | grep -qw -e c0654 || { echo "c0654 is not closed" >&2; return 1; }; }
ac10() { gotest cmd/guardutil rotation_test.go '^TestF0661AC10[A-Z]' 1 && docs && folded; }

check "AC1: a level's list resolves at (activity ordinal + turn) mod its length; an answer takes its writer's ordinal, a bare alias the first entry" gotest cmd/guardutil rotation_test.go '^TestF0661AC1[A-Z]' 4
check "AC2: a one-model level, as a table, a plain id or a one-entry list, resolves exactly as before on every turn; a list may repeat a model" gotest cmd/guardutil rotation_test.go '^TestF0661AC2[A-Z]' 2
check "AC3: a review scans past its authors' models; neon:opus:opus:neon takes turns and hydrogen:sonnet:hydrogen runs hydrogen two turns in three" gotest cmd/guardutil rotation_test.go '^TestF0661AC3[A-Z]' 3
check "AC4: every entry is held, a session runs only its ticket's pick, and --can, waiting, fallbacks, the builder guess and work next follow the turn" ac4
check "AC5: an empty list or an entry that is neither an id nor a table is refused with the file and level, and every entry is held to offers and the live catalog" gotest cmd/guardutil rotation_test.go '^TestF0661AC5[A-Z]' 2
check "AC6: grok rotates through its families: it hands on as agent does, its session model is read and guarded, and setup takes its other families" ac6
check "AC7: ./zn model's line ends entry=<i>/<n> for a list of two or more, and is unchanged for one model" gotest cmd/model model_test.go '^TestF0661AC7[A-Z]' 1
check "AC8: ./zn model, ./zn dispatch, an agy session, a grok session and the lifecycle guard follow the ticket's pick end to end" lune run tests/run -- "$A/cli.spec.luau"
check "AC9: the setup page opens on keep for a models file whose levels rotate and refuses to rewrite it, naming them" gotest setup setup_test.go '^TestF0661AC9[A-Z]' 3
check "AC10: the checked-in .models.toml rotates agy, agent and grok on two models or more, agy among them on Gemini Helium, never pairs a writer with its own model, and the rule is documented; c0654 is closed" ac10
check "AC11: the promoted specs this chore narrows differ from their base only by the narrowing, pinned whole" lune run tests/run -- "$A/narrowed.spec.luau"

finish
