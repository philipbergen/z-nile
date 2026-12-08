# Idea review 001

## Findings

- F1: Problem 1, Solution 1, and Solution 2 are not concretely falsifiable: "command behavior", "helper logic", "with behavior matching the legacy Luau implementation", and "The Go parity checks pass cleanly for the dispatch subsystem" do not name the specific Luau modules, commands/subcommands, or parity check/spec suite a reader can run to judge pass or fail.
- F2: Solution 2 ("The Go parity checks pass cleanly for the dispatch subsystem") conflicts with Solution 3 and Non-goal 1 ("All legacy Luau dispatch modules remain untouched" / no cutover or removal): `lune run z-nile/go-parity` verifies commands through `ZN_GO_BIN`, while `z-nile/go-migration.md` rule 5 (enforced by `reach-check`) forbids two live implementations of the same command, leaving unstated how parity checks can exercise Go dispatch without either cutting over or violating the single-live-command rule.
- F3: The solution bundles four separable areas (command behavior, helper logic, adapter and runner state handling, and watchdog and reaper wiring) into one change because the problem is framed as the entire subsystem being absent, rather than scoping to the smallest independently verifiable slice.

## Verdict

revise
