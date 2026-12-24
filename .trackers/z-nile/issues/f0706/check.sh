#!/usr/bin/env bash
# Acceptance checks for f0706. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0706 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0706"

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
# Runs one sequestered Go test file from a copy of z-nile/go under the home's .cache, beside the named package's own files,
# under pickman_signal_jail, after checking its digest, and fails unless its TestF0706 cases ran and passed.
gotest() { # <sha256> <test file> <package dir>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/f0706-go-$$-$RANDOM" rc
  rm -rf "$w"
  mkdir -p "$w/$3" && cp -R go/. "$w/" && cp "$A/$2" "$w/$3/f0706_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -run '^TestF0706' "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    # never a vacuous pass: the file's cases ran
    if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestF0706' "$w.out"; then
      echo "no TestF0706 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w"
  return "$rc"
}
# AC6 hygiene: touched Go packages are gofmt-clean and vet-clean, skills document the section and command, and acceptance holds no Luau.
tidy() {
  local p=(internal/outcomes internal/cmd/outcomefacts internal/cmd/outcome internal/cmd/metrics internal/cmd/audit internal/cmd/watchcmd internal/cmd/stateutil internal/trackerstate cmd/zn)
  local bad
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  (cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}") || return 1
  grep -q 'Post-merge outcomes' skills/zz-stats/SKILL.md || { echo "zz-stats does not document the Post-merge outcomes section" >&2; return 1; }
  grep -q 'outcome record' skills/zz-rules/SKILL.md || { echo "zz-rules does not document the outcome command" >&2; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0706's acceptance holds Luau" >&2; return 1; }
}
ac6() {
  gotest "$T6" watch_outcomes_test.go internal/cmd/watchcmd && tidy
}
T1=68d828207115b5b48de5097b4ede9d822ff86ebd971505fc741b3ee8a5441ce9
T2=597f886176684881b70ba63dc10c5074ee01a54c8f76631a9b9ca9ed9f56ba45
T3=3ba8c9e010e844abbf961e9dca9be2973f8348de80666d363b2bcffe33456f51
T4=8ed0559bf10eba9d3c88325e602731106169974b5327aad32e51537dfab23053
T5=d6f2a90928001ba3e4270ecedfb1825a9ea1b010f1517aa61c3089bcff90e315
T6=dcc323326578c88ab5e28c7d823c974ce5fb095944a1be3965f12ca661541f45

check "AC1: internal/outcomes owns the ledger format, 30-day window, qualifying path filter (excluding watch files), strict parser/appender, shared Score/ByTier inclusion rule with per-record counting, reviewer miss share, per-tier rates, and tighten/loosen recommendations with stdlib-only imports and documented exports" \
  gotest "$T1" outcomes_test.go internal/outcomes
check "AC2: internal/cmd/outcomefacts collects qualifying merged changes from first-parent git history (excluding tracker-only, watch-net, and compact commits), resolves risk tier, approval path via origin/main pre_code_approval, and item-qualified review findings (including member review-NNN.md) via shared readers, parses commit bodies, and loads/appends outcomes.md returning repo-relative path" \
  gotest "$T2" outcomefacts_test.go internal/cmd/outcomefacts
check "AC3: ./zn outcome is wired through cmd/zn (sorted in nativeGoCommands, dispatched by run), records and lists outcome rows, refuses recording in the main checkout with an origin, enforces all record invariants with rule-identifying errors while leaving outcomes.md unchanged, and exits 0 on --help" \
  gotest "$T3" outcome_cmd_test.go cmd/zn
check "AC4: ./zn metrics prints the Post-merge outcomes section after Trust streaks with reviewer miss share, per-tier rates and recommendations, clean checkout, .git-less fallback, and loud error on malformed outcomes.md" \
  gotest "$T4" metrics_outcomes_test.go internal/cmd/metrics
check "AC5: ./zn audit validates every registered project's outcomes.md through outcomes.Parse in both RunAudit and GitTree.RunAudit" \
  gotest "$T5" audit_outcomes_test.go internal/cmd/audit
check "AC6: watch-net records post-merge-check outcomes for the newest qualifying commit in prevPassed..head (including after trailing tracker commits) on suite-red and slow-tier-red, skips watch-map-miss-only and non-qualifying ranges, passes VetWatchNetCommit, touched Go packages are gofmt/vet clean, skills document the section and command, and acceptance holds no Luau" \
  ac6

finish
