# Trace: R0416

Commit: d7606adf2ed25c4caafadce97c1ae47f304c249b

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0632:P1: work next reads the agent session model, including HOME | `.trackers/z-nile/issues/active/d0632/d0632.md:20` | `z-nile/tests/unit/d0632_agent_session_home.spec.luau:11` (`resolves session model without HOME`) | `z-nile/go/internal/cmd/work/workerlive.go:94` |
| d0632:AC1: `z-nile/tests/unit/d0632_agent_session_home.spec.luau` | `.trackers/z-nile/issues/active/d0632/d0632.md:57` | `.trackers/z-nile/issues/active/d0632/check.sh:13` | `z-nile/go/internal/cmd/work/workerlive.go:94` |
| d0632:AC2: none | `.trackers/z-nile/issues/active/d0632/d0632.md:60` | `.trackers/z-nile/issues/active/d0632/check.sh:13` | `z-nile/go/internal/cmd/work/workerlive.go:94` |
| d0632:AC3: none | `.trackers/z-nile/issues/active/d0632/d0632.md:63` | `.trackers/z-nile/issues/active/d0632/check.sh:13` | `z-nile/go/internal/cmd/work/workerlive.go:94` |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/work/workerlive.go | d0632:P1, d0632:AC1 |
