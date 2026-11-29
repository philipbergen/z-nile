#!/usr/bin/env bash
# Acceptance checks for f0459. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0459 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0459"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: an agy session is named by ANTIGRAVITY_CONVERSATION_ID, its model is the last finished model step of its transcript.jsonl (read at each use, so a /model change is seen), its tokens are input + output of those steps, and its registration and rows carry no declared mark" lune run tests/run -- "$A/agy-session.spec.luau"
check "AC2: the session-model variable is read and mentioned by no tracked file of z-nile, AGENTS.md or .models.toml (outside .tracker, lessons and frozen fixtures), and the runner clears the two agy session variables instead" lune run tests/run -- "$A/no-session-model-var.spec.luau"
check "AC3: the agy-cli adapter starts agy headless with its permission-skipping flag, counts input + output of each finished step once, tracks tool and subagent steps, takes the conversation as the session, and ends error results as failed or quota" lune run tests/run -- "$A/agy-adapter.spec.luau"
check "AC4: the shared fake CLIs fake agy: its stream is counted by the adapter, its quota and fail modes end as quota and failed, and the harness writes it" lune run tests/run -- "$A/fake-agy.spec.luau"
check "AC5: the root .models.toml maps agy's xlight, light, heavy and ultra to gemini-3.8-flash-high, gemini-4-hydrogen-high, gemini-4-hydrogen-xhigh and gemini-4-carbon-high, its light and heavy reviews to gemini-4-neon-high and gemini-4-argon-high, keeps idea on heavy and moves no other CLI" lune run tests/run -- "$A/lineup.spec.luau"
check "AC6: status preparing, status prepared, commit, finish and done refuse an agy session whose transcript model is not the model ./zn model prints for the activity they record, or whose transcript cannot be read, and leave every other session, a dispatched step and a terminal alone" lune run tests/run -- "$A/modelguard.spec.luau"
check "AC7: AGENTS.md and z-work tell an agy session to hand a mismatched activity to ./zn dispatch <step> <id> --cli agy, and zz-rules and .models.toml state the transcript source, the runtime and the guard" lune run tests/run -- "$A/delegation-docs.spec.luau"

finish
