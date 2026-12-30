#!/usr/bin/env bash
# d0426: manual three-run kernel zone leak check. Not a spec and not run by the gate.
# Reads data.kalloc.1024 via zprint, runs KZONE_GATE_CMD 3 times in a row, waits KZONE_WAIT_SECONDS,
# reads data.kalloc.1024 again, and passes iff (after - before) <= KZONE_LIMIT.
set -euo pipefail

GATE_CMD_RAW="${KZONE_GATE_CMD:-z-nile/check.sh --affected}"
WAIT_SECONDS="${KZONE_WAIT_SECONDS:-300}"
LIMIT="${KZONE_LIMIT:-1000}"

if ! [[ "$WAIT_SECONDS" =~ ^[0-9]+$ ]]; then
  echo "kzone-leak-check: KZONE_WAIT_SECONDS must be a non-negative integer, got '$WAIT_SECONDS'" >&2
  exit 2
fi
if ! [[ "$LIMIT" =~ ^[0-9]+$ ]]; then
  echo "kzone-leak-check: KZONE_LIMIT must be a non-negative integer, got '$LIMIT'" >&2
  exit 2
fi

read_count() {
  command -v zprint >/dev/null 2>&1 || {
    echo "kzone-leak-check: zprint not found on PATH" >&2
    return 1
  }
  local val
  val="$(zprint 2>/dev/null | awk '$1 == "data.kalloc.1024" { print $7; found = 1 } END { exit !found }')" || {
    echo "kzone-leak-check: data.kalloc.1024 row not found in zprint output" >&2
    return 1
  }
  [[ "$val" =~ ^[0-9]+$ ]] || {
    echo "kzone-leak-check: unreadable data.kalloc.1024 count '$val'" >&2
    return 1
  }
  printf '%s\n' "$val"
}

read -r -a gate_cmd <<< "$GATE_CMD_RAW"
if (( ${#gate_cmd[@]} == 0 )); then
  echo "kzone-leak-check: KZONE_GATE_CMD is empty" >&2
  exit 2
fi

before="$(read_count)"

for i in 1 2 3; do
  echo "kzone-leak-check: run $i/3: $GATE_CMD_RAW"
  "${gate_cmd[@]}"
done

if (( WAIT_SECONDS > 0 )); then
  echo "kzone-leak-check: waiting ${WAIT_SECONDS}s"
  sleep "$WAIT_SECONDS"
fi

after="$(read_count)"
diff=$(( after - before ))

echo "before: $before"
echo "after: $after"
echo "diff: $diff"
echo "limit $LIMIT"

if (( diff <= LIMIT )); then
  echo "PASS: diff $diff <= limit $LIMIT"
  exit 0
fi

echo "FAIL: diff $diff > limit $LIMIT" >&2
exit 1
