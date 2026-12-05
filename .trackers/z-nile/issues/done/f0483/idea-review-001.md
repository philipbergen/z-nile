# Idea review 001

## Findings

- F1: Problem 1's claim that `zn init` "cannot be safely run a second time" is checkable, and the code says it is false. `host.Init` checks every step before it writes, "so a second run takes none" (`z-nile/go/internal/host/init.go:29`). The walkthrough tells the person "Running init again changes nothing" (`z-nile/go/cmd/zn/init.go:36`), and a repeat run prints "zn is already set up here: nothing to do" (`z-nile/go/cmd/zn/init.go:107`). The "so" that ties this claim to "no guided choice of where the tracker lives" also does not follow from it. The second Solution bullet therefore answers a problem the idea never states truthfully: a second run is safe today, but it cannot show or change the earlier answers.

## Verdict

revise
