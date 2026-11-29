# Trace: R0160

Commit: 823f9051e84a34f1fe15377ccf8432bdb1212c50

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0459:P1: An agy session's model is known only from `ZN_MODEL`, a variable the person sets by hand. z-nile records whatever it says and marks the row `(declared)`, because `models.SESSION_READ` (`z-nile/engine/models.luau:275`) lists only claude and grok. |  |  |  |
| f0459:P2: z-nile has no `agy-cli` adapter, so `./zn dispatch` cannot run a step headless on agy. |  |  |  |
| f0459:P3: `.models.toml` has no agy lineup that maps each tier to a Gemini model at `-high` or `-xhigh` effort. |  |  |  |
| f0459:P4: An interactive agy session has no subagent that can switch models, so today it must wait (AGENTS.md, Subagents, exit 1) for any activity for which `./zn model <activity> --for <id>` prints a model that is not the session's own. |  |  |  |
| f0459:P5: No command stops an agy session from running `./zn status preparing`, `status prepared`, `commit`, `finish` or `done` for an activity whose model is not the session's own. |  |  |  |
| f0459:S1: `models.SESSION_READ` includes agy, and z-nile reads an agy session's model from the `transcript.jsonl` that `ANTIGRAVITY_CONVERSATION_ID` names under `ANTIGRAVITY_APP_DATA_DIR`, so an agy worker's row is registered without `(declared)`. |  |  |  |
| f0459:S2: No `zn` command, engine module, script, skill `SKILL.md`, README, AGENTS.md, `.models.toml` or spec under `z-nile/tests/` reads or mentions `ZN_MODEL`. Files inside any `.tracker/` folder or any skill's `lessons/` folder are outside this check. |  |  |  |
| f0459:S3: `./zn dispatch <step> <id> --cli agy` runs one step headless on agy through an `agy-cli` adapter that passes c0175's `acceptance/agy-adapter.spec.luau`. |  |  |  |
| f0459:S4: `.models.toml` maps `[clis.agy]` as xlight=`gemini-3.8-flash-high`, light=`gemini-4-hydrogen-high`, heavy=`gemini-4-hydrogen-xhigh` and ultra=`gemini-4-carbon-high`, and `[clis.agy.review]` as light=`gemini-4-neon-high` and heavy=`gemini-4-argon-high`. |  |  |  |
| f0459:S5: When `./zn model` prints a model that is not an interactive agy session's own, the session hands the activity to `./zn dispatch <step> <id> --cli agy` instead of waiting for another worker. |  |  |  |
| f0459:S6: From an agy session, each of the five lifecycle commands refuses when the model in the session's transcript is not the model `./zn model <activity> --for <id>` prints for the activity it records, or when the transcript cannot be read. From any other CLI's session, and from a terminal with no AI session, each command runs exactly as it does today. |  |  |  |
| f0459:AC1: an agy session is named by `ANTIGRAVITY_CONVERSATION_ID`; its model is the last finished model step of its `transcript.jsonl`, read at each use so a `/model` change is seen; its tokens are input + output of those steps; its registration and rows carry no declared mark. |  |  |  |
| f0459:AC2: the session-model variable is read and mentioned by no tracked file of `z-nile/`, `AGENTS.md` or `.models.toml` (outside `.tracker/`, `lessons/` and `tests/fixtures/`), and the spec runner clears the two agy session variables instead. |  |  |  |
| f0459:AC3: the `agy-cli` adapter starts agy headless with its permission-skipping flag, counts each finished step's input + output once, tracks tool and subagent steps, takes the conversation as the session and ends error results as failed or quota. |  |  |  |
| f0459:AC4: the shared fake CLIs fake agy: its stream is counted by the adapter, its quota and fail modes end as quota and failed, and the harness writes it. |  |  |  |
| f0459:AC5: the root `.models.toml` maps agy's four aliases and two reviews to the decided Gemini ids, keeps idea on heavy and moves no other CLI. |  |  |  |
| f0459:AC6: `status preparing`, `status prepared`, `commit`, `finish` and `done` refuse an agy session whose transcript model is not the model `./zn model` prints for the activity they record, or whose transcript cannot be read, and leave every other session, a dispatched step and a terminal alone. |  |  |  |
| f0459:AC7: `AGENTS.md` and `z-work` tell an agy session to hand a mismatched activity to `./zn dispatch <step> <id> --cli agy`, and `zz-rules` and `.models.toml` state the transcript source, the runtime and the guard. |  |  |  |
| f0459:AC8: None. |  |  |  |
| f0459:AC9: OC1: in an agy session on `gemini-4-neon-high`, `./zn commit -m x` on a raft that needs `gemini-4-hydrogen-high` prints the refusal with the exact `./zn dispatch z-code <R> --cli agy` line (E5's one real agy run covers the stream; this covers the guard against a real transcript). |  |  |  |

## Source files

| file | claims |
|---|---|
| .models.toml |  |
| z-nile/engine/adapters.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/modelcmd.luau |  |
| z-nile/engine/modelguard.luau |  |
| z-nile/engine/models.luau |  |
| z-nile/engine/sessionread.luau |  |
| z-nile/engine/sessions.luau |  |
| z-nile/engine/workerlive.luau |  |
| z-nile/go/internal/live/ops.go |  |
| z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt |  |
| z-nile/tests/lib/fakecli.luau |  |
| z-nile/tests/lib/fence.luau |  |
