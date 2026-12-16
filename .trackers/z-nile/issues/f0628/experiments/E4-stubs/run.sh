#!/usr/bin/env bash
# E4 (f0628 prep): do AC7's interfaces probe and AC1's calibrate probe compile against the design's signatures, and do the
# acceptance files compile? Overlays f0529's E8 stubs (its Runner given f0628's Keep field), this folder's stub of
# f0628's additions and the probes into z-nile/go and compiles the test binaries; writes only mktemp -d.
#   ./zn run --time 300 -- bash .trackers/z-nile/issues/f0628/experiments/E4-stubs/run.sh
set -eu
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
top="$(git -C "$here" rev-parse --show-toplevel)"
R="$top/z-nile/go"
A="$here/../../acceptance"
S8="$top/.trackers/z-nile/issues/f0529/experiments/E8-stubs"
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
export GOTMPDIR="$w" TMPDIR="$w" GOFLAGS=-mod=mod
sed 's|^\tStderr    io.Writer$|\tStderr    io.Writer\n\tKeep      func(TrialOutput)|' "$S8/eval_stub.go" > "$w/eval_stub.go"
grep -q 'Keep      func(TrialOutput)' "$w/eval_stub.go"
extract() { awk -v name="$2" '$0 ~ "^const "name" = `"{on=1; sub("^const "name" = `", ""); print; next} on && /^`$/{exit} on{print}' "$1" | sed 's/` + "`" + `/`/g'; }
extract "$A/ac7_interfaces_test.go" interfacesProbe > "$w/iprobe_test.go"
extract "$A/helpers_test.go" calibrateProbe > "$w/cprobe_test.go"
# drift: every func line of the design's public interfaces has a stub of the same text
norm() { sed -E 's|//.*$||; s/[[:space:]]+/ /g; s/ $//'; }
awk '/^### Public interfaces/,/^### The split/' "$here/../../f0628.md" | grep -E '^func ' | norm | sort -u > "$w/design.txt"
grep -E '^func ' "$here/f0628_stub.go" | sed -E 's/[[:space:]]*\{.*$//' | norm | sort -u > "$w/stub.txt"
missing="$(comm -23 "$w/design.txt" "$w/stub.txt")"
if [ -n "$missing" ]; then echo "E4 drift: design func lines with no stub of the same text:"; echo "$missing"; exit 1; fi
echo "E4 drift: $(wc -l < "$w/design.txt" | tr -d ' ') design func lines, each stubbed"
printf '{"Replace":{"%s/internal/eval/stub.go":"%s/eval_stub.go","%s/internal/eval/f0628_stub.go":"%s/f0628_stub.go","%s/internal/cmd/eval/stub.go":"%s/cmd_stub.go","%s/internal/cmd/guardutil/zz_stub.go":"%s/gu_stub.go","%s/internal/modelstep/zz_stub.go":"%s/ms_stub.go","%s/internal/eval/zz_probe_test.go":"%s/iprobe_test.go","%s/internal/cmd/eval/zz_probe_test.go":"%s/cprobe_test.go"}}' \
  "$R" "$w" "$R" "$here" "$R" "$S8" "$R" "$S8" "$R" "$S8" "$R" "$w" "$R" "$w" > "$w/ov.json"
cd "$R"
go test -vet=off -c -o "$w/i.test" -overlay "$w/ov.json" ./internal/eval || exit 1; echo "E4 interfaces probe compiles"
go test -vet=off -c -o "$w/c.test" -overlay "$w/ov.json" ./internal/cmd/eval || exit 1; echo "E4 calibrate probe compiles"
for f in "$A"/ac*_test.go; do go vet "$f" "$A/helpers_test.go" || exit 1; done; echo "E4 acceptance files vet clean, each with helpers_test.go alone as check.sh runs it"
test -z "$(gofmt -l "$A")" && echo "E4 acceptance files gofmt clean"
