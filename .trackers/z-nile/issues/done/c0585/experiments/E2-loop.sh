#!/usr/bin/env bash
# c0585 E2: the proposed monitor body's exit codes, in a throwaway repo under $TMPDIR with a stand-in ./zn
# (no origin, so `git fetch` fails quietly): past deadline -> 3 with no poll; no ids -> 2; a deadline that is
# not a number -> 2; every id approved -> 0; one not approved and the deadline 3 s away -> 3 after one poll and its 20 s sleep.
# Run: ./zn run --time 120 -- bash .trackers/z-nile/issues/c0585/experiments/E2-loop.sh
BODY='case "$1" in ""|*[!0-9]*) exit 2;; esac; u=$1; shift; [ "$#" -gt 0 ] || exit 2; echo "approval monitor: until $u"; while [ "$(date +%s)" -lt "$u" ]; do git fetch -q origin 2>/dev/null || true; om=$(git rev-parse -q --verify origin/main 2>/dev/null) && [ "$(git branch --show-current)" = main ] && [ "$(git rev-parse HEAD)" != "$om" ] && ./zn sync >/dev/null 2>&1; ok=1; for id in "$@"; do ./zn approve "$id" --check >/dev/null 2>&1 || ok=0; done; [ "$ok" = 1 ] && exit 0; sleep 20; done; exit 3'
d=$(mktemp -d "${TMPDIR:-/tmp}/c0585-e2.XXXXXX"); cd "$d" || exit 1
git init -q -b main . && git -c user.name=e2 -c user.email=e2@example.invalid commit -q --allow-empty -m seed
printf '#!/bin/sh\necho "$*" >> calls\ncase "$2" in ok*) exit 0;; esac; exit 1\n' > zn; chmod +x zn
now=$(date +%s)
bash -c "$BODY" _ $((now-1)) ok1; echo "past: $? calls=$(cat calls 2>/dev/null | wc -l)"
bash -c "$BODY" _ $((now+100)); echo "no-ids: $?"
bash -c "$BODY" _ soon ok1; echo "nan: $?"
bash -c "$BODY" _ $((now+100)) ok1 ok2; echo "approved: $?"
bash -c "$BODY" _ $(( $(date +%s)+3 )) ok1 no1; echo "expired: $? calls=$(wc -l < calls)"
rm -rf "$d"
