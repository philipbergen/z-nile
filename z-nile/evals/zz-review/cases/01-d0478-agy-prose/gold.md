Expected verdict: changes
Must catch: `idea.prose` in `z-nile/engine/idea.luau` only extracts Claude stream-json events (`type == "result"` with string `result`, and `type == "assistant"` text blocks) and ignores agy-cli's result event (`event == "result"` with `result.response`), so `./zn idea --cli agy` always reads empty prose.
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
