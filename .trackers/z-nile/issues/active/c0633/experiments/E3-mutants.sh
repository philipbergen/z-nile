#!/usr/bin/env bash
# E3: each mutant of c0633's mask, applied to <z-nile/go of a tree holding c0633's change> with acceptance/mask_test.go
# copied beside it as internal/porttest/c0633_mask_test.go; prints killed or SURVIVED per mutant and restores the file.
# Run it bounded: ./zn run --time 600 -- bash E3-mutants.sh <dir of z-nile/go>
cd "$1" || exit 2
F=internal/porttest/port_golden_test.go
O=$(mktemp)
cp "$F" "$O"
trap 'cp "$O" "$F"; rm -f "$O"' EXIT
mut() { # <id> <perl substitution>
  cp "$O" "$F"
  perl -0pi -e "$2" "$F"
  if cmp -s "$F" "$O"; then echo "$1: NOT APPLIED"; return; fi
  if go test -count=1 -run '^TestC0633(Masks|Sentence|Change|Missing|Span|Other|Only|Golden)' ./internal/porttest >/dev/null 2>&1; then
    echo "$1: SURVIVED"
  else
    echo "$1: killed"
  fi
}
mut M1-drop-new 's/"dispatch\/new": true,//'
mut M2-no-line-rule 's/if strings.Contains\(span, "\\n"\) \{/if false \&\& strings.Contains(span, "\\n") {/'
mut M3-no-musts 's/for _, must := range portQuestionsMust \{/for _, must := range portQuestionsMust[:0] {/'
mut M4-at-least-once 's/n != 1 \{/n < 1 {/'
mut M5-every-case 's/if !portQuestionsCases\[name\] \{/if false \&\& !portQuestionsCases[name] {/'
mut M6-no-call 's/\t\t\tif got, err = portQuestions\(c.name, got\); err != nil \{\n\t\t\t\tt.Fatal\(err\)\n\t\t\t\}\n//'
mut M7-wider-from-line 's/return got\[:from\] \+ portQuestionsMask/from = strings.LastIndex(got[:from], "\\n") + 1\n\treturn got[:from] + portQuestionsMask/'
mut M8-drop-recommendation 's/"2 to 3 concrete alternatives", "recommendation", /"2 to 3 concrete alternatives", /'
mut M9-drop-stop 's/, ", and stop."\}/}/'
mut M10-wider-to-line-end 's/return got\[:from\] \+ portQuestionsMask \+ got\[to:\]/e := strings.Index(got[to:], "\\n") + to\n\treturn got[:from] + portQuestionsMask + got[e:]/'
