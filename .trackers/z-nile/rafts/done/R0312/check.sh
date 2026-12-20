#!/usr/bin/env bash
# Exit criteria for R0312. SEQUESTERED: never edit during execution.
# Runs the raft's project gate, every member issue's check.sh, then raft-level end-to-end checks.
# ac.sh runs this from the raft's project home (pickman/, z-nile/); $ZN_ROOT is the repository root. The project's gate
# proves that project alone; a game pull request's merger runs `z-nile/check.sh --full`, which covers the others (c0120).
source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

check "RC0: project gate passes (affected)" "$ZN_ROOT/z-nile/check.sh" --project z-nile --affected
# every issue naming this raft, including emergent ones
for dir in $("$ZN_ROOT/zn" members R0312); do
  check "RC0: $(basename "$dir") acceptance checks pass" bash "$dir/check.sh"
done

check "RC0: acceptance specs will survive promotion into tests/" "$ZN_ROOT/zn" promote-check R0312

# The RC checks below hold on the finished stack only (all three layers built); on the raft's own branch they fail,
# since nothing is built there yet.
Z="$ZN_ROOT/z-nile"
MS="$Z/go/internal/modelstep"

# srcs <folder>: the non-test Go sources directly in one package folder, one per line.
srcs() { find "$1" -maxdepth 1 -name '*.go' ! -name '*_test.go' 2>/dev/null | sort; }
# structbody <type> <files...>: the field lines of `type <type> struct {` (top level or in a type group), up to its `}`.
structbody() {
  local t=$1; shift
  cat "$@" | awk -v t="$t" '$0 ~ "^(type )?[[:space:]]*"t"[[:space:]]+struct[[:space:]]*[{]" {f=1; next} f && /^[[:space:]]*[}]/ {exit} f'
}

rc1() {
  local f n body
  f=$(srcs "$MS"); [[ -n $f ]] || { echo "no Go source in $MS"; return 1; }
  n=$(cat $f | grep -cE '^(type )?[[:space:]]*ToolCall[[:space:]]+struct[[:space:]]*[{]')
  [[ $n == 1 ]] || { echo "type ToolCall struct is declared $n times in modelstep"; return 1; }
  n=$(cat $f | grep -cE '^func ToolCalls[(]')
  [[ $n == 1 ]] || { echo "func ToolCalls is declared $n times in modelstep"; return 1; }
  body=$(structbody ToolCall $f)
  grep -qE '^[[:space:]]*Input[[:space:]]+map\[string\]string' <<<"$body" || { echo "ToolCall has no field Input map[string]string:"; echo "$body"; return 1; }
  if grep -qE '^[[:space:]]*Inputs[[:space:]]' <<<"$body"; then echo "ToolCall has a field Inputs:"; echo "$body"; return 1; fi
}

