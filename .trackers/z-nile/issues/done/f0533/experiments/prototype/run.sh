#!/usr/bin/env bash
# f0533 experiments E1, E2 and E5 through the prototype: copy z-nile/go to a scratch folder, add the prototype's
# internal/dream, a stub of f0531's taste.CandidateLine and the three probes, and run them read-only on this checkout.
# Usage, from the checkout's top: ./zn run --time 600 -- bash .trackers/z-nile/issues/f0533/experiments/prototype/run.sh
set -euo pipefail
T=$PWD; H="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
cp -R z-nile/go/. "$W/"
mkdir -p "$W/internal/dream" "$W/internal/taste"
cp "$H"/dream/*.go "$W/internal/dream/"; cp "$H/taste/taste.go" "$W/internal/taste/"
for p in dreamprobe tasteprobe auditprobe landprobe; do mkdir -p "$W/cmd/$p"; cp "$H/probes/$p/main.go" "$W/cmd/$p/"; done
"$T/zn" go-status 2>/dev/null | awk 'NF == 2 && ($2 == "Go" || $2 == "Luau") {print $1}' > "$W/cmds.txt"; echo run live eval taste dream version install upgrade init app land help >> "$W/cmds.txt"
main=$(git worktree list --porcelain | sed -n '1s/^worktree //p')
cd "$W"
export GOTELEMETRY=off GOTOOLCHAIN=local
go vet ./internal/dream
echo "== E1 lesson candidates"; go run ./cmd/dreamprobe "$T"
echo "== E2 owner turns (counts only, 60 days)"; go run ./cmd/tasteprobe "$main"
echo "== E5 dead references"; go run ./cmd/auditprobe "$T" "$W/cmds.txt"
echo "== E13 landing rules (LANDPROBE_TRAIL=1 adds the guardutil.ReadTrail comparison, about 2 to 4 minutes)"; go run ./cmd/landprobe "$T" | tail -25
