# Idea review 001

## Findings

- F1: Problem 1 and Solution 1 do not match in scope: Problem 1 cites status updates as a cause of main-branch churn, but Solution 1 omits status updates and adds worker heartbeats without any problem statement motivating them.
- F2: The idea bundles two independent problems—write-path commit churn/push contention on `main` and read-path re-parsing of tracker items—making the solution larger than the smallest change needed to solve either one.
- F3: Problem 2 embeds a prescribed solution ("instead of reading from a live index") instead of stating an observable, falsifiable symptom, and Solution 2 commits to a "live index" and a `<5 ms` target without showing why a smaller mechanism (such as a hash-invalidated on-disk cache) is insufficient.
- F4: Key claims are not cleanly falsifiable as written: "frequent push contention" has no threshold, "synchronized asynchronously" does not name the storage/sync boundary or staleness bound, and "respond in under 5 milliseconds" does not distinguish in-process query time from end-to-end CLI invocation or web request latency.

## Verdict

revise
