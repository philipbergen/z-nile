#!/usr/bin/env bash
# Acceptance checks for f0618. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered files: here before `./zn done`, promoted to its project's tests/acceptance/f0618 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0618"
FENCE="$PWD/lib/fence.sh"

# Every check but one is a `go test` case (z-nile is Go only). The in-package probes reach znile/internal/*, which no
# module outside znile may import, so they run in one copy of z-nile/go under z-nile/.cache, made once per run: AC1's in
# internal/gitx, AC2-AC6's in internal/porttest with porttest_helpers_test.go (porttest's fixtures drive the zn built
# from this tree under <checkout>/.cache/port), AC6's broker probe in internal/cmd/dispatch and its tripwire probe in
# internal/trackerstate. The black-box file runs as a command-line test from z-nile/go. Every go test runs inside the
# signal jail, as the gate runs them. The one exception is staged_proof (AC5, G16): it starts the real spec runner,
# which jails itself, and macOS cannot nest that jail inside the signal jail (design-review-002 F1).
# check runs each criterion in a command substitution, so a folder a criterion makes is invisible to this shell: the
# copy is made here, before the first check, and removed by this shell's trap; staged_proof removes its own clone in
# its own subshell (design-review-003 F6).
WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

copy() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/f0618-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac1_gitx_plumbing_test.go" "$WORK/go/internal/gitx/f0618_ac1_test.go" || return 1
  local f
  for f in porttest_helpers ac2_close_rework ac3_approve ac4_capture ac5_prep_raft ac6_dispatch; do
    cp "$A/${f}_test.go" "$WORK/go/internal/porttest/f0618_${f}_test.go" || return 1
  done
  cp "$A/ac6_broker_test.go" "$WORK/go/internal/cmd/dispatch/f0618_ac6_broker_test.go" || return 1
  cp "$A/ac6_trackerstate_test.go" "$WORK/go/internal/trackerstate/f0618_ac6_trackerstate_test.go" || return 1
}

# gotest <log> <dir> <go test args...>: go test in dir, in the jail; prints the log's tail when it fails.
gotest() {
  local log=$1 dir=$2
  shift 2
  (source "$FENCE" && cd "$dir" && GOTELEMETRY=off F0618_TOP="$ZN_ROOT" pickman_signal_jail -- go test "$@") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
}

