#!/usr/bin/env bash
# f0533 E14: which commit did a final-review changes round review? For each of E4's nine rafts, round k (the last changes round
# answered by approve), the commit that added it and whether that commit also added a later round, the first 7-40 hex token of
# round k's Inputs: line that resolves to a commit, trace.md's Commit: in the commit that added round k, whether the two agree,
# and how many refs hold each (a commit no ref holds is lost at the next gc).
# Usage, from the checkout's top: ./zn run --time 300 -- bash .trackers/z-nile/issues/f0533/experiments/E14-head.sh
set -uo pipefail
R=origin/main
held() { git for-each-ref --contains "$1" --format='%(refname)' 2>/dev/null | wc -l | tr -d ' '; }
for r in R0203 R0250 R0259 R0269 R0272 R0273 R0277 R0278 R0279; do
  dir=$(git ls-tree -d -r --name-only $R -- .trackers | grep -E "/rafts/done/$r$" | head -1)
  files=$(git ls-tree --name-only $R -- "$dir/" | grep -E 'final-review-[0-9]{3}\.md$' | sort)
  prev=""; k=""
  for f in $files; do
    v=$(git show "$R:$f" | sed -n 's/^Verdict: *\([a-z]*\).*/\1/p' | tail -1)
    if [[ $v == approve && -n $prev ]]; then k=$prev; fi
    [[ $v == changes ]] && prev=$f || prev=""
  done
  add=$(git log $R --no-renames --diff-filter=A --format=%H -- ":(glob)**/$r/$(basename "$k")" | tail -1)
  later=$(git show --no-renames --diff-filter=A --name-only --format= "$add" | grep -E "/$r/final-review-[0-9]{3}\.md$" | sed 's#.*/##' | sort | awk -v k="$(basename "$k")" '$0 > k' | tr '\n' ' ')
  inputs=$(git show "$R:$k" | grep -m1 '^Inputs:')
  ih=""
  for t in $(grep -oE '\b[0-9a-f]{7,40}\b' <<<"$inputs"); do
    if git cat-file -e "$t^{commit}" 2>/dev/null; then ih=$(git rev-parse "$t^{commit}"); break; fi
  done
  tr=$(git ls-tree -r --name-only "$add" | grep -E "/$r/trace\.md$" | head -1)
  th=$(git show "$add:$tr" 2>/dev/null | sed -n 's/^Commit: *\([0-9a-f]\{40\}\).*/\1/p' | head -1)
  same=no; [[ -n $ih && $ih == "$th" ]] && same=yes
  echo "$r $(basename "$k"): added by ${add:0:9}, later rounds in it: ${later:-none}; Inputs head ${ih:0:9} (refs $( [[ -n $ih ]] && held "$ih" || echo -)); trace head ${th:0:9} (refs $( [[ -n $th ]] && held "$th" || echo -)); same: $same"
done
