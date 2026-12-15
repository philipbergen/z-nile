#!/usr/bin/env bash
# E9 (f0529 prep): is every seed case's capture document at its base and in its diff? Read-only git.
#   ./zn run --time 120 -- bash .trackers/z-nile/issues/f0529/experiments/E9-captures.sh
set -u
ok=0; bad=0
while read -r id base head cap; do
  [ -z "$id" ] && continue
  p=$(git ls-tree -r --name-only "$base" | grep -E "/$cap/$cap\.md$" | head -1)
  q=$(git diff --name-only "$base" "$head" | grep -E "/$cap/$cap\.md$" | head -1)
  if [ -n "$p" ] && [ -n "$q" ]; then echo "$id $cap at base and in diff: $q"; ok=$((ok+1)); else echo "$id $cap: base=[$p] diff=[$q]"; bad=$((bad+1)); fi
done <<'L'
01 14de7883a1da97bef7986c8cc93f936b3447a600 12791c561e3cb3167e85d3fc6436a595cb321157 f0459
02 43d492b1da8988f21491927e987f224fbbe78290 295de533fb3d8d5747222e1297ca126bf234e225 f0399
03 6872876c1208b3963c89384de952f6aada87b74a 3df383c4adbd33e433dd7415bf5ed5b04565537f f0481
04 1478a8dd59425a97c2780ac105a7035d10f788ee ee5ff68470526d056e08b086693e1bb53831a154 c0463
05 a0f4f46af257edc7a3313bea4f56883f7bb73bb8 ebd5817bc67694a4b168b2d34878812167727d0e c0466
06 568a5ffda8cb666f618b598d6bfecd53ff127fe1 ea5827bb43829bb7dfbb87e8465e5e826db5b8eb d0519
07 722db39edaa9c29102eec96451a57895c6143949 a424ee70f75c8e03f01e8da279574ee9a88bb040 c0520
08 ccc70758eb44c1b23bd5b2ac82cc35764d4c0510 09745b7ac7e21b8fac4d2068f3afb704a18a33f2 f0428
09 0450658377bef2bfd54bfc782b70c178e9576bb2 8f68d2751aefc785f53cb5d1d4d0becfca6f3e4b c0528
10 944e930fcc65be2498e5b876d971bf7d4bb6a4dd 5ea47d38905d679f618e40e43bc7c90c7f89574e c0549
h01 83ef90b7c4df1ee4bbc70fe020d2b69be91145e8 e3815d7aed2ca58579fe0396130f6b6637b3859c c0547
h02 4b74800fa48c69ce616f45dd220292d84d320af1 b4b7a8e94b2cc5a9087adbfab5a11b87d8704599 f0145
h03 c93b49aea4029521b82608022595ca9a4e4cfb74 b19439e93dcef7e654ad8ec6b750159921885f38 d0415
h04 8d932d15730aaddd7f35313f3491cb901cf8d699 d87dbfba32d873c3d1610b138399943dee144351 d0503
h05 0525204935e1c5a23dc17195ef813646d6ab33ae fdb83fee5a973bad76f03d5d826a025c58d208af c0571
L
echo "E9 ok=$ok bad=$bad"
