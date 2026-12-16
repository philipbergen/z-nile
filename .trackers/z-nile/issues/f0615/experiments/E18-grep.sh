#!/bin/bash
# E18 (f0615 design-review-002 F3): which of f0615's Touched paths do c0524's acceptance specs, c0633's and f0618's
# checks name? Read-only. Usage: E18-grep.sh <checkout>
cd "$1" || exit 2
doc=.trackers/z-nile/issues/f0615/f0615.md
files=(.trackers/z-nile/issues/active/c0524/acceptance/*.spec.luau .trackers/z-nile/issues/c0633/check.sh .trackers/z-nile/issues/c0633/acceptance/* .trackers/z-nile/issues/f0618/check.sh .trackers/z-nile/issues/f0618/acceptance/*)
awk '/^### Touched modules/{f=1;next} /^### /{f=0} f && /^- `/' "$doc" | sed 's/^- `\([^`]*\)`.*/\1/' |
while read -r p; do
  [ -z "$p" ] && continue
  short=${p#z-nile/}
  echo "$(grep -nF -e "$p" -e "$short" "${files[@]}" 2>/dev/null | wc -l | tr -d ' ') $p"
  grep -nF -e "$p" -e "$short" "${files[@]}" 2>/dev/null | head -8 | cut -c1-220 | sed 's/^/    /'
done
