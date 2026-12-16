#!/usr/bin/env bash
# f0533 E12 (design-review-001 F1): run the sequestered acceptance against the prototype adapter. Copies z-nile/go and
# z-nile/lib/fence.sh into a scratch folder under this checkout's z-nile/.cache, adds the prototype's internal/dream, a stub of
# f0531's taste.CandidateLine, the prototype adapter as internal/cmd/dream and a hook that sends `zn dream` to it, then runs
# the packages' own tests and every acceptance file from the copy, in the signal jail, with TMPDIR inside .cache. Reads the checkout; writes only .cache.
# Usage, from the checkout's top: ./zn run --time 1500 -- bash .trackers/z-nile/issues/f0533/experiments/prototype/accept.sh [go test flags]
# A mutant: MUT_FILE=<path under the copied z-nile/go> MUT_EXPR=<perl -0 substitution>; it must change the file.
set -euo pipefail
T=$PWD; H="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"; A="$(cd "$H/../../acceptance" && pwd -P)"
mkdir -p "$T/z-nile/.cache"
W=$(mktemp -d "$T/z-nile/.cache/f0533-proto.XXXXXX"); trap 'rm -rf "$W"' EXIT
mkdir -p "$W/z-nile/lib" "$W/tmp"
cp -R z-nile/go "$W/z-nile/go"
cp z-nile/lib/fence.sh "$W/z-nile/lib/fence.sh"
mkdir -p "$W/z-nile/skills/zz-rules"
cp z-nile/skills/zz-rules/SKILL.md "$W/z-nile/skills/zz-rules/SKILL.md"; cp z-nile/README.md "$W/z-nile/README.md"
python3 "$H/applytext.py" "$H/../../f0533.md" "$W"
G="$W/z-nile/go"
mkdir -p "$G/internal/dream" "$G/internal/taste" "$G/internal/cmd/dream"
cp "$H"/dream/*.go "$G/internal/dream/"; cp "$H/taste/taste.go" "$G/internal/taste/"
cp "$H"/cmddream/*.go "$G/internal/cmd/dream/"; cp "$H/cmddream/zz_hook.go.txt" "$G/cmd/zn/zz_dreamproto.go"
if [[ -n ${MUT_FILE:-} ]]; then
  cp "$G/$MUT_FILE" "$W/mut.orig"; perl -0pi -e "$MUT_EXPR" "$G/$MUT_FILE"
  cmp -s "$G/$MUT_FILE" "$W/mut.orig" && { echo "mutant did not apply: $MUT_EXPR"; exit 3; }
fi
export GOTELEMETRY=off GOTOOLCHAIN=local
(cd "$G" && go vet ./internal/dream ./internal/cmd/dream)
# shellcheck source=/dev/null
source "$T/z-nile/lib/fence.sh"
cd "$G"
# the packages' own tests first (the schedule's launchd and cron cases against a fake Runner), then the acceptance
set +e
TMPDIR="$W/tmp" pickman_signal_jail -- go test -count=1 -timeout 300s -v ./internal/dream ./internal/cmd/dream >"$W/inpkg.log" 2>&1
rc=$?
set -e
grep -E '^(--- |ok|FAIL)' "$W/inpkg.log" || true
[[ $rc -eq 0 ]] || { tail -30 "$W/inpkg.log"; echo "--- FAIL: the packages' own tests"; exit 1; }
TMPDIR="$W/tmp" ZN_ROOT="$W" pickman_signal_jail -- go test -count=1 -timeout 1200s -v "$@" "$A"/*.go
