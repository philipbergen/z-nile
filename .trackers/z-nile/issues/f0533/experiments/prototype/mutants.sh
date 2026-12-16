#!/usr/bin/env bash
# f0533 E12: one mutant per rule family against the prototype; each must turn a named acceptance test red. Only the pure rules
# and the prototype adapter's reading are mutated: no mutant touches tool resolution, the check-run refusal or any process or
# signal code (zz-test, tests-never-fire-real-kills), and every run starts only the fixture's fakes.
# Usage, from the checkout's top: ./zn run --time 900 -- bash .trackers/z-nile/issues/f0533/experiments/prototype/mutants.sh (ONLY=<regex> runs the mutants whose names match)
set -uo pipefail
H="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
fails=0
m() { # name, file, perl substitution, test pattern
  local out rc
  [[ -n ${ONLY:-} && ! $1 =~ $ONLY ]] && return
  out=$(MUT_FILE="$2" MUT_EXPR="$3" bash "$H/accept.sh" -run "$4" 2>&1); rc=$?
  if grep -q "mutant did not apply" <<<"$out"; then echo "M $1: DID NOT APPLY"; fails=1; return; fi
  if [[ $rc -ne 0 ]] && grep -q -- "--- FAIL" <<<"$out"; then
    echo "M $1: killed by $(grep -- '--- FAIL' <<<"$out" | sed 's/--- FAIL: //; s/ (.*//' | tr '\n' ' ')"
  else
    echo "M $1: SURVIVED (rc $rc)"; fails=1
  fi
}
m window-start-exclusive internal/dream/dream.go 's/!t\.Before\(w\.From\)/t.After(w.From)/' 'Window'
m lessons-items-not-deliveries internal/dream/lessons.go 's/if v, ok := delivery\[d\]; ok \{/if v, ok := delivery[d]; ok \&\& false {/' 'Raft'
m taste-sources-not-owners internal/dream/taste.go 's/owners\[c\.Owner\] = true/owners[c.Source] = true/' 'TasteFromRulingChanges'
m audit-no-extension-rule internal/dream/audit.go 's/if !strings\.HasSuffix\(t, "\/"\) && !strings\.Contains\(strings\.TrimPrefix\(last, "\."\), "\."\) \{/if false {/' 'NamesWithoutAnExtension'
m audit-no-tool-file-rule internal/dream/audit.go 's/kind = "may"/kind = "path"/' 'NamesWithoutAnExtension'
m scan-allows-tilde internal/dream/model.go 's/strings\.HasPrefix\(t, "~"\) \|\|/false ||/' 'ReadOutside'
m seed-never-found internal/dream/model.go 's/found = true\n/found = false\n/' 'ContradictionPairs'
m eval-expect-unfiltered internal/cmd/dream/eval.go 's/if diffNames\[b\] \{/if true {/' 'EvalCaseFromVerdictChange'
m eval-id-not-lowercase internal/cmd/dream/eval.go 's/strings\.ToLower\(raft\), kn/raft, kn/' 'EvalCaseFromVerdictChange'
m landing-newest-not-oldest internal/cmd/dream/dream.go 's/if newest < 0 \|\| order\[a\.sha\] < newest \{\n(\t+)res\[id\] = landing\{sha: a\.sha, at: a\.at\}\n(\t+)found = true/if !found \&\& (newest < 0 || order[a.sha] < newest) {\n$1res[id] = landing{sha: a.sha, at: a.at}\n$2found = true/' 'LessonCandidateByCitedLesson|EvalCaseFromDefect'
m landing-ignores-the-map internal/cmd/dream/dream.go 's/if guardutil\.Resets\(c\.ids, c\.read, id\)/if false/' 'EvalCaseNotReady'
m landing-renamed-done-not-cut internal/cmd/dream/dream.go 's/if newest >= 0 && by\.done\[id\] \{/if false {/' 'EvalCaseNotReady'
m schedule-any-plist-is-ours internal/cmd/dream/schedule.go 's/return strings\.Contains\(text, "<key>Label<\/key><string>"/return true || strings.Contains(text, "<key>Label<\/key><string>"/' 'ScheduleLeavesAForeignJob'
exit $fails
