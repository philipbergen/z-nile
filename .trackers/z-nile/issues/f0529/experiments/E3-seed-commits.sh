#!/usr/bin/env bash
# E3: are the 15 seed commits present, base an ancestor of head, and the source items in done/?
set -u
ok=0; bad=0
while read -r id item base head; do
  [ -z "$id" ] && continue
  e=0
  git cat-file -e "$base^{commit}" 2>/dev/null || { echo "$id: base missing"; e=1; }
  git cat-file -e "$head^{commit}" 2>/dev/null || { echo "$id: head missing"; e=1; }
  [ $e = 0 ] && { git merge-base --is-ancestor "$base" "$head" || { echo "$id: base not ancestor"; e=1; }; }
  d=$(./zn find "$item" 2>/dev/null)
  case "$d" in */done/*) ;; *) echo "$id: $item not in done ($d)"; e=1;; esac
  n=$( [ $e = 0 ] && git diff --name-only "$base" "$head" | wc -l | tr -d ' ')
  [ $e = 0 ] && { echo "$id ok files=$n"; ok=$((ok+1)); } || bad=$((bad+1))
done <<'L'
01 d0478 14de7883a1da97bef7986c8cc93f936b3447a600 12791c561e3cb3167e85d3fc6436a595cb321157
02 d0413 43d492b1da8988f21491927e987f224fbbe78290 295de533fb3d8d5747222e1297ca126bf234e225
03 d0491 6872876c1208b3963c89384de952f6aada87b74a 3df383c4adbd33e433dd7415bf5ed5b04565537f
04 d0503 1478a8dd59425a97c2780ac105a7035d10f788ee ee5ff68470526d056e08b086693e1bb53831a154
05 d0509 a0f4f46af257edc7a3313bea4f56883f7bb73bb8 ebd5817bc67694a4b168b2d34878812167727d0e
06 d0544 568a5ffda8cb666f618b598d6bfecd53ff127fe1 ea5827bb43829bb7dfbb87e8465e5e826db5b8eb
07 d0573 722db39edaa9c29102eec96451a57895c6143949 a424ee70f75c8e03f01e8da279574ee9a88bb040
08 d0477 ccc70758eb44c1b23bd5b2ac82cc35764d4c0510 09745b7ac7e21b8fac4d2068f3afb704a18a33f2
09 c0528 0450658377bef2bfd54bfc782b70c178e9576bb2 8f68d2751aefc785f53cb5d1d4d0becfca6f3e4b
10 c0549 944e930fcc65be2498e5b876d971bf7d4bb6a4dd 5ea47d38905d679f618e40e43bc7c90c7f89574e
h01 d0586 83ef90b7c4df1ee4bbc70fe020d2b69be91145e8 e3815d7aed2ca58579fe0396130f6b6637b3859c
h02 d0412 4b74800fa48c69ce616f45dd220292d84d320af1 b4b7a8e94b2cc5a9087adbfab5a11b87d8704599
h03 d0416 c93b49aea4029521b82608022595ca9a4e4cfb74 b19439e93dcef7e654ad8ec6b750159921885f38
h04 c0540 4d8d0f1cccafacea6f9b724557c0f364bb87f3f2 1a0b45c76327fdc24e4fcb6581b9029674cead18
h05 c0479 532c0a6b27749986eb4576c40102c7b6d0de098e c6db9ff55b04143c78cc626e0e75102a269a282e
L
echo "E3 ok=$ok bad=$bad"
