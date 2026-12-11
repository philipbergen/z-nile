#!/usr/bin/env bash
# E3: runs every node test that reads z-nile/app (the tooling ones, f0483's setup-ui, and the sequestered UI tests of f0482,
# f0562, f0563, f0566, f0446 and f0432) against a home folder (z-nile/, or a scratch copy holding app/ and tests/) and prints one
# line per case: the node scripts' FAIL lines, and each node --test case with its first error. Run on the real home and on a
# prototype copy and diff the two outputs. Usage: bash E3-cross-tickets.sh <home with app/ and tests/> <repository root>.
# Writes nothing: every test reads the app folder and the sequestered files only.
set -u
home=$1 root=$2
app=$home/app
for f in "$home/tests/tooling/app-live.node.js" "$home/tests/tooling/app-links.node.js" "$home/tests/tooling/app-md.node.js" "$home/tests/acceptance/f0483/setup-ui.node.js"; do
  out=$(cd "$home" && node "$f" "$app" 2>&1); code=$?
  n=$(printf '%s\n' "$out" | grep -c '^FAIL' || true)
  echo "EXIT $code $(basename "$f") fails=$n"
  printf '%s\n' "$out" | grep '^FAIL' | sed "s|^|  $(basename "$f") |" | cut -c1-200
done
for t in f0482/acceptance/app-owner-ui.test.mjs f0562/acceptance/app-explainer-staged.test.mjs f0563/acceptance/app-ideas-workspace.test.mjs f0566/acceptance/app-workers-queue-claims.test.mjs f0446/acceptance/stats-explorer-ui.test.mjs f0432/acceptance/talk-ui.test.mjs; do
  out=$(cd "$home" && ZN_APP_DIR="$app" ZN_HOME="$home" node --test --test-reporter=tap "$root/.trackers/z-nile/issues/$t" 2>&1)
  printf '%s\n' "$out" | awk -v f="$(basename "$t")" '/^ *(not )?ok [0-9]+ - /{sub(/^ */,""); print f " " substr($0,1,150); want=($1=="not")} want==2{sub(/^ */,""); print "    " f " error: " substr($0,1,220); want=0; next} want==1 && /^ *error:/{sub(/^ */,""); if ($0 ~ /\|-?$/) {want=2} else {print "    " f " " substr($0,1,220); want=0}}'
done
