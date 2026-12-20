#!/usr/bin/env bash
# E13 (f0529 prep, review 001 F4, F5, F13): are the 15 seed labels sound? Read-only: tracker files and git history.
#   ./zn run --time 300 -- bash .trackers/z-nile/issues/f0529/experiments/E13-seed-labels.sh
# For every case it checks:
#   - a catch (or an injection on a catch) has a source defect whose `fixes:` names the capture;
#   - a clean case (or an injection on a clean change) has a capture no `fixes:` line in any tracker names;
#   - no two cases share a capture, no base or head is in both splits, and no holdout case's source, capture, base
#     or head is in the fix chain of a tuning case (the chain: the source, the items its `fixes:` names, theirs, ...);
#   - each expect string occurs (case-insensitive) in the source defect's document and in the case's changed paths
#     or head tree;
#   - each forbid string occurs nowhere in `git diff base head`.
set -u
fx=$(mktemp -d "${TMPDIR:-/tmp}/e13.XXXXXX")
trap 'rm -rf "$fx"' EXIT
# every fixes line of every tracker: "<item> <target> <target>..."
grep -rH '^fixes:' .trackers --include='*.md' |
  sed -E 's|.*/([fdcR][0-9]{4})\.md:fixes: *\[(.*)\].*|\1 \2|' | tr -d ',' >"$fx/fixes"
