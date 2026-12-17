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
# review 002 F3: one mutant per ScanCall rule, each killed by its own case
m scan-allows-dollar internal/dream/model.go 's/ContainsAny\(t, "\$/ContainsAny(t, "/' 'ReadOutside'
m scan-allows-backtick internal/dream/model.go 's/ContainsAny\(t, "\$`/ContainsAny(t, "\$/' 'ReadOutside'
m scan-allows-star internal/dream/model.go 's/`\*\?\[/`?[/' 'ReadOutside'
m scan-allows-question internal/dream/model.go 's/\*\?\["/*["/' 'ReadOutside'
m scan-allows-bracket internal/dream/model.go 's/\*\?\["/*?"/' 'ReadOutside'
m scan-allows-dotdot internal/dream/model.go 's/strings\.Contains\(t, "\.\."\) \|\|/false ||/' 'ReadOutside'
m scan-allows-cd internal/dream/model.go 's/ \|\| t == "cd"//' 'ReadOutside'
m scan-allows-absolute-outside internal/dream/model.go 's/if !ok \{\n(\t+)return false\n(\t+)\}\n(\t+)inside = true/if !ok \&\& false {\n$1return false\n$2}\n$3inside = true/' 'ReadOutside'
m scan-allows-relative-outside internal/dream/model.go 's/if !strings\.HasPrefix\(t, "docs\/"\) && !strings\.HasPrefix\(t, "\.\/docs\/"\) \{/if false {/' 'ReadOutside'
m scan-needs-no-docs internal/dream/model.go 's/return inside\n/return inside || true\n/' 'ReadOutside'
m scan-drops-dot-docs internal/dream/model.go 's/ && !strings\.HasPrefix\(t, "\.\/docs\/"\)//' 'ReadOutside'
m scan-physical-spelling-only internal/cmd/dream/dream.go 's/\[\]string\{dir, pdir\}/[]string{pdir}/' 'ReadOutside'
# review 002 F1: the models reader's refusal
m models-refusal-ignored internal/cmd/dream/dream.go 's/if err != nil \{\n(\t+)return skip\("\.models\.toml at "/if false {\n$1return skip(".models.toml at "/' 'RefusedModels'
# review 002 F2: the head of a verdict change
m head-last-token internal/cmd/dream/eval.go 's/tok = m\[1\]\n(\t+)break/tok = m[1]/' 'EvalCaseFromVerdictChange'
m head-missing-not-refused internal/cmd/dream/eval.go 's/if code != 0 \|\| head == "" \{/if (code != 0 || head == "") \&\& false {/' 'EvalCaseHeadFromTheRound'
m keep-line-always internal/cmd/dream/eval.go 's/strings\.TrimSpace\(held\) == ""/(strings.TrimSpace(held) == "" || true)/' 'EvalCaseFromVerdictChange'
m keep-line-never internal/cmd/dream/eval.go 's/strings\.TrimSpace\(held\) == ""/(strings.TrimSpace(held) == "" \&\& false)/' 'EvalCaseHeadFromTheRound'
m raft-cut-ignored internal/cmd/dream/eval.go 's/if cutN != nil \{\n(\t+)c\.notReady/if cutN != nil \&\& false {\n$1c.notReady/' 'EvalCaseHeadFromTheRound'
# review 002 F6: an id renamed while not done lands at its later add
m landing-renamed-in-backlog-cut internal/cmd/dream/dream.go 's/if newest >= 0 && by\.done\[id\] \{/if newest >= 0 {/' 'RenamedInTheBacklog'
# review 002 F9: the orders
m lessons-new-not-first internal/dream/lessons.go 's/return out\[i\]\.New\n/return !out[i].New\n/' 'NewInTheWindowComesFirst'
m lessons-fewer-first internal/dream/lessons.go 's/return out\[i\]\.Items > out\[j\]\.Items/return out[i].Items < out[j].Items/' 'NewInTheWindowComesFirst'
m lessons-key-reversed internal/dream/lessons.go 's/return out\[i\]\.Key < out\[j\]\.Key/return out[i].Key > out[j].Key/' 'NewInTheWindowComesFirst'
m taste-oldest-first internal/dream/taste.go 's/return all\[i\]\.at\.After\(all\[j\]\.at\)/return all[i].at.Before(all[j].at)/' 'TasteFromRulingChanges'
m taste-text-reversed internal/dream/taste.go 's/return all\[i\]\.key < all\[j\]\.key/return all[i].key > all[j].key/' 'TasteFromRulingChanges'
# review 002 F10: the window's length
m window-25-hours internal/dream/dream.go 's/\* 24 \* time\.Hour\), To/* 25 * time.Hour), To/' 'Window'
# review 002 F8 and F11: the schedule's rules, in-package against the fake Runner
m cron-any-exit-1-is-empty internal/cmd/dream/schedule.go 's/case code == 1 && strings\.Contains\(strings\.ToLower\(errText\), "no crontab"\):/case code == 1:/' 'DocsNameDream'
m launchd-off-ignores-bootout internal/cmd/dream/schedule.go 's/if code != 0 \{\n(\t+)\/\/ a job that is not loaded/if false {\n$1\/\/ a job that is not loaded/' 'DocsNameDream'
m cron-any-failure-is-empty internal/cmd/dream/schedule.go 's/default:\n(\t+)return nil, "", fmt\.Errorf\("crontab -l failed \(%d\): %s", code, strings\.TrimSpace\(errText\)\)/default:\n$1out = ""/' 'DocsNameDream'
# review 003 F1: the scan by role
m role-path-outside internal/dream/model.go 's/if !in \{/if !in \&\& false {/' 'ReadOutside'
m role-path-unsafe internal/dream/model.go 's/case Path:\n(\t+)if unsafeWord\(v\) \{/case Path:\n$1if unsafeWord(v) \&\& false {/' 'ReadOutside'
m role-unsafe-tilde internal/dream/model.go 's/strings\.HasPrefix\(v, "~"\) \|\|/false ||/' 'ReadOutside'
m role-unsafe-dollar internal/dream/model.go 's/ContainsAny\(v, "\$`"\)/ContainsAny(v, "`")/' 'ReadOutside'
m role-unsafe-backtick internal/dream/model.go 's/ContainsAny\(v, "\$`"\)/ContainsAny(v, "\$")/' 'ReadOutside'
m role-unsafe-walk-up internal/dream/model.go 's/if seg == "\.\." \{/if seg == ".." \&\& false {/' 'ReadOutside'
m role-glob-absolute internal/dream/model.go 's/if unsafeWord\(v\) \|\| strings\.HasPrefix\(v, "\/"\) \{/if unsafeWord(v) {/' 'ReadOutside'
m role-unknown-tool internal/dream/model.go 's/roles, ok := table\[c\.Name\]\n(\t+)if !ok \{/roles, ok := table[c.Name]\n$1if !ok \&\& false {/' 'ReadOutside'
m role-unknown-key internal/dream/model.go 's/role, ok := roles\[k\]\n(\t+)if !ok \{/role, ok := roles[k]\n$1if !ok \&\& false {/' 'ReadOutside'
m role-command-unscanned internal/dream/model.go 's/case Command:\n(\t+)if !ScanTokens\(v, runDirs\) \{/case Command:\n$1if false {/' 'ReadOutside'
m role-pattern-as-path internal/dream/model.go 's/"pattern": Ignore, "path": Path/"pattern": Path, "path": Path/' 'ReadOutside'
# review 003 F2: a round's add, read as a landing is
m round-add-newest internal/cmd/dream/eval.go 's/a := adds\[len\(adds\)-1\]/a := adds[0]/' 'EvalCasesKeepToTheWindow'
m round-renamed-always-cut internal/cmd/dream/eval.go 's/if r\.treeAt\[c\.sha\]\[raft\+"\/"\+name\] \{/if true {/' 'EvalCaseHeadFromTheRound'
m round-add-before-the-compaction internal/cmd/dream/eval.go 's/"--is-ancestor", c\.sha, a\.sha\); code == 0 \{/"--is-ancestor", c.sha, a.sha); code == 0 || true {/' 'RenamedInTheBacklog'
# review 003 F3: the prep before the ruling
m guess-prep-after-ruling internal/cmd/dream/eval.go 's/time\.Unix\(ct, 0\)\.Before\(at\)/(time.Unix(ct, 0).Before(at) || true)/' 'EvalCaseFromGuessChange'
# review 003 F4: on after a failed bootout
m launchd-on-ignores-bootout internal/cmd/dream/schedule.go 's/if bootCode != 0 \{/if bootCode != 0 \&\& false {/' 'DocsNameDream'
exit $fails
