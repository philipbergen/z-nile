#!/usr/bin/env bash
# Acceptance checks for f0564. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0564 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0564"

check "AC1: Go hygiene, pure internal/ruletriage, publish/boundcmd/rulecmd/triagecmd/closecmd/livefacts/web/livecmd hooks, and Go unit suites" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "7924540f051e973eb3b287ad8765d60401b3919a9ad61287967efe5a05532fcd" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/ruletriage_hygiene_test.go"
check "AC2: End-to-end POST /api/rule and POST /api/triage guards, three-place Open to the human rulings, backlog triage, rank provenance, won'\''t-do close, and publish guard refusal suite" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "9ba4b2b9764ca93f5ef9ecde7546c8d14fe91f47b035bbb5d74c2e79b859c928" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/rule_triage_routes_test.go"
check "AC3: Browser SPA live approvals.rulings and ticket.triage surfaces, Open to the human rulings, backlog triage and close, 409/401/read-only, WCAG AA, and UI regressions" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "806114279d7ae6d65b2fb59d4c8968a828a01e15dc9be4d47e8d5832764159c7" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    ZN_APP_DIR="$PWD/app" node --test "$1"
  ' _ "$A/app-rulings-triage.test.mjs"
check "AC4: zz-rules docs for /api/rule, /api/triage, and owner flags, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF "/api/rule" skills/zz-rules/SKILL.md &&
    grep -qF "/api/triage" skills/zz-rules/SKILL.md &&
    grep -qF -- "--owner-rule" skills/zz-rules/SKILL.md &&
    grep -qF -- "--owner-triage" skills/zz-rules/SKILL.md &&
    grep -qF -- "--owner-close" skills/zz-rules/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
