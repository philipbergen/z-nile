# Trace: R0502

Commit: afcf27f59ba40427c69ec2216ba410a8ad430eaa

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0450:P1: There is no way to close a ticket whose code is already on main: sixteen hand-built z-nile tickets (f0420 to f0437, f0450, c0435, c0436, c0179, c0178, d0434, d0426) cannot reach done with a trace that cites their merged code. | .trackers/z-nile/issues/active/f0450/f0450.md:60 | .trackers/z-nile/issues/active/f0450/check.sh:85 | z-nile/go/internal/trackerfmt/closing.go:27, z-nile/go/internal/cmd/trace/trace.go:1456, z-nile/go/internal/cmd/done/closing.go:19 |
| f0450:AC1: A raft is a closing raft iff its raft file has a `Closes:` line listing one or more commits; `./zn ready` accepts when all `Closes:` commits are on `origin/main` and refuses an off-main, unresolvable, empty, duplicate, or malformed `Closes:` line. | .trackers/z-nile/issues/active/f0450/f0450.md:70 | .trackers/z-nile/issues/active/f0450/check.sh:83 | z-nile/go/internal/trackerfmt/closing.go:27, z-nile/go/internal/cmd/deliveryutil/closing.go:155, z-nile/go/internal/cmd/ready/closing.go:11, z-nile/go/internal/cmd/ready/ready.go:473 |
| f0450:AC2: `./zn ready` refuses a closing raft whose `Closes:` line omits any commit on `origin/main` that changed a source file and whose subject begins with a member ticket's id followed by `:` or a space, while ignoring non-source commits and non-prefix subject matches. | .trackers/z-nile/issues/active/f0450/f0450.md:192 | .trackers/z-nile/issues/active/f0450/check.sh:84 | z-nile/go/internal/trackerfmt/closing.go:210, z-nile/go/internal/cmd/deliveryutil/closing.go:94, z-nile/go/internal/cmd/deliveryutil/closing.go:155, z-nile/go/internal/cmd/ready/closing.go:11, z-nile/go/internal/cmd/work/workread.go:942 |
| f0450:AC3: In a closing raft, `./zn trace` and `./zn trace --check` include every source file changed by any `Closes:` commit in the changed-source set, accept code cells citing those files at the stack's head, and reject citations missing at head or outside the union of stack and `Closes:` changed source files. | .trackers/z-nile/issues/active/f0450/f0450.md:202 | .trackers/z-nile/issues/active/f0450/check.sh:85 | z-nile/go/internal/cmd/trace/trace.go:1456, z-nile/go/internal/cmd/trace/trace.go:1559, z-nile/go/internal/cmd/trace/trace.go:1650 |
| f0450:AC4: `./zn trace --check` fails any code cell of a closing raft whose value is `none`, including when the stack itself changed no source file. | .trackers/z-nile/issues/active/f0450/f0450.md:207 | .trackers/z-nile/issues/active/f0450/check.sh:86 | z-nile/go/internal/cmd/trace/trace.go:114, z-nile/go/internal/cmd/trace/trace.go:1033, z-nile/go/internal/cmd/trace/trace.go:1687 |
| f0450:AC5: In a closing raft, the review briefs produced for code review (`dispatch --mode code` and `work next`) and final review (`dispatch --mode final` and `work next`) include the diff of every commit on the raft's `Closes:` line. | .trackers/z-nile/issues/active/f0450/f0450.md:211 | .trackers/z-nile/issues/active/f0450/check.sh:87 | z-nile/go/internal/dispatch/prompt.go:70, z-nile/go/internal/cmd/dispatch/step.go:570, z-nile/go/internal/cmd/deliveryutil/closing.go:215, z-nile/go/internal/cmd/work/workread.go:806, z-nile/go/internal/cmd/work/work.go:597, z-nile/go/internal/cmd/work/work.go:617 |
| f0450:AC6: `./zn done` refuses a closing raft unless the `Read:` line of its last code-review file (when present, or required for a `risk: risky` member on a `layers: reviewed` raft) and the `Read:` line of its last final-review file each list every `Closes:` commit, and accepts it when all checked `Read:` lines cover every `Closes:` commit. | .trackers/z-nile/issues/active/f0450/f0450.md:218 | .trackers/z-nile/issues/active/f0450/check.sh:88 | z-nile/go/internal/trackerfmt/closing.go:32, z-nile/go/internal/trackerfmt/closing.go:223, z-nile/go/internal/cmd/done/closing.go:19, z-nile/go/internal/cmd/done/done.go:318 |
| f0450:AC7: `./zn audit` validates `Split:` lines symmetrically for 2-way and 3-way splits and reports an error for asymmetric peer lists, missing target tickets, duplicate IDs, malformed tokens, or self-references. | .trackers/z-nile/issues/active/f0450/f0450.md:229 | .trackers/z-nile/issues/active/f0450/check.sh:89 | z-nile/go/internal/trackerfmt/closing.go:37, z-nile/go/internal/cmd/audit/split.go:118, z-nile/go/internal/cmd/audit/audit.go:780 |
| f0450:AC8: `./zn audit` reports an error for a split unless each `## Solution` sentence from the pre-split original ticket appears on exactly one ticket of the split, or appears on several tickets each carrying a `Scope decision (user, ...)` line quoting that sentence. | .trackers/z-nile/issues/active/f0450/f0450.md:233 | .trackers/z-nile/issues/active/f0450/check.sh:90 | z-nile/go/internal/trackerfmt/closing.go:463, z-nile/go/internal/trackerfmt/closing.go:482, z-nile/go/internal/cmd/audit/split.go:20, z-nile/go/internal/cmd/audit/split.go:66, z-nile/go/internal/cmd/audit/split.go:207, z-nile/go/internal/cmd/audit/source.go:330, z-nile/go/internal/cmd/audit/audit.go:93 |
| f0450:AC9: Appending `G<n> moved to <id>` to `guesses.md` leaves the original guess line intact (preserved by `AppendGuess` and allowed by `GuessesExtends`), omits the moved guess from the original's approval walk, and causes `./zn audit` to report an error when the target ticket holds no guess with matching Open and Chose text. | .trackers/z-nile/issues/active/f0450/f0450.md:239 | .trackers/z-nile/issues/active/f0450/check.sh:91 | z-nile/go/internal/trackerfmt/contract.go:132, z-nile/go/internal/trackerfmt/contract.go:220, z-nile/go/internal/trackerfmt/closing.go:580, z-nile/go/internal/cmd/deliveryutil/guesscheck.go:70, z-nile/go/internal/cmd/approve/gather.go:217, z-nile/go/internal/cmd/audit/source.go:344, z-nile/go/internal/cmd/audit/split.go:236 |
| f0450:AC10: `./zn done` refuses a closing raft holding a ticket with a `Split:` line unless that ticket has a `Scope decision (user, ...)` line naming every ticket id of its split, and accepts it when present. | .trackers/z-nile/issues/active/f0450/f0450.md:227 | .trackers/z-nile/issues/active/f0450/check.sh:92 | z-nile/go/internal/trackerfmt/closing.go:560, z-nile/go/internal/cmd/done/closing.go:102, z-nile/go/internal/cmd/done/done.go:318 |
| f0450:AC11: `acceptance/` contains no `.luau` files, `gofmt -l` is empty on touched Go packages, `go vet ./...` and `cmd/sigguard` pass, and unit tests for touched packages pass under `pickman_signal_jail`. | .trackers/z-nile/issues/active/f0450/f0450.md:62 | .trackers/z-nile/issues/active/f0450/check.sh:93 | z-nile/go/internal/trackerfmt/closing_test.go:11, z-nile/go/internal/cmd/audit/split_test.go:12, z-nile/go/internal/cmd/audit/split_test.go:81, z-nile/go/internal/cmd/done/closing_test.go:13, z-nile/go/internal/cmd/trustfacts/trustfacts_test.go:11, z-nile/go/internal/cmd/work/closing_test.go:8, z-nile/go/internal/trackerindex/closing_test.go:9 |
| f0450:AC12: none | .trackers/z-nile/issues/active/f0450/f0450.md:381 | .trackers/z-nile/issues/active/f0450/check.sh:93 | z-nile/go/internal/trackerfmt/closing.go:27 |
| f0450:AC13: none | .trackers/z-nile/issues/active/f0450/f0450.md:384 | .trackers/z-nile/issues/active/f0450/check.sh:93 | z-nile/go/internal/trackerfmt/closing.go:27 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/gather.go | f0450:AC9 |
| z-nile/go/internal/cmd/approve/land.go | f0450:AC9 |
| z-nile/go/internal/cmd/approve/place.go | f0450:AC9 |
| z-nile/go/internal/cmd/audit/audit.go | f0450:AC7, f0450:AC8, f0450:AC9 |
| z-nile/go/internal/cmd/audit/source.go | f0450:AC8, f0450:AC9 |
| z-nile/go/internal/cmd/audit/split.go | f0450:AC7, f0450:AC8, f0450:AC9 |
| z-nile/go/internal/cmd/audit/split_test.go | f0450:AC8, f0450:AC9, f0450:AC11 |
| z-nile/go/internal/cmd/deliveryutil/closing.go | f0450:AC1, f0450:AC2, f0450:AC5, f0450:AC6 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | f0450:AC9 |
| z-nile/go/internal/cmd/dispatch/step.go | f0450:AC5 |
| z-nile/go/internal/cmd/done/closing.go | f0450:P1, f0450:AC6, f0450:AC10 |
| z-nile/go/internal/cmd/done/closing_test.go | f0450:AC10, f0450:AC11 |
| z-nile/go/internal/cmd/done/done.go | f0450:AC6, f0450:AC9, f0450:AC10 |
| z-nile/go/internal/cmd/land/scope.go | f0450:AC9 |
| z-nile/go/internal/cmd/query/guesses.go | f0450:AC9 |
| z-nile/go/internal/cmd/ready/closing.go | f0450:AC1, f0450:AC2 |
| z-nile/go/internal/cmd/ready/ready.go | f0450:AC1, f0450:AC2 |
| z-nile/go/internal/cmd/trace/trace.go | f0450:P1, f0450:AC3, f0450:AC4 |
| z-nile/go/internal/cmd/trustfacts/trustfacts.go | f0450:AC9 |
| z-nile/go/internal/cmd/trustfacts/trustfacts_test.go | f0450:AC9, f0450:AC11 |
| z-nile/go/internal/cmd/work/closing_test.go | f0450:AC5, f0450:AC11 |
| z-nile/go/internal/cmd/work/work.go | f0450:AC5 |
| z-nile/go/internal/cmd/work/workread.go | f0450:AC1, f0450:AC2, f0450:AC5, f0450:AC9 |
| z-nile/go/internal/dispatch/prompt.go | f0450:AC5 |
| z-nile/go/internal/trackerfmt/closing.go | f0450:P1, f0450:AC1, f0450:AC2, f0450:AC6, f0450:AC7, f0450:AC8, f0450:AC9, f0450:AC10, f0450:AC12, f0450:AC13 |
| z-nile/go/internal/trackerfmt/closing_test.go | f0450:AC1, f0450:AC2, f0450:AC6, f0450:AC7, f0450:AC8, f0450:AC9, f0450:AC10, f0450:AC11 |
| z-nile/go/internal/trackerfmt/contract.go | f0450:AC9 |
| z-nile/go/internal/trackerindex/closing_test.go | f0450:AC9, f0450:AC11 |
| z-nile/go/internal/trackerindex/index.go | f0450:AC9 |
