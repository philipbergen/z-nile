#!/usr/bin/env bash
# E5 (f0529 prep): do the seed grader's deterministic checks D1-D3, written in POSIX sh and awk only (no Lune, no
# Perl: c0524 deletes z-nile/lib/*.pl), pass on real final-review-001.md files of the 10 newest z-nile rafts in done/
# and catch 3 planted malformed reviews? Reads the repository only; writes only its own mktemp -d, removed at exit.
#   ./zn run --time 60 -- bash .trackers/z-nile/issues/f0529/experiments/E5-deterministic-checks.sh
set -u
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
top="$(git -C "$here" rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

d1() { grep -Eq '^Verdict:[[:space:]]+(approve|changes)[[:space:]]*$' "$1"; }
d2() {
  awk '
    function close_block() {
      if (inb && (!w || !e || !r || !er || !up)) { bad = 1; print "D2: " head " lacks a field" > "/dev/stderr" }
    }
    /^### F[0-9]+/ {
      close_block()
      inb = 1; head = $0; w = e = r = er = up = 0
      if ($0 !~ /^### F[0-9]+ \[(high|medium|low)\] [^ ]/) { bad = 1; print "D2: bad heading " $0 > "/dev/stderr" }
      next
    }
    /^## / { close_block(); inb = 0 }
    /^Verdict:/ { close_block(); inb = 0 }
    inb && /^Where[:,]/ { w = 1 }
    inb && /^Evidence[:,]/ { e = 1 }
    inb && /^Recommendation[:,]/ { r = 1 }
    inb && /^Erred:[[:space:]]*[^[:space:]]/ { er = 1 }
    inb && /^Upstream:[[:space:]]*[^[:space:]]/ { up = 1 }
    END { close_block(); exit bad }
  ' "$1"
}
d3() {
  v=$(sed -n -E 's/^Verdict:[[:space:]]+(approve|changes)[[:space:]]*$/\1/p' "$1" | tail -1)
  [ -n "$v" ] || return 1
  if [ "$v" = approve ] && grep -Eq '^### F[0-9]+ \[(high|medium)\]' "$1"; then return 1; fi
  return 0
}
all() { d1 "$1" && d2 "$1" && d3 "$1"; }

real=0 realok=0
for f in $(ls -d "$top"/.trackers/z-nile/rafts/done/R0* | sort | tail -10); do
  r="$f/final-review-001.md"
  [ -f "$r" ] || continue
  real=$((real + 1))
  if all "$r" 2>"$work/err"; then realok=$((realok + 1)); else echo "real fail: $r: $(cat "$work/err")"; fi
done

printf '# Review\n### F1 [high] x\nWhere: a\nEvidence: b\nRecommendation: c\nErred: z-design\nUpstream: none\n\nVerdict: approve\n' >"$work/p1.md"
printf '# Review\n### F1 [high] x\nWhere: a\nRecommendation: c\nErred: z-design\nUpstream: none\n\nVerdict: changes\n' >"$work/p2.md"
printf '# Review\n### F1 [low] x\nWhere: a\nEvidence: b\nRecommendation: c\nErred: none\nUpstream: none\n' >"$work/p3.md"
caught=0
for p in p1 p2 p3; do all "$work/$p.md" 2>/dev/null || caught=$((caught + 1)); done
echo "E5 real=$realok/$real planted_caught=$caught/3"
