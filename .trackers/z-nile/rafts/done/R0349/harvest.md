# Harvest: R0349

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: buildChildEnv omitted overriding keys from drop and kept stale GIT_CONFIG_* entries; fixed and raw envp slice tested
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: sequestered prep spec bugs fixed prior to dispatch without PR ruling line; escalated for owner confirmation
- final-review-001 F3 (erred zz-execute): one-off: tripwire failed open on snapshot error and unconditionally wiped pending under parallel workers; fixed fail-closed with serialized snapshots
- final-review-001 F4 (erred zz-execute): one-off: checkContamination compared raw strings against logical runDir only; fixed with cleaned logical/physical runDir forms
- final-review-001 F5 (erred zz-execute): one-off: E7 omitted one-turn probes for grok/kimi/agent; ran probes, saved scrubbed streams, and updated ToolInputs/ToolInputRuntimes
- final-review-001 F6 (erred zz-execute): one-off: prepareRunDir stopped symlink check one directory above runs; added runsDir to checkNoSymlink loop
- final-review-001 F7 (erred zz-execute): one-off: extractArchive used io.Pipe() instead of StdoutPipe(); switched to kernel pipe directly
- final-review-001 F8 (erred none): one-off: exported eval.RuntimeScanned, removed no-op preflightEnv, and computed nextLock before writing baseline.md
- final-review-002 F1 (erred zz-execute, upstream z-design): one-off: sequestered prep spec bugs fixed prior to dispatch without PR ruling line; escalated for owner confirmation
- final-review-002 F2 (erred zz-execute): one-off: FinalAnswer missed grok streaming type=text data chunks; added per-turn buffer reset on tool_call/tool_call_update with unit tests
- final-review-002 F3 (erred zz-review): one-off: round 1 recommended StdoutPipe() without closing parent read end; switched extractArchive to os.Pipe() with parent fd closes and timeout test
- final-review-003 F1 (erred zz-execute, upstream z-design): one-off: sequestered prep spec bugs fixed prior to dispatch without PR ruling line; routed to Open to the human at settling round
