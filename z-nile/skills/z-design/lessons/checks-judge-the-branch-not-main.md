---
title: A check judges what the branch changed, never what main must still hold
when: design
tags: [check-sh, acceptance, promoted-copies, main]
check: Does any line of this check.sh assert something about files the branch may not touch (two copies still equal, a file still as it was), which a landing elsewhere can make false while this branch changes nothing? Does it assert only the branch's own diff (no change under those folders) instead, and leave the state of main to the specs that own it?
---
f0643's AC5 asked both that the branch change nothing under `z-nile/go/internal/porttest` or `z-nile/tests/acceptance/c0594`, and that each of porttest's three test files still equal its promoted copy. f0618 then landed a change to `porttest/port_golden_test.go` without its c0594 copy, and AC5 went red on a branch that touches neither folder: no change this raft may make can turn it green.

**Why:** R0341, 2026-12-19: the restacked tip passed AC1 to AC4; AC5 failed with `port_golden_test.go differs from its promoted copy`, and the escalation went to the owner.

**How to apply:** for a Non-goal "leave X alone", check the branch's diff against its merge base. Leave "X is still consistent" to the specs and checks that own X (here c0594's and c0644's), where a landing that breaks it is caught.
