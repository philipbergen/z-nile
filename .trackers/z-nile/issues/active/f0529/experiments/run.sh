#!/usr/bin/env bash
# f0529 prep experiments E1, E2 and E4: adds e_probe_test.go to package guardutil_test through go test's -overlay, so
# nothing in the repository is written. The overlay file and the go build cache live in a fresh mktemp -d outside the
# checkout, removed at exit. Run it bounded from the worktree's top:
#   ./zn run --time 300 -- bash .trackers/z-nile/issues/f0529/experiments/run.sh
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
top="$(git -C "$here" rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
target="$top/z-nile/go/internal/cmd/guardutil/zz_f0529_probe_test.go"
printf '{"Replace":{"%s":"%s"}}\n' "$target" "$here/e_probe_test.go" >"$work/overlay.json"
cd "$top/z-nile/go"
GOCACHE="$work/gocache" GOTMPDIR="$work" TMPDIR="$work" \
  go test -count=1 -v -overlay "$work/overlay.json" -run '^TestE[124]' ./internal/cmd/guardutil 2>&1 |
  grep -E '^(=== RUN|--- |    [a-z_0-9]*_test.go:|ok|FAIL|PASS)' || true
