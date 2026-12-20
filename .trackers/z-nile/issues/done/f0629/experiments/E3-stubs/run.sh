#!/usr/bin/env bash
# E3 (f0629 prep): do AC6's interfaces probe and AC3's interrupt probe compile against the design's signatures, does every
# func line of the design's "Public interfaces" have a stub of the same text, and are the acceptance files vet- and
# gofmt-clean, each with helpers_test.go alone as check.sh runs it? Overlays f0529's E8 stubs (its Grader given B1's
# CostMargin field, its Runner f0628's Keep field), f0628's E4 stub, this folder's stubs of f0629's additions (eval, and
# modelstep's B4), copies of modelstep's modelstep.go and adapters.go given B3's FilesOnly fields, and the probes into
# z-nile/go and compiles the test binaries; writes only mktemp -d.
#   ./zn run --time 300 -- bash .trackers/z-nile/issues/f0629/experiments/E3-stubs/run.sh
set -eu
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
top="$(git -C "$here" rev-parse --show-toplevel)"
R="$top/z-nile/go"
A="$here/../../acceptance"
S8="$top/.trackers/z-nile/issues/f0529/experiments/E8-stubs"
S4="$top/.trackers/z-nile/issues/f0628/experiments/E4-stubs"
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
export GOTMPDIR="$w" TMPDIR="$w" GOFLAGS=-mod=mod
sed -e 's|^\tStderr    io.Writer$|\tStderr    io.Writer\n\tKeep      func(TrialOutput)|' \
    -e 's|^\tQuestions           \[\]Question$|\tQuestions           []Question\n\tCostMargin          *int|' "$S8/eval_stub.go" > "$w/eval_stub.go"
grep -q 'Keep      func(TrialOutput)' "$w/eval_stub.go"
grep -q 'CostMargin          \*int' "$w/eval_stub.go"
# B3: FilesOnly on DriveRequest, Request and Adapter (fields only; behaviour is the built code's)
sed -e 's|^\tAccept   func(prose string) bool // whether an ok answer is usable$|&\n\tFilesOnly bool|' "$R/internal/modelstep/modelstep.go" > "$w/modelstep.go"
sed -e 's|^type Request struct{ Prompt, Model, Effort, Cwd, Session string }$|type Request struct {\n\tPrompt, Model, Effort, Cwd, Session string\n\tFilesOnly bool\n}|' \
    -e 's|^\tCallCapped bool // no running token count: the step stops on max_calls$|&\n\tFilesOnly bool|' "$R/internal/modelstep/adapters.go" > "$w/adapters.go"
grep -q 'FilesOnly bool' "$w/modelstep.go" && test "$(grep -c 'FilesOnly bool' "$w/adapters.go")" = 2
extract() { awk -v name="$2" '$0 ~ "^const "name" = `"{on=1; sub("^const "name" = `", ""); print; next} on && /^`$/{exit} on{print}' "$1" | sed 's/` + "`" + `/`/g'; }
extract "$A/ac6_interfaces_test.go" interfacesProbe > "$w/iprobe_test.go"
extract "$A/ac3_confinement_test.go" interruptProbe > "$w/xprobe_test.go"
test -s "$w/iprobe_test.go" && test -s "$w/xprobe_test.go"
# drift: every func line of the design's public interfaces has a stub of the same text
norm() { sed -E 's|//.*$||; s/[[:space:]]+/ /g; s/ $//'; }
awk '/^### Public interfaces/,/^### The split/' "$here/../../f0629.md" | grep -E '^func ' | norm | sort -u > "$w/design.txt"
grep -hE '^func ' "$here/f0629_stub.go" "$here/ms_f0629_stub.go" | sed -E 's/[[:space:]]*\{.*$//' | norm | sort -u > "$w/stub.txt"
missing="$(comm -23 "$w/design.txt" "$w/stub.txt")"
if [ -n "$missing" ]; then echo "E3 drift: design func lines with no stub of the same text:"; echo "$missing"; exit 1; fi
echo "E3 drift: $(wc -l < "$w/design.txt" | tr -d ' ') design func lines, each stubbed"
printf '{"Replace":{"%s/internal/eval/stub.go":"%s/eval_stub.go","%s/internal/eval/f0628_stub.go":"%s/f0628_stub.go","%s/internal/eval/f0629_stub.go":"%s/f0629_stub.go","%s/internal/cmd/eval/stub.go":"%s/cmd_stub.go","%s/internal/cmd/guardutil/zz_stub.go":"%s/gu_stub.go","%s/internal/modelstep/zz_stub.go":"%s/ms_stub.go","%s/internal/modelstep/zz_f0629_stub.go":"%s/ms_f0629_stub.go","%s/internal/modelstep/modelstep.go":"%s/modelstep.go","%s/internal/modelstep/adapters.go":"%s/adapters.go","%s/internal/eval/zz_probe_test.go":"%s/iprobe_test.go","%s/internal/cmd/eval/zz_probe_test.go":"%s/xprobe_test.go"}}' \
  "$R" "$w" "$R" "$S4" "$R" "$here" "$R" "$S8" "$R" "$S8" "$R" "$S8" "$R" "$here" "$R" "$w" "$R" "$w" "$R" "$w" "$R" "$w" > "$w/ov.json"
cd "$R"
go test -vet=off -c -o "$w/i.test" -overlay "$w/ov.json" ./internal/eval || exit 1; echo "E3 interfaces probe compiles"
go test -vet=off -c -o "$w/x.test" -overlay "$w/ov.json" ./internal/cmd/eval || exit 1; echo "E3 interrupt probe compiles"
for f in "$A"/ac*_test.go; do go vet "$f" "$A/helpers_test.go" || exit 1; done; echo "E3 acceptance files vet clean, each with helpers_test.go alone as check.sh runs it"
test -z "$(gofmt -l "$A")" && echo "E3 acceptance files gofmt clean"