# A probe test compiled into internal/modelstep through a go -overlay map (nothing is written in the package folder):
# for one claude-cli, one cursor-cli and one agy tool-call line (the shapes adapters.go reads today), ToolCalls gives
# as many calls as ToolInputs and at least one for every line, each with a name and its string inputs in Input; every
# runtime in ToolInputRuntimes has a line. A go test run that compiled no probe test exits 0, so the run is verbose and
# passes only when the probe test's own PASS line is in its output.
rc2() {
  local d g out rc=0
  mkdir -p "$Z/.cache"
  d=$(mktemp -d "$Z/.cache/r0312-rc2.XXXXXX") || return 1
  g=$(cd "$Z/go" && pwd -P) || { rm -rf "$d"; return 1; }
  cat >"$d/probe_test.go" <<'EOF'
package modelstep

import "testing"

func TestR0312RC2_ToolCallsReadsWhatToolInputsReads(t *testing.T) {
	lines := map[string]string{
		"claude-cli": `{"type":"assistant","message":{"content":[{"type":"text","text":"x"},{"type":"tool_use","id":"u1","name":"Read","input":{"file_path":"docs/a.md"}}]}}`,
		"cursor-cli": `{"type":"tool_call","subtype":"started","call_id":"c1","name":"read","input":{"path":"docs/a.md"}}`,
		"agy":        `{"event":"step_update","step_update":{"step_index":3,"step_type":"tool","state":"ACTIVE","tool_name":"view_file","tool_info":{"parameters":{"AbsolutePath":"docs/a.md"}}}}`,
		"grok-cli":   `{"type":"tool_call","toolCallId":"g1","title":"glob","kind":"list","status":"pending","toolName":"glob","rawInput":{"target_directory":"docs/a.md"},"content":[],"locations":[]}`,
	}
	for _, r := range ToolInputRuntimes {
		if _, ok := lines[r]; !ok {
			t.Errorf("ToolInputRuntimes holds %s, which this probe has no line for", r)
		}
	}
	for runtime, line := range lines {
		calls, ins := ToolCalls(line), ToolInputs(line)
		if len(calls) != len(ins) || len(calls) == 0 {
			t.Errorf("%s: ToolCalls gives %d calls, ToolInputs %d", runtime, len(calls), len(ins))
		}
		for _, call := range calls {
			if call.Name == "" || len(call.Input) == 0 {
				t.Errorf("%s: a call without a name or inputs: %+v", runtime, call)
			}
		}
	}
}
EOF
  printf '{"Replace":{"%s":"%s"}}\n' "$g/internal/modelstep/zz_r0312_rc2_test.go" "$d/probe_test.go" >"$d/overlay.json"
  out=$(source "$Z/lib/fence.sh" && cd "$g" && TMPDIR="$d" GOTELEMETRY=off pickman_signal_jail -- \
    go test -count=1 -vet=off -v -overlay "$d/overlay.json" -run '^TestR0312RC2_' ./internal/modelstep/ 2>&1) || rc=$?
  rm -rf "$d"
  echo "$out"
  [[ $rc == 0 ]] || return $rc
  grep -qF -- '--- PASS: TestR0312RC2_ToolCallsReadsWhatToolInputsReads' <<<"$out" ||
    { echo "the RC2 probe test did not run"; return 1; }
}

rc3() {
  local f
  f=$(srcs "$Z/go/internal/cmd/eval"); [[ -n $f ]] || { echo "no Go source in internal/cmd/eval"; return 1; }
  grep -qF '"calibrate"' $f || { echo "internal/cmd/eval names no \"calibrate\""; return 1; }
  grep -qF '"optimize"' $f || { echo "internal/cmd/eval names no \"optimize\""; return 1; }
}

rc4() {
  local rows n w
  rows=$(grep -E '^\| eval \|' "$Z/skills/zz-rules/SKILL.md")
  n=$(grep -c . <<<"$rows")
  [[ $n == 1 ]] || { echo "zz-rules has $n lines starting '| eval |'"; return 1; }
  for w in '`./zn eval <target> [--trials N] [--model <alias>]... [--holdout]' '`./zn eval calibrate <target>' '--ablate' \
    '--ab <ref-a> <ref-b>' '`./zn eval optimize <target> --max-cost <tokens> [--max-iters N]`' '`optimize_cost_margin`'; do
    grep -qF -- "$w" <<<"$rows" || { echo "the eval row lacks $w"; return 1; }
  done
}

rc5() {
  awk '/^\| who \|/{w=NR} /^\| dream \|/{d++; l=NR} END{exit !(w && d==1 && w<l)}' "$Z/skills/zz-rules/SKILL.md" ||
    { echo "zz-rules has no single | dream | row after the | who | row"; return 1; }
  [[ $(grep -cxF '| nightly dream: `./zn dream`, `./zn dream schedule` | f0533 | exists |' "$Z/README.md") == 1 ]] ||
    { echo "the README has no single nightly dream Roadmap row"; return 1; }
}

rc6() {
  awk '/^## Layout/{f=1; next} /^## /{f=0} f' "$Z/skills/zz-arch/SKILL.md" | grep -F '`z-nile/evals/<target>/`' |
    grep -F '`z-nile/evals/<target>.calibration.md`' | grep -qF '`optimize_cost_margin`' ||
    { echo "no zz-arch Layout row names z-nile/evals/<target>/, its calibration record and optimize_cost_margin"; return 1; }
}

rc7() {
  local d p bad n=0
  for d in $("$ZN_ROOT/zn" members R0312); do
    n=$((n + 1))
    bad=$(find "$d" "$Z/tests/acceptance/$(basename "$d")" -name '*.luau' 2>/dev/null)
    [[ -z $bad ]] || { echo "Luau in a member's acceptance: $bad"; return 1; }
  done
  [[ $n == 3 ]] || { echo "zn members R0312 named $n member folders, not 3"; return 1; }
  for p in "$Z/go/internal/eval" "$Z/go/internal/cmd/eval" "$Z/go/internal/dream" "$Z/go/internal/cmd/dream"; do
    [[ -d $p ]] || { echo "no package folder $p"; return 1; }
  done
  bad=$(find "$Z/go/internal/eval" "$Z/go/internal/cmd/eval" "$Z/go/internal/dream" "$Z/go/internal/cmd/dream" -name '*.luau')
  [[ -z $bad ]] || { echo "Luau in a Go package: $bad"; return 1; }
}

