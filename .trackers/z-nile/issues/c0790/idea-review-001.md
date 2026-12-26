# Idea review 001

## Findings

- F1: A reader cannot find the Solution true or false as written, because "one-page", "most common" and "usage matches" have no test. Nothing says how many lines or which commands count, or whether an abbreviated usage line (`./zn new issue` without all its flags) matches the CLI. A sheet with three commands, or one that leaves out most flags, could be judged either passing or failing.

## Verdict

revise
