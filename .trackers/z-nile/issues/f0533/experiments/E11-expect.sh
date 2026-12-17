#!/usr/bin/env bash
# f0533 E11: the eval-case derivations of the Design, run read-only on origin/main over E4's week: per defect with fixes:,
# X's landing (the oldest first-parent commit adding **/done/X/X.md), the paths both landings changed outside tracker folders,
# and those whose base name the defect's document names; per raft with a changes round answered by approve, head, base and the
# base names of the high and medium findings' Where: paths that the replayed change touched. The head is the commit round k's
# Inputs: line names first (review 002 F2), and the line says when no ref holds it.
# Usage, from the checkout's top: ./zn run --time 300 -- bash .trackers/z-nile/issues/f0533/experiments/E11-expect.sh
set -uo pipefail
R=origin/main
landing() { git log $R --first-parent --no-renames --diff-filter=A --format=%H -- ":(glob)**/done/$1/$1.md" | tail -1; }
changed() { git diff --name-only "$1^1" "$1" | grep -vE '(^|/)\.trackers?/' ; }
echo "== defects"
for d in d0537 d0573 d0583 d0586 d0603 d0605; do
  doc=$(git ls-tree -r --name-only $R -- .trackers | grep -E "/done/$d/$d\.md$" | head -1)
  x=$(git show "$R:$doc" | sed -n 's/^fixes: *\[\(.*\)\]/\1/p' | tr -d ' ')
  if [[ -z $x ]]; then echo "$d: not ready: no fixes:"; continue; fi
  lx=$(landing "$x"); ld=$(landing "$d")
  both=$(comm -12 <(changed "$lx" | sort) <(changed "$ld" | sort))
  named=""; for p in $both; do b=${p##*/}; git show "$R:$doc" | grep -qF "$b" && named="$named $b"; done
  if [[ $(echo $named | wc -w) -gt 3 ]]; then
    prob=$(git show "$R:$doc" | awk '/^## Problem/{on=1;next} /^## /{on=0} on')
    keep=""; for b in $named; do grep -qF "$b" <<<"$prob" && keep="$keep $b"; done
    named=$keep
    [[ $(echo $named | wc -w) -gt 3 ]] && named=" (not ready: $(echo $named | wc -w | tr -d ' ') names)"
  fi
  echo "$d fixes $x: landing ${lx:0:9} ($(git log -1 --format=%cs $lx)); both: $(echo $both | wc -w | tr -d ' '); expect:${named:- (none: not ready)}"
done
echo "== verdict changes"
for r in R0203 R0250 R0259 R0269 R0272 R0273 R0277 R0278 R0279; do
  dir=$(git ls-tree -d -r --name-only $R -- .trackers | grep -E "/rafts/done/$r$" | head -1)
  files=$(git ls-tree --name-only $R -- "$dir/" | grep -E 'final-review-[0-9]{3}\.md$' | sort)
  prev=""; k=""
  for f in $files; do
    v=$(git show "$R:$f" | sed -n 's/^Verdict: *\([a-z]*\).*/\1/p' | tail -1)
    if [[ $v == approve && -n $prev ]]; then k=$prev; fi
    [[ $v == changes ]] && prev=$f || prev=""
  done
  if [[ -z $k ]]; then echo "$r: no changes round answered by approve"; continue; fi
  add=$(git log $R --no-renames --diff-filter=A --format=%H -- ":(glob)**/$r/$(basename $k)" | tail -1)
  # the head: the first word of 7 to 40 hex characters holding a digit on round k's Inputs: line (what the round reviewed)
  tok=$(git show "$R:$k" | grep -m1 '^Inputs:' | grep -oE '(^|[^0-9A-Za-z_])[0-9a-f]{7,40}($|[^0-9A-Za-z_])' | grep -oE '[0-9a-f]{7,40}' | grep -m1 '[0-9]')
  [[ -z $tok ]] && { echo "$r $(basename $k): not ready: round names no commit"; continue; }
  head=$(git rev-parse --verify --quiet "$tok^{commit}") || { echo "$r $(basename $k): not ready: $tok is not in this repository"; continue; }
  land=$(landing "$r")
  keep=""; [[ -z $(git for-each-ref --count=1 --contains "$head" --format='%(refname)') ]] && keep=" (no ref holds it: keep line)"
  base=$(git merge-base "$head" "$land^1")
  diffb=$(git diff --name-only "$base" "$head" | grep -vE '(^|/)\.trackers?/' | sed 's#.*/##' | sort -u)
  exp=""
  for sev in high medium; do
    while IFS= read -r w; do
      [[ $(echo $exp | wc -w) -ge 3 ]] && break
      for tok in $(grep -oE '[A-Za-z0-9_./-]+\.[A-Za-z0-9]+' <<<"$w" | sed 's#.*/##'); do
        if grep -qx -- "$tok" <<<"$diffb"; then [[ " $exp " == *" $tok "* ]] || exp="$exp $tok"; break; fi
      done
    done < <(git show "$R:$k" | awk -v s="$sev" '$0 ~ "^### F[0-9]+ \\[" s "\\]" {on=1;next} /^### /{on=0} on && /^Where:/')
  done
  echo "$r $(basename $k): head ${head:0:9}$keep base ${base:0:9}; expect: ${exp:-(none: not ready)} [$(echo $exp | wc -w | tr -d ' ')]"
done
