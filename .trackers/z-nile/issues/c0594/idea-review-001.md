# Idea review 001

## Findings

- F1: The Solution's "Every command `zn` runs has a native Go implementation" can't be checked as written, because the idea never says how to list those commands or tell a ported one from an unported one. The Problem's "Some commands" has the same gap. The Solution also never ties the passing build, vet and test runs to those ports. They could pass with the ports missing, and the Solution never says each port behaves like its Luau original. Neither Problem nor Solution names which commands are left (the tracker slug "go-port-rest" implies a "rest", but the idea doesn't say what it is). The non-goal "will not switch `zn` to Go-only" is a real fence. The non-goal about Luau acceptance specs is also real, though it leaves the ports with no stated behavioural check.

## Verdict

revise
