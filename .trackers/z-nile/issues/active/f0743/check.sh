#!/usr/bin/env bash
# Acceptance checks for f0743. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0743 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0743"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 name log rc unformatted tmpbase
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0743 acceptance must hold no .luau files"; return 1; }
  "$ZN_ROOT/zn" version >/dev/null || return 1
  tmpbase="${TMPDIR:-$PWD/.cache/.tmp}"
  mkdir -p "$tmpbase" || return 1
  log=$(mktemp "$tmpbase/f0743-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0743_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/harness_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac6() {
  local unformatted
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0743 acceptance must hold no .luau files"; return 1; }
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" &&
    GOTELEMETRY=off go vet ./... &&
    GOTELEMETRY=off go run ./cmd/sigguard . &&
    pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/assets ./internal/boundcmd ./internal/harness ./internal/setup ./internal/cmd/hook ./cmd/zn &&
    pickman_signal_jail -- go test -count=1 -timeout 300s -run '^TestLiveSpecsWatchEveryGoSource$' ./cmd/znlive)
}

check "AC1: znbuild.sh embeds skills without lessons/history and zn install writes ~/.local/bin/zn plus all 6 user skill roots (including ~/.kimi-code/skills) with .zn-skills.json and no ~/.cache/zn" gotest 1 '^TestF0743AC1_InstallEmbedsAndDeploysUserSkills$'
check "AC2: zn install and --skills-only are idempotent, preserve unowned/colliding skills with warning, restore mutated owned skills, remove retired owned skills, and refuse symlinks" gotest 2 '^TestF0743AC2_SkillInstallIdempotentNonDestructiveAndSafe$'
check "AC3: sync and done refresh user-level skills when z-nile/ changes or owned skills are missing/stale and skip writes on non-z-nile commits when current" gotest 3 '^TestF0743AC3_SyncAndDoneRefreshUserSkills$'
check "AC4: zn init merges .claude/settings.json, .agents/hooks.json, .agents/skills.json, and .cursor/hooks.json non-destructively, keeps Claude hook_event_name and supports Cursor beforeShellExecution, is idempotent, and --models skips harness files" gotest 4 '^TestF0743AC4_InitWiresHarnessesNonDestructively$'
check "AC5: zn init excludes generated untracked harness paths by default, preserves vendored links/hooks, supports --track-harness opt-in without committing, and refuses symlinks" gotest 5 '^TestF0743AC5_InitExcludeDefaultAndTrackHarnessOptIn$'
check "AC6: Go formatting, vet, sigguard, assets/boundcmd/harness/setup/hook/zn suites (incl. foreign/system non-write and rebuild/symlink edge tests), and TestLiveSpecsWatchEveryGoSource pass with no Luau in acceptance/" ac6

finish