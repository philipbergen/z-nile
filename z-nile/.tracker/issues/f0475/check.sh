#!/usr/bin/env bash
# Acceptance checks for f0475. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0475 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0475"

check "AC1: ./zn skills writes and --check verifies .agents/skills.json alongside .claude/skills/* via skills.checkRoot" lune run tests/run -- "$A/agents-skills.spec.luau"
check "AC2: hooks, reap, and .agents/hooks.json support agy payloads with neutral pass, PreInvocation lint injection, and nested-safe reaping" lune run tests/run -- "$A/agy-hooks.spec.luau"
check "AC3: .agents/agents/verifier.md defines a read-only sandboxed verification subagent with strict frontmatter" lune run tests/run -- "$A/verifier-agent.spec.luau"
check "AC4: doctor.luau purely evaluates tools, optional go, strict parity, and .models.toml CLI coverage via models.levelsOf" lune run tests/run -- "$A/doctor-eval.spec.luau"
check "AC5: ./zn doctor is in READ_ONLY, offline, read-only, matches skills --check, and runs under one second" lune run tests/run -- "$A/doctor-cli.spec.luau"
check "AC6: z-nile/setup.sh --doctor and default setup run read-only diagnostics under one second and preserve gate execution" lune run tests/run -- "$A/setup-doctor.spec.luau"
check "AC7: .agents/ changes select tooling static stages and fail z-nile/check.sh on hooks or verifier violations" lune run tests/run -- "$A/agents-gate.spec.luau"

finish
