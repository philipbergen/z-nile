# Idea review 001

## Findings

- F1: "Make each host-refusal command a parallel subtest" conflicts with the non-goal "no change to what any case asserts". `TestPortHostRefusal` builds one `host` repository before the loop and, after each command, asserts `git status --short --ignored` is empty there (`z-nile/go/internal/porttest/port_golden_test.go:938-955`). If the subtests run in parallel on that repository, one command's write can fail a sibling's assertion or be attributed to it, so "`zn <name>` wrote in a host repository" no longer proves anything about `<name>`. The Solution must give each parallel subtest its own host copy (as f0615's design already assumes: "each refusal command a subtest on its own host copy"), or keep the command subtests serial with a `// serial:` reason.

## Verdict

revise