# probes <n> <package>: AC n's in-package tests of one package in the copy; each must run and pass, none skip.
probes() {
  local n=$1 pkg=$2 log
  copy || return 1
  log="$WORK/ac$n-${pkg//\//_}.log"
  gotest "$log" "$WORK/go" -count=1 -v -timeout 1800s -run "^TestF0618AC${n}_" "./$pkg" || return 1
  grep -q -- "--- PASS: TestF0618AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

# blackbox <n> <file>: a command-line test of this AC from z-nile/go; it must run and pass.
blackbox() {
  local n=$1 file=$2 log
  copy || return 1
  log="$WORK/ac$n-$file.log"
  gotest "$log" "$PWD/go" -count=1 -v -timeout 1800s -run "^TestF0618AC${n}_" "$A/$file" || return 1
  grep -q -- "--- PASS: TestF0618AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

# suites <package>...: the packages' own suites, in the copy.
suites() {
  copy || return 1
  gotest "$WORK/suites.log" "$WORK/go" -count=1 "$@"
}

# staged_proof: zn check and zn promote-check of items prepared in their stages, with the real tooling and runner and
# the main checkout's .cache/.git sentinel in place, in a clone of this tree under $PWD/.cache (its origin a bare
# clone sharing this checkout's objects, at HEAD, with this working tree's guards). A z-nile item's staged check.sh
# finds ac.sh and its own staged acceptance folder; a clean staged spec passes promote-check and one naming a banned
# variable fails it; a staged check.sh naming its own folder by literal path is refused, naming $HERE; a pickman item's
# staged spec loads @logic through the generated .luaurc; and the clone's main checkout gains no file. The zn is the
# one built from this tree. Not a go test: see the head of this file.
staged_proof() (
  STAGED=""
  trap '[[ -n $STAGED ]] && rm -rf -- "${STAGED:?}"' EXIT
  staged_body
)

staged_body() {
  local m znbin out id pid dir pdir check banned f
  mkdir -p "$PWD/.cache" || return 1
  STAGED=$(mktemp -d "$PWD/.cache/f0618-staged.XXXXXX") || return 1
  m="$STAGED/main" znbin="$STAGED/zn-under-test"
  (cd "$PWD/go" && GOTELEMETRY=off go build -buildvcs=false -o "$znbin" ./cmd/zn) || {
    echo "staged proof: go build of zn failed"
    return 1
  }
  git clone -q --bare --shared "$ZN_ROOT" "$STAGED/origin.git" &&
    git -C "$STAGED/origin.git" branch -f main "$(git -C "$ZN_ROOT" rev-parse HEAD)" &&
    git -C "$STAGED/origin.git" symbolic-ref HEAD refs/heads/main &&
    git clone -q -b main "$STAGED/origin.git" "$m" || {
    echo "staged proof: the clone failed"
    return 1
  }
  export GIT_AUTHOR_NAME=f0618 GIT_AUTHOR_EMAIL=f0618@example.invalid GIT_COMMITTER_NAME=f0618 GIT_COMMITTER_EMAIL=f0618@example.invalid
  for f in lib/ac.sh lib/fence.sh lib/scratch.sh; do # this working tree's guards (home-relative), committed or not
    cp "$PWD/$f" "$m/z-nile/$f" || return 1
  done
  if [[ -n $(git -C "$m" status --porcelain) ]]; then
    git -C "$m" commit -qam "f0618 proof: the working tree's guards" && git -C "$m" push -q origin main || return 1
  fi
  mkdir -p "$m/.cache" "$STAGED/home" && printf 'gitdir: /nonexistent/pickman-fence\n' >"$m/.cache/.git" || return 1
  if [[ -d "${HOME:-}/.rokit" ]]; then
    cp -R "$HOME/.rokit" "$STAGED/home/.rokit" || return 1
  fi

  # f18zn <args...>: the built zn in the clone's main checkout, as a person at a plain shell
  f18zn() {
    (cd "$m" && env HOME="$STAGED/home" ZN_TOP="$m" ZN_CWD= ZN_LIVE=off PICKMAN_WATCH_NET=off GIT_TERMINAL_PROMPT=0 \
      ZN_STAGE_DIR= ZN_STAGE_ROOT= ZN_DISPATCH= ZN_HEADLESS= ZN_PUBLISH_BROKER= ZN_PUBLISH_TOKEN= \
      GIT_AUTHOR_NAME=f0618 GIT_AUTHOR_EMAIL=f0618@example.invalid GIT_COMMITTER_NAME=f0618 GIT_COMMITTER_EMAIL=f0618@example.invalid \
      "$znbin" "$@") 2>&1
  }
  # f18item <project> <slug>: a new issue of project, challenged, claimed and staged from the main checkout, in F18ID
  f18item() {
    local said new doc
    said=$(f18zn new issue c "$2" --project "$1" --desc "a staged check") || {
      echo "staged proof: zn new issue in the main checkout failed: $said"
      return 1
    }
    new=$(printf '%s\n' "$said" | sed -n 's|.*issues/\(c[0-9]\{4\}\)/.*|\1|p' | head -n 1)
    [[ -n $new ]] || {
      echo "staged proof: zn new issue named no document: $said"
      return 1
    }
    git -C "$m" pull -q --ff-only || return 1
    doc=$(cd "$m" && git ls-files "*/issues/$new/$new.md") && [[ -n $doc ]] || return 1
    # a challenged idea has its review on origin: status preparing refuses one without (design-review-003 F1)
    sed -e 's/^idea: unchallenged/idea: challenged/' "$m/$doc" >"$m/$doc.new" && mv "$m/$doc.new" "$m/$doc" &&
      printf '%s\n' '# Idea review 001' '' '## Findings' '' 'none' '' '## Verdict' '' 'approve' >"$m/${doc%/*}/idea-review-001.md" &&
      git -C "$m" add -A && git -C "$m" commit -qm "tracker: challenge $new" && git -C "$m" push -q origin main || return 1
    out=$(f18zn status "$new" preparing) || {
      echo "staged proof: zn status $new preparing in the main checkout failed: $out"
      return 1
    }
    out=$(f18zn stage "$new" --kind prep) || {
      echo "staged proof: zn stage $new failed: $out"
      return 1
    }
    F18ID=$new
  }
  # f18line <check.sh> <line>: the line added before finish
  f18line() {
    local text
    text=$(<"$1")
    if [[ $text == *$'\n'finish* ]]; then
      printf '%s\n%s\nfinish\n' "${text%$'\n'finish*}" "$2" >"$1"
    else
      printf '%s\n%s\nfinish\n' "$text" "$2" >"$1"
    fi
  }

  f18item z-nile staged-check-proof || return 1
  id=$F18ID
  dir="$m/.cache/plumbing/$id/.trackers/z-nile/issues/$id"
  mkdir -p "$dir/acceptance" || return 1
  printf '%s\n' '--!strict' 'local t = require("@tests/lib/t")' '' 'return t.spec("staged", function(it)' \
    '	it("holds", function()' '		t.expect(1 + 1).toBe(2)' '	end)' 'end)' >"$dir/acceptance/clean.spec.luau"
  f18line "$dir/check.sh" 'check "AC1: the staged spec holds" lune run tests/run -- "$A/clean.spec.luau"'
  check=$(<"$dir/check.sh")
  out=$(f18zn check "$id") && [[ $out == *PASS* ]] || {
    echo "staged proof: zn check of the staged $id did not pass past the .cache/.git sentinel: $out"
    return 1
  }
  out=$(f18zn promote-check "$id") || {
    echo "staged proof: zn promote-check refused a clean staged spec: $out"
    return 1
  }
  out=$(git -C "$m" status --porcelain --untracked-files=all)
  [[ -z $out && ! -e $m/z-nile/tests/acceptance/$id ]] || {
    echo "staged proof: the staged checks wrote into the main checkout: $out"
    return 1
  }
  banned=GIT_
  banned+=DIR # spelled in two parts, so this file names no banned variable
  printf '%s\n' '--!strict' 'local process = require("@lune/process")' 'local t = require("@tests/lib/t")' '' \
    'return t.spec("banned", function(it)' '	it("reaches out", function()' \
    "		local r = process.exec(\"git\", { \"status\" }, { env = { $banned = \"../.git\" } })" \
    '		t.expect(r.ok).toBe(true)' '	end)' 'end)' >"$dir/acceptance/banned.spec.luau"
  if out=$(f18zn promote-check "$id"); then
    echo "staged proof: zn promote-check passed a staged spec that names a banned variable: $out"
    return 1
  fi
  mv "$dir/acceptance/banned.spec.luau" "$STAGED/banned.spec.luau" || return 1
  f18line "$dir/check.sh" "check \"AC2: literal\" test -d \"\$ZN_ROOT/.trackers/z-nile/issues/$id/acceptance\""
  if out=$(f18zn check "$id") || [[ $out != *'$HERE'* ]]; then
    echo "staged proof: zn check took a staged check.sh naming its own folder by literal path, or did not name \$HERE: $out"
    return 1
  fi
  printf '%s\n' "$check" >"$dir/check.sh"

  f18item pickman staged-game-proof || return 1
  pid=$F18ID
  pdir="$m/.cache/plumbing/$pid/.trackers/pickman/issues/$pid"
  mkdir -p "$pdir/acceptance" || return 1
  printf '%s\n' '--!strict' 'local Awareness = require("@logic/Awareness")' 'local t = require("@tests/lib/t")' '' \
    'return t.spec("staged game", function(it)' '	it("loads a game module", function()' \
    '		t.expect(Awareness ~= nil).toBe(true)' '	end)' 'end)' >"$pdir/acceptance/game.spec.luau"
  f18line "$pdir/check.sh" 'check "AC1: the staged game spec loads @logic" lune run tests/run -- "$A/game.spec.luau"'
  out=$(f18zn check "$pid") && [[ $out == *PASS* ]] || {
    echo "staged proof: zn check of the staged pickman $pid did not load @logic through the stage's .luaurc: $out"
    return 1
  }
  out=$(git -C "$m" status --porcelain --untracked-files=all)
  [[ -z $out ]] || {
    echo "staged proof: the staged checks left the main checkout dirty: $out"
    return 1
  }
}

ac1() { probes 1 internal/gitx && suites ./internal/gitx ./internal/publish ./internal/plumbing ./internal/cmd/doctor; }
ac2() { probes 2 internal/porttest && suites ./internal/cmd/closecmd ./internal/cmd/rework; }
ac3() { probes 3 internal/porttest && suites ./internal/cmd/approve; }
ac4() { probes 4 internal/porttest && suites ./internal/cmd/land ./internal/cmd/idea ./internal/cmd/guess ./internal/cmd/newcmd ./internal/cmd/stage; }
ac5() {
  probes 5 internal/porttest && staged_proof &&
    suites ./internal/plumbing ./internal/cmd/stage ./internal/cmd/status ./internal/cmd/land ./internal/cmd/fold \
      ./internal/cmd/unfold ./internal/cmd/recombine ./internal/cmd/check ./internal/cmd/checkdesign ./internal/cmd/lessons
}
ac6() {
  probes 6 internal/porttest && probes 6 internal/cmd/dispatch && probes 6 internal/trackerstate &&
    suites ./internal/trackerstate ./internal/dispatch ./internal/cmd/dispatch ./internal/publish
}
ac7() {
  blackbox 7 ac7_hygiene_test.go || return 1
  # the code-building commands keep their worktrees, the Go fixtures' scrub, and the guards over every Go source hold
  suites ./internal/cmd/worktree ./internal/cmd/start ./internal/cmd/finish ./internal/cmd/done ./internal/gittest || return 1
  gotest "$WORK/guards.log" "$WORK/go" -count=1 -run 'TestNoGoSourceRecordsAnApproval|TestRoutesAreTheReviewedSet|TestNoRouteOrMethodCanApprove|TestTheCoreHasNoApproveOp' ./internal/web || return 1
  gotest "$WORK/watch.log" "$WORK/go" -count=1 -run 'TestLiveSpecsWatchEveryGoSource' ./cmd/zn || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (cd "$PWD/go" && go vet ./... && go run ./cmd/sigguard .) || return 1
  # the c0594 goldens and their test twins move in lockstep: every golden and both shared .go files are byte-identical
  local g name
  for g in "$PWD/tests/acceptance/c0594"/golden-*.txt; do
    name=${g##*/}
    cmp "$g" "$PWD/go/internal/porttest/testdata/port/$name" || {
      echo "c0594 twin mismatch: $name"
      return 1
    }
  done
  for name in port_cases_run_test.go port_cases_test.go; do
    cmp "$PWD/tests/acceptance/c0594/$name" "$PWD/go/internal/porttest/$name" || {
      echo "c0594 twin mismatch: $name"
      return 1
    }
  done
  gotest "$WORK/port.log" "$WORK/go" -count=1 -timeout 1800s -run '^TestPort' ./internal/porttest || return 1
  # the skill-doc pins f0618's doc edits must keep (they extend the skills, never rewrite a pinned sentence)
  local pins=() p
  for p in tests/acceptance/c0467/slim-skills.spec.luau tests/acceptance/c0117/docs.spec.luau; do
    [[ -f $p ]] && pins+=("$p")
  done
  ((${#pins[@]} == 0)) || ZN_LUAU_SPECS=run lune run tests/run -- "${pins[@]}"
}

copy || echo "f0618: the copy of z-nile/go could not be made here; each criterion tries again"
check "AC1: internal/gitx batched plumbing and merge-tree, internal/plumbing staging and prep validation, and the Git 2.38 floor" ac1
check "AC2: worktree-free zn close and zn rework from the main checkout with --carry and every guard kept" ac2
check "AC3: worktree-free zn approve on origin/main, refs/zn/pending-approve retry, stale drop, --apply, queue, staged refusal" ac3
check "AC4: worktree-free capture (new issue, idea, guess --stage, land --capture) under the capture-completion rules" ac4
check "AC5: worktree-free z-design and z-raft with staged checks, coherence reviews, recombine and fail-closed land" ac5
check "AC6: worktree-free dispatch steps, broker prep/raft landing without PRs, auto_merge gate, vetMain, retry" ac6
check "AC7: non-goals, Go hygiene, approval and live-watch guards, guard tables, c0594 twins, skill docs and doc pins" ac7

finish
