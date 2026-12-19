#!/usr/bin/env bash
# E2: runs f0626's five sequestered Go tests through check.sh's own gotest helper, and f0532's AC3 and AC4 (its metrics section and
# its rulings reader, which f0626 extends) through f0532's, against a home whose go/ is a copy of z-nile/go with f0532's prototype
# and then this prototype.diff applied (the raft's order: f0532 first). Usage, from the repository top (bounded):
#   ./zn run --time 900 -- bash .trackers/z-nile/issues/f0626/experiments/E2-prototype/run-acceptance.sh <scratch dir>
set -u
top=$(pwd -P)
item="$top/.trackers/z-nile/issues/f0626"
base="$top/.trackers/z-nile/issues/f0532"
home=${1:?scratch dir}
rm -rf "$home" && mkdir -p "$home/.cache" && cp -R "$top/z-nile/go" "$home/go" || exit 1
(cd "$home" && patch -s -p1 -d go <"$base/experiments/E4-prototype/prototype.diff" && patch -s -p1 -d go <"$item/experiments/E2-prototype/prototype.diff") || exit 1
cd "$home" || exit 1
ZN_ROOT=$PWD
rc=0
A="$item/acceptance"
eval "$(awk '/^digest\(\)/{print; next} /^(same|gotest)\(\)/{on=1} on{print} on&&/^}/{on=0} /^T[0-9]=/{print}' "$item/check.sh")"
gotest "$T1" trust_test.go internal/trust || rc=1
gotest "$T2" hygiene_test.go internal/trust || rc=1
gotest "$T3" rulings_trust_test.go internal/cmd/rulings || rc=1
gotest "$T4" trustfacts_test.go internal/cmd/trustfacts || rc=1
gotest "$T5" metrics_trust_test.go internal/cmd/metrics || rc=1
A="$base/acceptance"
eval "$(awk '/^digest\(\)/{print; next} /^(same|gotest)\(\)/{on=1} on{print} on&&/^}/{on=0} /^L[0-9]=/{print}' "$base/check.sh")"
gotest "$L3" metrics_leadtime_test.go internal/cmd/metrics || rc=1
gotest "$L4" rulings_test.go internal/cmd/rulings || rc=1
echo "rc=$rc"
exit "$rc"
