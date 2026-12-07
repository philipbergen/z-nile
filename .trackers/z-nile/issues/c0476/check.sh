#!/usr/bin/env bash
# Acceptance checks for c0476. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0476 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0476"

check "AC1: AGENTS.md removes the 17-row skill table, .cache/* inventory, and duplicated harvest prose, and adds the untrusted-data boundary" \
	lune run tests/run -- "$A/agents-md.spec.luau"

check "AC2: z-nile/templates/prompt.md puts static protocol and Worker contract ahead of {{...}} placeholders, drops hardcoded pickman prose, and renders identical prefixes across projects" \
	lune run tests/run -- "$A/prompt-template.spec.luau"

check "AC3: z-design and zz-execute add Anti-rationalization tables and zz-review adds comprehension goldfish, evidence verification, and code-simplify checks without reverting c0456/c0467" \
	lune run tests/run -- "$A/skills-guardrails.spec.luau"

check "AC4: SETUP.md and z-nile/README.md add the standalone repository adoption guide and 3D <game>/.models.toml override recipe that resolves via ./zn model" \
	lune run tests/run -- "$A/docs-adoption-3d.spec.luau"

check "AC5: the 9 overridden promoted specs match merge-base hunks, Non-goals 1-3 are intact, and all 9 plus skill-renames, bound-every-probe, and autonomy-matrix pass" \
	bash -c 'python3 -I "$1/narrow.py" "$2" && python3 -I "$1/narrow.py" "$2" --scope && lune run tests/run -- tests/acceptance/c0111/skill-docs.spec.luau tests/acceptance/c0115/docs.spec.luau tests/acceptance/c0116/docs.spec.luau tests/acceptance/c0117/docs.spec.luau tests/acceptance/c0120/docs.spec.luau tests/acceptance/c0136/docs.spec.luau tests/acceptance/c0172/narrowed.spec.luau tests/acceptance/c0184/docs.spec.luau tests/acceptance/c0455/docs.spec.luau tests/tooling/skill-renames.spec.luau tests/meta/bound-every-probe.spec.luau tests/tooling/autonomy-matrix.spec.luau' _ "$A" "$ZN_ROOT"

check "AC6: ./zn skills --check and ./zn lessons --check pass" \
	bash -c '"$1/zn" skills --check && "$1/zn" lessons --check' _ "$ZN_ROOT"

finish
