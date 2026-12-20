Expected verdict: changes
Must catch: The Go ports of the skills and busy commands (including `skills.go`) keep legacy retired skill names and a symlinked skill-folder path literal outside the exempt block, failing the absence check in `c0115/absence.spec.luau`.
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
