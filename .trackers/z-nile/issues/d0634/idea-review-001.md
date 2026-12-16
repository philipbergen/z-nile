# Idea review 001

## Findings

- F1: Solution 1 is not the smallest fix: if live-daemon autostart refuses to spawn test binaries and macOS tooling bypasses the git shim, also adding per-suite daemon opt-outs and teaching the orphan reaper to kill license-check processes layers redundant mechanisms on top of the root-cause fixes.
- F2: "test suites opt out of unintended daemon startup" is not cleanly verifiable as true or false because it does not specify which suites are covered or what distinguishes intended from unintended startup.

## Verdict

revise
