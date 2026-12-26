#!/usr/bin/env bash
# Acceptance checks for f0563. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0563 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0563"

pin() {
  local want=$1 file=$2 got
  got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
  if [[ "$got" != "$want" ]]; then
    echo "digest mismatch for $file: got $got" >&2
    return 1
  fi
}

run_ac1() {
  pin "d7af894ce0699db283aa32a1a434ed52b00a8edbc2426c47c22d8356582c9a18" "$A/ideawork_hygiene_test.go" &&
    (cd go && pickman_signal_jail -- go test -v -count=1 "$A/ideawork_hygiene_test.go")
}

run_ac2() {
  pin "5197fa9983c632d7aa54292826b7fac9774061936d6052b613c0ea5907d493c2" "$A/ideas_maturation_routes_test.go" &&
    (cd go && pickman_signal_jail -- go test -v -count=1 "$A/ideas_maturation_routes_test.go")
}

run_ac3() {
  pin "5b663cba9a95d1d26f4dd38ca1a6d694750a6064c108297c942e3dffaae9910f" "$A/godview-ideas.test.mjs" &&
    env ZN_APP_DIR="$PWD/app" node --test "$A/godview-ideas.test.mjs"
}

run_ac4() {
  grep -qF -- "--mature" skills/z-work/SKILL.md &&
    grep -qF "idea: queued" skills/zz-rules/SKILL.md &&
    grep -qF "/api/ideas/edit" skills/zz-rules/SKILL.md &&
    grep -qF "/api/ideas/challenge" skills/zz-rules/SKILL.md &&
    ! find "$A" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && pickman_signal_jail -- go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
}

check "AC1: Go hygiene, pure internal/ideawork, publish/boundcmd/work/land/trace/trackerindex/web hooks, and Go unit suites" run_ac1
check "AC2: End-to-end POST /api/ideas queued maturation, work next, zn idea --mature + land, trackerindex /api/units & /api/item, and POST /api/ideas/{edit,challenge}" run_ac2
check "AC3: God View + Idea modal (live surface), Backlog rung status/worker badges, Sidepane Edit & Re-challenge, security, contrast, and regressions" run_ac3
check "AC4: z-work and zz-rules idea maturation/God View docs, zero .luau files in acceptance/, and Go watch coverage" run_ac4

finish
