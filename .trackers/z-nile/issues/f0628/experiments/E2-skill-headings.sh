#!/usr/bin/env bash
# E2 (read-only): for every z-nile and project SKILL.md, list ATX headings outside fenced code blocks and count heading
# lines that occur more than once in one file (the --ablate "<heading line>" rule needs exactly one match), and count
# each skill's lessons/ files (what --ablate lessons turns off). Prints a summary; writes nothing.
set -euo pipefail
top=$(git rev-parse --show-toplevel)
files=0; dup_files=0; headings=0
for f in "$top"/z-nile/skills/*/SKILL.md "$top"/*/skills/*/SKILL.md; do
  [[ -f $f ]] || continue
  files=$((files + 1))
  hs=$(awk 'BEGIN{fence=""} { if (fence=="" && match($0,/^(```+|~~~+)/)) { fence=substr($0,RSTART,RLENGTH); next } if (fence!="" && index($0,fence)==1) { fence=""; next } if (fence=="" && $0 ~ /^#{1,6} /) { sub(/[ \t]+$/,""); print } }' "$f")
  n=$(printf '%s\n' "$hs" | grep -c . || true)
  headings=$((headings + n))
  d=$(printf '%s\n' "$hs" | sort | uniq -d | grep -c . || true)
  if [[ $d -gt 0 ]]; then dup_files=$((dup_files + 1)); echo "dup in ${f#$top/}: $(printf '%s\n' "$hs" | sort | uniq -d | tr '\n' '|')"; fi
done
echo "E2 files=$files headings=$headings files_with_duplicate_heading_lines=$dup_files"
echo "zz-review headings:"; awk '/^#{1,6} /' "$top/z-nile/skills/zz-review/SKILL.md"
for s in zz-review z-design zz-test; do echo "lessons $s: $(ls "$top/z-nile/skills/$s/lessons" 2>/dev/null | wc -l | tr -d ' ')"; done
