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
check "AC1: an agy session is named by ANTIGRAVITY_CONVERSATION_ID, its model is the last finished model step of its transcript.jsonl (read at each use, so a /model change is seen), its tokens are input + output of those steps, the transcript is read only for an interactive agy session, and its registration and rows carry no declared mark" lune run tests/run -- "$A/agy-session.spec.luau"
check "AC2: the session-model variable is read and mentioned by no tracked file outside .tracker, lessons and the frozen root table the models pin reads, and the runner clears the two agy session variables instead" lune run tests/run -- "$A/no-session-model-var.spec.luau"
check "AC3: the agy-cli adapter starts agy headless with its permission-skipping flag, counts input + output of each finished step once, tracks tool and subagent steps, takes the conversation as the session, and ends error results as failed or quota, on agy 1.5.7's and 1.5.19's streams" lune run tests/run -- "$A/agy-adapter.spec.luau"
check "AC4: the shared fake CLIs fake agy: its stream is counted by the adapter, its quota and fail modes end as quota and failed, the harness writes it, and a dispatched agy step starts it on the activity's model with no session variable of the shell that started it" lune run tests/run -- "$A/fake-agy.spec.luau"
check "AC5: the root .models.toml maps agy's xlight, light, heavy and ultra to gemini-3.8-flash-high, gemini-4-hydrogen-high, gemini-4-hydrogen-xhigh and gemini-4-carbon-high, its light and heavy reviews to gemini-4-neon-high and gemini-4-argon-high, keeps idea on heavy and moves no other CLI's answer" lune run tests/run -- "$A/lineup.spec.luau"
check "AC6: status preparing, status prepared, commit, finish and done refuse an agy session whose transcript model is not the model ./zn model prints for the activity they record (on a layer branch, the layer issue's or the raft's), or whose transcript cannot be read, before anything changes and with a way out that runs, and leave every other session, a dispatched step and a terminal alone" lune run tests/run -- "$A/modelguard.spec.luau" "$A/guard-commands.spec.luau"
check "AC7: ./zn model tells an interactive agy session on another model to hand the activity to ./zn dispatch <step> <id> --cli agy, work offers it every activity agy delivers, and AGENTS.md, z-work, zz-rules, .models.toml and the daemon's refusal say so in the Design's sentences" lune run tests/run -- "$A/model-delegation.spec.luau" "$A/delegation-docs.spec.luau"

finish
