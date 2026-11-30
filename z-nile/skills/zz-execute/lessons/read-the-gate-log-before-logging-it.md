---
title: Read a gate's own log before logging what it showed
when: build
tags: [verification, gate, evidence]
check: Does the log of the run my Verification line names hold every stage I call green, or did the gate end at a failed stage before it ran them?
---
A gate stops at its first failed static stage (`z-nile/check.sh` exits there), so its log says nothing of the stages after it. A Verification line that calls those stages green records a fact no run showed.

**Why:** R0161 final-review-001 F4: f0459's log said the affected gate showed "every Luau spec, lint, types and `go vet` green" and only `go test ./internal/host` red; the gate had ended at its Go stage and run no spec. The specs were green, but in `./zn finish`'s watch run, which the line did not name.

**How to apply:** before writing what a gate showed, grep its log for each stage heading (`== tests`) and name the run that proved each claim; a stage the log does not hold is "not run", with the run that covers it.
