# Idea review 001

## Findings

- F1: The Solution has no first-install path. The Problem says such a machine cannot "install or update" zn, but the only install route is `zn upgrade`, which is a subcommand of the binary that machine does not yet have. Either "installs" in the second Solution sentence is false, or a first-install step is missing.
- F2: "Already contains the release's commit" cannot be judged true or false on the target machine. An installed zn records only the one commit it was built from (f0480), and with no checkout there is no history to test ancestry against. The sentence does not say what the check reads, so the downgrade rule is undecidable for a binary built ahead of, or on a branch beside, the release.
- F3: "Prebuilt zn binaries" names no platform, and no non-goal fences one. f0480 leaves the Linux build to f0427, so a reader cannot tell whether a Linux machine without a checkout is covered by "a machine" in the Problem or is out of scope.

## Verdict

revise