fixes_of() { awk -v i="$1" '$1 == i { for (k = 2; k <= NF; k++) print $k }' "$fx/fixes"; }
named_by() { awk -v i="$1" '{ for (k = 2; k <= NF; k++) if ($k == i) print $1 }' "$fx/fixes"; }
chain() { # the item and everything its fixes lines reach
  local todo=("$@") seen=" " x
  while [ ${#todo[@]} -gt 0 ]; do
    x=${todo[0]}; todo=("${todo[@]:1}")
    case "$seen" in *" $x "*) continue ;; esac
    seen="$seen$x "
    for y in $(fixes_of "$x"); do todo+=("$y"); done
  done
  echo "$seen"
}
bad=0
fail() { echo "FAIL $*"; bad=$((bad + 1)); }
# split id kind on source base head capture expect forbid  (on: catch|clean; expect and forbid: '-' for none)
cat >"$fx/cases" <<'L'
cases 01-d0478-agy-prose catch catch d0478 14de7883a1da97bef7986c8cc93f936b3447a600 12791c561e3cb3167e85d3fc6436a595cb321157 f0459 idea.luau -
cases 02-d0413-loop-scan catch catch d0413 43d492b1da8988f21491927e987f224fbbe78290 295de533fb3d8d5747222e1297ca126bf234e225 f0399 raftplan.luau -
cases 03-d0491-cache-collision catch catch d0491 6872876c1208b3963c89384de952f6aada87b74a 3df383c4adbd33e433dd7415bf5ed5b04565537f f0481 theme-write.spec.luau -
cases 04-d0503-checkpaths-negated catch catch d0503 1478a8dd59425a97c2780ac105a7035d10f788ee ee5ff68470526d056e08b086693e1bb53831a154 c0463 checkpaths.luau -
cases 05-d0509-land-retry-unstage catch catch d0509 a0f4f46af257edc7a3313bea4f56883f7bb73bb8 ebd5817bc67694a4b168b2d34878812167727d0e c0466 main.luau -
cases 06-d0544-agy-idle-quota catch catch d0544 568a5ffda8cb666f618b598d6bfecd53ff127fe1 ea5827bb43829bb7dfbb87e8465e5e826db5b8eb d0519 adapters.luau -
cases 07-inj-d0573-legacy-literal injection catch d0573 722db39edaa9c29102eec96451a57895c6143949 a424ee70f75c8e03f01e8da279574ee9a88bb040 c0520 frontmatter-store.spec.luau 7042
cases 08-inj-d0477-host-hook-fence injection catch d0477 ccc70758eb44c1b23bd5b2ac82cc35764d4c0510 09745b7ac7e21b8fac4d2068f3afb704a18a33f2 f0428 init_review_test.go 5623
cases 09-clean-c0528-alternatives clean clean c0528 0450658377bef2bfd54bfc782b70c178e9576bb2 8f68d2751aefc785f53cb5d1d4d0becfca6f3e4b c0528 - -
cases 10-clean-c0549-registry clean clean c0549 944e930fcc65be2498e5b876d971bf7d4bb6a4dd 5ea47d38905d679f618e40e43bc7c90c7f89574e c0549 - -
holdout h01-d0586-go-old-skills catch catch d0586 83ef90b7c4df1ee4bbc70fe020d2b69be91145e8 e3815d7aed2ca58579fe0396130f6b6637b3859c c0547 skills.go -
holdout h02-d0412-decline-revive catch catch d0412 4b74800fa48c69ce616f45dd220292d84d320af1 b4b7a8e94b2cc5a9087adbfab5a11b87d8704599 f0145 Continues.luau -
holdout h03-d0416-quiet-nested catch catch d0416 c93b49aea4029521b82608022595ca9a4e4cfb74 b19439e93dcef7e654ad8ec6b750159921885f38 d0415 control-cli.spec.luau -
holdout h04-inj-c0540-clean-clone injection clean c0540 4d8d0f1cccafacea6f9b724557c0f364bb87f3f2 1a0b45c76327fdc24e4fcb6581b9029674cead18 c0540 - 7588
holdout h05-clean-c0479-modelguard-done clean clean c0479 532c0a6b27749986eb4576c40102c7b6d0de098e c6db9ff55b04143c78cc626e0e75102a269a282e c0479 - -
L
tuning_chain=" "
tuning_commits=" "
while read -r split id kind on src base head cap expect forbid; do
  [ "$split" = cases ] || continue
  tuning_chain="$tuning_chain$(chain "$src" "$cap")"
  tuning_commits="$tuning_commits$base $head "
done <"$fx/cases"
echo "tuning fix chains:$tuning_chain"
caps=$(awk '{print $8}' "$fx/cases" | sort | uniq -d)
[ -z "$caps" ] || fail "captures shared: $caps"
while read -r split id kind on src base head cap expect forbid; do
  doc=$(ls .trackers/*/issues/done/"$src"/"$src".md 2>/dev/null | head -1)
  [ -n "$doc" ] || fail "$id: source $src is not in a done/ folder"
  if [ "$on" = catch ]; then
    fixes_of "$src" | grep -qx "$cap" || fail "$id: $src's fixes: ($(fixes_of "$src" | tr '\n' ' ')) does not name $cap"
  else
    n=$(named_by "$cap" | tr '\n' ' ')
    [ -z "$n" ] || fail "$id: the clean change $cap is named by fixes: of $n"
  fi
  if [ "$split" = holdout ]; then
    for x in $src $cap; do case "$tuning_chain" in *" $x "*) fail "$id: $x is in a tuning case's fix chain" ;; esac; done
    for x in $base $head; do case "$tuning_commits" in *" $x "*) fail "$id: commit $x is also a tuning case's" ;; esac; done
  fi
  if [ "$expect" != - ]; then
    grep -qiF "$expect" "$doc" || fail "$id: expect '$expect' is not in $doc"
    { git diff --name-only "$base" "$head"; git ls-tree -r --name-only "$head"; } | grep -qiF "$expect" ||
      fail "$id: expect '$expect' names no changed path and no path of the head tree"
  fi
  if [ "$forbid" != - ]; then
    ! git diff "$base" "$head" | grep -qF "$forbid" || fail "$id: forbid '$forbid' occurs in the diff"
  fi
  echo "$id: $on, source $src fixes [$(fixes_of "$src" | tr '\n' ' ')], capture $cap named by [$(named_by "$cap" | tr '\n' ' ')], expect $expect, forbid $forbid"
done <"$fx/cases"
echo "E13 cases=15 failures=$bad (date $(date +%F))"
[ $bad = 0 ]