rc8() {
  local f t
  f=$(srcs "$MS"); [[ -n $f ]] || { echo "no Go source in $MS"; return 1; }
  for t in Adapter DriveRequest Request; do
    structbody "$t" $f | grep -qE '^[[:space:]]*FilesOnly[[:space:]]+bool' || { echo "modelstep's $t has no FilesOnly bool"; return 1; }
  done
}

rc9() {
  local f
  f=$(srcs "$Z/go/cmd/zn"); [[ -n $f ]] || { echo "no Go source in cmd/zn"; return 1; }
  grep -qF '"dream"' $f || { echo "cmd/zn registers no dream"; return 1; }
  if grep -qE '"(calibrate|optimize)"' $f; then echo "cmd/zn names calibrate or optimize as a command"; return 1; fi
}

# The audit is driven without f0629's tool limit (f0533 G28): no non-test source of the dream packages names FilesOnly.
rc10() {
  local f p
  for p in "$Z/go/internal/dream" "$Z/go/internal/cmd/dream"; do
    [[ -n $(srcs "$p") ]] || { echo "no Go source in $p"; return 1; }
  done
  f=$(srcs "$Z/go/internal/dream"; srcs "$Z/go/internal/cmd/dream")
  if grep -n 'FilesOnly' $f; then echo "a dream source names FilesOnly"; return 1; fi
  return 0
}

# f0629's four optimize-only flags outside optimize are usage errors (f0629 G23), pinned by a named in-package test.
# A -run that matches nothing passes, so the name is listed first, as f0533's AC9 does.
rc11() {
  local d g listed rc=0 name=TestRuleO1_OptimizeFlagsOutsideOptimize
  mkdir -p "$Z/.cache"
  d=$(mktemp -d "$Z/.cache/r0312-rc11.XXXXXX") || return 1
  g=$(cd "$Z/go" && pwd -P) || { rm -rf "$d"; return 1; }
  listed=$(source "$Z/lib/fence.sh" && cd "$g" && TMPDIR="$d" GOTELEMETRY=off pickman_signal_jail -- \
    go test -count=1 -vet=off -list '.*' ./internal/cmd/eval/) || rc=$?
  if [[ $rc == 0 ]] && ! grep -qx "$name" <<<"$listed"; then echo "go test -list does not name $name"; rc=1; fi
  if [[ $rc == 0 ]]; then
    (source "$Z/lib/fence.sh" && cd "$g" && TMPDIR="$d" GOTELEMETRY=off pickman_signal_jail -- \
      go test -count=1 -run "^$name\$" ./internal/cmd/eval/) || rc=$?
  fi
  rm -rf "$d"
  return $rc
}

check "RC1: modelstep declares ToolCall and ToolCalls once each, and ToolCall has the field Input and no field Inputs" rc1
check "RC2: the one ToolCalls reads claude-cli, cursor-cli and agy tool calls, at least one and as many as ToolInputs reads, each with a name and Input, for every runtime in ToolInputRuntimes" rc2
check "RC3: internal/cmd/eval names both mode words, calibrate and optimize" rc3
check "RC4: zz-rules has exactly one | eval | row, holding f0529's, f0628's and f0629's strings" rc4
check "RC5: zz-rules has one | dream | row after the | who | row, and the README one nightly dream Roadmap row" rc5
check "RC6: one zz-arch Layout row names z-nile/evals/<target>/, z-nile/evals/<target>.calibration.md and optimize_cost_margin" rc6
check "RC7: no Luau in the three members' acceptance (sequestered or promoted) or in the four eval and dream package folders, which exist" rc7
check "RC8: modelstep's Adapter, DriveRequest and Request each have FilesOnly bool" rc8
check "RC9: cmd/zn registers dream and no calibrate or optimize command" rc9
check "RC10: no non-test source of internal/dream or internal/cmd/dream names FilesOnly" rc10
check "RC11: internal/cmd/eval has TestRuleO1_OptimizeFlagsOutsideOptimize, and it passes" rc11

finish
