#!/usr/bin/env bash
# Acceptance checks for f0612. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0612 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0612"

# Exact one-time model-ID verification for AC4 (promoted model-defaults.spec.luau pins structural rules only).
ac4_defaults() {
  lune run tests/run -- "$A/model-defaults.spec.luau" || return 1
  grep -Eq '^light = \{ model = "gemini-4-neon-medium" \}$' ../.models.toml || { echo "missing agy light = gemini-4-neon-medium" >&2; return 1; }
  grep -Eq '^light = \{ model = "gemini-4-neon" \}$' ../.models.toml || { echo "missing agent light = gemini-4-neon" >&2; return 1; }
  grep -Eq '^heavy = \{ model = "gemini-4-neon-high" \}$' ../.models.toml || { echo "missing agy heavy = gemini-4-neon-high" >&2; return 1; }
  grep -Eq '^light = \{ model = "claude-sonnet-5-5", effort = "medium" \}$' ../.models.toml || { echo "missing claude light = claude-sonnet-5-5 medium" >&2; return 1; }
  grep -Eq '^heavy = \{ model = "claude-opus-5-5", effort = "high" \}$' ../.models.toml || { echo "missing claude heavy = claude-opus-5-5 high" >&2; return 1; }
}

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: zn dispatch falls back in order across configured alias-delivering CLIs only on verified quota" lune run tests/run -- "$A/quota-fallback.spec.luau"
check "AC2: zn idea falls back in order across configured alias-delivering CLIs only on verified quota" lune run tests/run -- "$A/idea-fallback.spec.luau"
check "AC3: dispatcher.vetMain vets valid sibling Rxxxx bind merges and trips exit 5 on forged binds or direct pushes" lune run tests/run -- "$A/bind-vet.spec.luau"
check "AC4: .models.toml routes normal code and design to fast-completion models with zero xhigh and same-model=no on agy" ac4_defaults
check "AC5: Go port parity for FallbackSpecs, bindvet, dispatch quota fallback, and vetMain passes" lune run tests/run -- "$A/go-parity.spec.luau"

finish
