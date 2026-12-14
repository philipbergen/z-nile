#!/usr/bin/env bash
# c0552 differential (final-review-001 F4): AC5 claims the Go form of provenance, who, record, spend and metrics
# matches the Luau form. go-parity runs each spec in both forms; this compares the two forms' whole outputs instead.
# It builds the Go zn from this checkout (no embedded payload: the five commands are native), runs
# parity-fixture.sh in each form on one fixture, masks what changes from run to run (times, epoch milliseconds,
# shas), and compares stdout, stderr, the exit code and a snapshot of the files the commands wrote.
# The designed differences are listed below; any other difference fails the run (exit 1).
# Real work (two fixture runs, a Go build): run it once, by hand, through ./zn run, never from a spec or check.sh:
#   ./zn run --time 900 -- bash .trackers/z-nile/issues/<state>/c0552/experiments/parity-diff.sh
# Everything it writes is under .cache/c0552-parity-diff.
set -u
here=$(cd "$(dirname "$0")" && pwd -P)
TOP=$(git -C "$here" rev-parse --show-toplevel)
WORK=$TOP/.cache/c0552-parity-diff
mkdir -p "$WORK"
GOBIN=$WORK/zn-go
(cd "$TOP/z-nile/go" && GOCACHE="$TOP/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$GOBIN" ./cmd/zn) || {
  echo "parity-diff: the Go build failed" >&2
  exit 2
}
bash "$here/parity-fixture.sh" lua "$GOBIN" || exit 2
bash "$here/parity-fixture.sh" go "$GOBIN" || exit 2

# Designed differences, by output file (the fixture numbers its commands; the label follows the number):
#   zz-snapshot.txt (one row)          F2: Go spend reads this checkout's Claude and Grok session folders, which the
#                                      Luau misses (its cwd ends in a slash), so its prep row carries the Grok tokens;
#                                      that one row is put back to the Luau's before the snapshots are compared
#   met-nogit, who-nogit, rec-nogit    F3: in a .git-less folder holding .trackers, Go refuses with exit 4 (host.Locate)
#   rec-symlink-cache                  the designed refusal of a symlinked .cache (O_NOFOLLOW; c0552 Design, record)
designed='-(met-nogit|who-nogit|rec-nogit|rec-symlink-cache)\.'
f2go='grok tokens=1750; agent unmeasured; kimi tokens=50\t4\t0\tprep\t1800\t'
f2lua='grok unmeasured; agent unmeasured; kimi tokens=50\t4\t0\tprep\t50\t'
norm() {
  sed -E -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}[ T][0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?Z?)?/WHEN/g' \
    -e 's/(^|[^0-9])[0-9]{13}([^0-9]|$)/\1MS\2/g' -e 's/[0-9a-f]{40}/SHA/g' -e 's/\b[0-9a-f]{7,12}\b/SHORT/g' "$1"
}
cd "$WORK/fxout" || exit 2
n=0 same=0 expected=0 unexpected=0
for f in lua/*; do
  b=$(basename "$f")
  n=$((n + 1))
  if [[ ! -f go/$b ]]; then
    echo "UNEXPECTED $b: no Go output"
    unexpected=$((unexpected + 1))
  elif diff <(norm "lua/$b") <(norm "go/$b" | if [[ $b == zz-snapshot.txt ]]; then sed "s/$f2go/$f2lua/"; else cat; fi) >/dev/null; then
    same=$((same + 1))
  elif [[ $b =~ $designed ]]; then
    expected=$((expected + 1))
    echo "designed $b"
  else
    unexpected=$((unexpected + 1))
    echo "UNEXPECTED $b"
    diff <(norm "lua/$b") <(norm "go/$b") | head -20
  fi
done
echo "parity-diff: $n outputs, $same identical, $expected designed differences, $unexpected unexpected"
[[ $unexpected -eq 0 ]]
