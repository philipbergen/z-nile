# Idea review 001

## Findings

- F1: The Solution says the case passes with either command form, but that does not guarantee the case still tests the contract that matters (re-gate runs after `./zn done` on the done tree). It would pass any command beginning with `--affected`, including one with an unrelated or wrong `--base`, unless the spec ties the base to `<forkBase>` exactly. The sentence should say the spec rejects other commands, which a reader can check as true or false.

## Verdict

revise
