#!/usr/bin/env bash
# E4: runs f0532's five sequestered Go tests through check.sh's own gotest helper against a home whose go/ is a copy of z-nile/go
# with prototype.diff applied. Usage, from the repository top (bounded):
#   ./zn run --time 900 -- bash .trackers/z-nile/issues/f0532/experiments/E4-prototype/run-acceptance.sh <scratch dir>
set -u
top=$(pwd -P)
item="$top/.trackers/z-nile/issues/f0532"
home=${1:?scratch dir}
rm -rf "$home" && mkdir -p "$home/.cache" && cp -R "$top/z-nile/go" "$home/go" || exit 1
(cd "$home" && patch -s -p1 -d go < "$item/experiments/E4-prototype/prototype.diff") || exit 1
cd "$home" || exit 1
A="$item/acceptance"
ZN_ROOT=$PWD
eval "$(awk '/^digest\(\)/{print; next} /^(same|gotest)\(\)/{on=1} on{print} on&&/^}/{on=0} /^L[0-9]=/{print}' "$item/check.sh")"
rc=0
gotest "$L1" leadtime_test.go internal/leadtime || rc=1
gotest "$L2" dispatch_times_test.go internal/cmd/dispatch || rc=1
gotest "$L3" metrics_leadtime_test.go internal/cmd/metrics || rc=1
gotest "$L4" rulings_test.go internal/cmd/rulings || rc=1
gotest "$L5" hygiene_test.go internal/leadtime || rc=1
echo "rc=$rc"
exit "$rc"
