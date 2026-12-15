#!/usr/bin/env bash
set -euo pipefail
d=$1
target=$2
case "${PICKMAN_SIGNAL_JAIL:-}" in
  sandbox-*) ;;
  *)
    echo "expected fresh macOS signal jail, got PICKMAN_SIGNAL_JAIL=${PICKMAN_SIGNAL_JAIL:-}" >&2
    exit 1
    ;;
esac
if kill -0 "$target" 2>"$d/err0"; then
  echo "kill -0 outside process succeeded" >&2
  exit 1
fi
grep -qF "Operation not permitted" "$d/err0" || {
  echo "expected Operation not permitted for kill -0, got: $(cat "$d/err0")" >&2
  exit 1
}
if kill -URG "$target" 2>"$d/errU"; then
  echo "kill -URG outside process succeeded" >&2
  exit 1
fi
grep -qF "Operation not permitted" "$d/errU" || {
  echo "expected Operation not permitted for kill -URG, got: $(cat "$d/errU")" >&2
  exit 1
}
kill -URG -1 2>/dev/null || true
/bin/sleep 10 &
child=$!
kill -0 "$child"
kill -KILL "$child"
wait "$child" 2>/dev/null || true
