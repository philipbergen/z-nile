#!/usr/bin/env bash
# E2: what one git start costs, alone and with 18 loops at once; and one cat-file --batch serving the same reads.
set -euo pipefail
G=/Library/Developer/CommandLineTools/usr/bin/git
R="$(mktemp -d "${TMPDIR:-/tmp}/f0643-e2.XXXXXX")"
trap 'rm -rf "$R"' EXIT
mkdir -p "$R"
cd "$R"
$G init -q -b main
for i in $(seq 1 50); do echo "file $i" >"f$i.txt"; done
$G add -A
$G -c user.name=t -c user.email=t@example.invalid commit -qm seed
loop() { for i in $(seq 1 "$1"); do $G rev-parse --verify --quiet refs/heads/main >/dev/null; done; }
export -f loop
export G
t0=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
loop 200
t1=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
echo "sequential: 200 starts in $(echo "$t1 - $t0" | bc) s"
t0=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
for j in $(seq 1 18); do loop 100 & done
wait
t1=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
echo "18 parallel loops: 1800 starts in $(echo "$t1 - $t0" | bc) s"
t0=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
for i in $(seq 1 200); do echo "refs/heads/main:f$(( (i % 50) + 1 )).txt"; done | $G cat-file --batch >/dev/null
t1=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
echo "one cat-file --batch: 200 reads in $(echo "$t1 - $t0" | bc) s"
for i in $(seq 1 200); do echo "contents refs/heads/main:f$(( (i % 50) + 1 )).txt"; done | $G cat-file --batch-command >/dev/null && echo "batch-command: supported"
