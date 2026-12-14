#!/usr/bin/env bash
# Runs list.test.mjs on today's f0578 page (base), on the prototype, and on each wrong build of the prototype; prints which ACs fail.
set -uo pipefail
S=/private/tmp/claude-501/s/657908912521/scratchpad/f0588
run() { # dir label
  local out
  out=$(ZN_APP_DIR="$1" node --test "$S/acc/list.test.mjs" 2>&1 | grep -E "^not ok" | sed -E 's/^not ok ([0-9]+) - (AC[0-9]+).*/\2/' | tr '\n' ' ')
  printf '%-34s fails: %s\n' "$2" "${out:-none}"
}
run "$S/base/z-nile/app" "today (f0578 base)"
run "$S/proto/z-nile/app" "prototype"
mut() { # label perl-expression
  local d="$S/mut/$1"
  rm -rf "$d"; mkdir -p "$d"; cp "$S/proto/z-nile/app/index.html" "$d/"
  perl -0pe "$2" "$S/proto/z-nile/app/live.js" > "$d/live.js"
  if cmp -s "$d/live.js" "$S/proto/z-nile/app/live.js"; then echo "$1: the mutation did not apply"; return; fi
  run "$d" "$1"
}
mut theme-grouping 's/const pick = \(u && at\.find\(p => p\.t\.id === u\.tributary\)\) \|\| at\[0\]/const pick = at[0]/'
mut coming-on-top 's/return head \+ err \+ themeLine \+ apNote \+ scopeLine \+ thNote \+ unknown \+ ages \+/return head + "<section><h2 id=\\"th-coming\\">What is coming<\/h2><\/section>" + err + themeLine + apNote + scopeLine + unknown + ages +/'
mut wrong-order 's/const byImportance = \(p, q\) => .*?;\n/const byImportance = (p, q) => idCmp(p.id, q.id);\n/'
mut missing-lines 's/return .<span class="ap-g" aria-hidden="true">. \+ marks\.map/return \x27<span class="ap-g" aria-hidden="true">\x27 + [].map/'
mut way-above-break 's/r\.below = r\.kind === "way" \|\| r\.tickets\.some\(k => onWay\.has\(k\)\);/r.below = r.kind === "way";/'
mut row-without-holder 's/ \+ fact\("holder", "holder", holder\)//'
mut contrast 's/\{ sel: ".ap-row.below .ap-fl", prop: "color", color: "--text-2"/{ sel: ".ap-row.below .ap-fl", prop: "color", color: "--line-ui"/'
mut opacity-dim 's/(\{ sel: ".ap-row.below", prop: "color", color: "--text", bg: "--surface-2", kind: "text", paint: true, css: ")/$1opacity:.6/'
mut no-dotted-break 's/border-top-style:dotted/border-top-style:solid/'
mut measured 's/function gutter\(marks, lanesN\) \{/function gutter(marks, lanesN) { void (typeof document !== "undefined" \&\& document.body \&\& document.body.getBoundingClientRect);/'
mut walk-rewrites-list 's/if \(!st\.route \|\| !st\.route\.id\) \{\n        const v0/if (false) {\n        const v0/'
mut sections-in-theme-order 's/      full\.sort\(\(p, q\) => \{/      if (0) full.sort((p, q) => {/'
mut raft-counts-own-members 's/for \(const t of above\(ids\)\) if \(!own\.has\(t\) && isOpenTicket\(t\)\) n\+\+;/for (const t of above(ids)) if (isOpenTicket(t)) n++;/'
mut claimed-on-its-way 's/\(x\.phase === "flight" \|\| x\.phase === "owner"\)/(x.phase === "flight" || x.phase === "owner" || x.phase === "claimed")/'
mut done-counted 's/const isOpenTicket = id => \{ const u = by\.get\(id\); return !!u && u\.kind === "ticket" && OPEN_STATE\[u\.state\] === true; \};/const isOpenTicket = id => { const u = by.get(id); return !!u \&\& u.kind === "ticket"; };/'
mut themes-unknown-silent 's/const thNote = a\.themes && a\.themes\.state !== "ok" \?/const thNote = false ?/'
