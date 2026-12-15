#!/usr/bin/env bash
# E8 (f0529 prep): does AC7's probe compile against the documented signatures? Overlays these signature stubs and the
# probe (extracted from acceptance/ac7_interfaces_test.go) into z-nile/go and compiles the test binary; writes only mktemp -d.
#   ./zn run --time 200 -- bash .trackers/z-nile/issues/f0529/experiments/E8-stubs/run.sh
set -eu
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
top="$(git -C "$here" rev-parse --show-toplevel)"
R="$top/z-nile/go"
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
export GOTMPDIR="$w" TMPDIR="$w"
awk '/^const interfacesProbe = `/{on=1; sub(/^const interfacesProbe = `/, ""); print; next} on && /^`$/{exit} on{print}' \
  "$here/../../acceptance/ac7_interfaces_test.go" | sed 's/` + "`" + `/`/g' > "$w/probe_test.go"
printf '{"Replace":{"%s/internal/eval/stub.go":"%s/eval_stub.go","%s/internal/cmd/eval/stub.go":"%s/cmd_stub.go","%s/internal/cmd/guardutil/zz_stub.go":"%s/gu_stub.go","%s/internal/modelstep/zz_stub.go":"%s/ms_stub.go","%s/internal/eval/zz_probe_test.go":"%s/probe_test.go"}}' \
  "$R" "$here" "$R" "$here" "$R" "$here" "$R" "$here" "$R" "$w" > "$w/ov.json"
cd "$R" && go test -vet=off -c -o "$w/probe.test" -overlay "$w/ov.json" ./internal/eval && echo "E8 probe compiles against the documented signatures"
