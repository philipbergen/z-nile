---
title: A check must not pass because it found nothing
when: both
tags: [coverage, exit-codes]
check: Can this check pass because it found nothing to check, and does "not found" differ from "checked and clean"? Does a baseline on a fresh or unchanged tree select an empty affected set and therefore prove nothing; what existing full or CI result establishes that baseline instead? Does any nested `node --test` child subprocess strip `NODE_TEST_CONTEXT` and assert non-zero passed tests in its output?
---
A coverage or validation check that treats "nothing found" as success passes when its input is wrong: a missing folder, a mistyped id, or a reader that skips a location. Make "not found" an error, or a different outcome from "checked, clean", and test both.

**Why:** R0040 design review 1 (F1): `lessons --uncovered R0040` printed `no reviews` and exited 0 for an item the reader never found, so the acceptance check on the raft's own harvest could pass with no harvest at all.

**How to apply:** for every check that can find zero things, write a spec case that names something that does not exist, and assert it fails or says so.

A check that loops over a list it computes (roots, items, files) must also fail when the list is empty or the command that computes it fails: c0115's AC14 looped over `lune run z-nile/roots` in a process substitution, so a failing command gave an empty loop and a pass. Count what the loop read, and fail on zero.

A scan whose operand stops holding what it scanned passes silently: after c0115 made `.claude/skills/<name>` links, the finished absence checks' `grep -r … ../.claude/skills` found nothing, because `grep -r` doesn't follow links (c0115 design review 010 F3). When a move changes what a path holds, rerun each absence check with a planted phrase, and see it go red.
The same holds through a variable: c0084's `grep -rnF -- "--time 0" "$S"`, with `S=../.claude/skills`, also went vacuous, and a rule for literal operands missed it (design review 011 F3). Scan for the mechanism (a recursive grep whose operand resolves to the links), not for one spelling of it.
And through a trailing slash or a glob: BSD grep follows no link, not even one named on the command line, so `grep -r x ../.claude/skills/` and `…/skills/*` find nothing too (design review 012 F2). Match the operand by what follows the folder (an optional `/`, then a non-name character), not by a list of spellings.

A cleanup rule needs a case whose outcome differs without it (c0117 design review 009 F3): pin "remove the stale file" and "move the failed attempt's file aside" with a next writer that writes nothing. A case where a later write overwrites the leftover can't fail, so the stale removal and a copy-instead-of-move both survived it.

c0137 design review 001 F1: fixing a vacuous check also guards the mechanism that hid it. Four finished greps ended `|| true`, which swallowed grep's exit 2 when c0120's move took their `.claude` operand away; giving them the right folders but keeping `|| true` would let the next move do the same unseen. Check: after the fix, does removing one operand folder turn some check red?

c0134 design review 003 F1: `diff <(a) <(b)` ignores both commands' status, so two producers that fail print nothing and compare equal: a check of "unchanged" passed with its helper script missing. Write each compared text with its producer's status checked (to a file, or `x=$(…) || fail`), then compare. Check: is every producer of a compared text's exit status checked?

R0053 code review 001 F1, F2: a unit case named "cached for the same holes, and rebuilt for others" never built another, so a cache that never refreshed passed it; a Touch case computed its expected zone with the rule under test, and a "same seed, same marks" case had no seed that differs. Each clause of a case's name needs an assertion that a mutant of that clause alone turns red, and an expected value is a literal, never the rule recomputed. Check: for each clause of the case's name, which mutant fails this case on its own, without the acceptance specs?

c0276 design review 005 F1: failure cases that all wrote the same output file read each other's page, so a build that wrote nothing passed. A case that asserts a command wrote a file starts with that file absent, or uses a path no other case writes, and asserts content only this run could produce. Check: if this command wrote nothing, would the file this case reads still satisfy it?

**Note** (R0100 design review 002 F5): a phrase an RC or AC pins to prove new text exists must be absent from `origin/main`'s file. RC5's `with no raft` was already in main's z-work step 6. Ask: does `git show origin/main:<file> | grep -cF -e <phrase>` print 0 for every phrase the check pins?

**Note** (R0103 code review 001 F2): a case asserting "no S claim" looped over the claims, so a derivation that returned no claims at all passed. A negative assertion over a list also asserts the list's exact contents. Check: if every item vanished, would this loop still pass?

**Note** (c0252 prep, 2026-11-16): a case meant to tell two implementations apart must be shown to fail for the wrong one before it is trusted. c0252's first case for "the base's engine lands, not the stack's own `zn`" passed with either engine, and its mutant M53 survived. A second case, in which a layer rewords its own bind message, killed it.

**Note** (c0253 prep, 2026-11-16): an assertion on a log line that another code path also prints proves nothing. c0253's beat case matched "dispatch: beat", which the dispatcher printed whether or not the worker's own beat ran. Make the path under test print what it did, and assert that line.

**Note** (c0254 design refute 001): a mutation run that names its killing case by a fragment of the case name reports "survived" when the fragment matches no case, which reads as a weak spec. Make the runner say "no case matched" apart from "survived", and check every survivor's fragment before fixing the spec.

**Note** (c0178 design review 005 F11, 2026-11-24): AC3 compared a cold base round with a warm head round (the base's smaller CPU against the head's larger, no margin), never read the base's status (missing base results made the lost-cases list empty), pinned `BASE=5e8f5eaa4` in a sequestered file, and set no starting `.cache`. Check: if the base run fails or yields no passed set, does the check fail, and are both sides measured under the same conditions with a margin for the measured spread?

**Note** (c0462): the runner now fails a case with zero assertions; review still catches greps that find nothing, `|| true`, `diff <(a) <(b)`, assertions that cannot fail, and cases that read each other's output.

**Note** (f0567 design review 003 F1, 2026-12-14): spawning `node --test <child>` inside a `node --test` suite inherits `NODE_TEST_CONTEXT`, causing Node v22 to print a recursive-run warning and exit `0` with empty stdout without executing the child file. Strip `NODE_TEST_CONTEXT` from the child env and assert `/^(?:#|ℹ) pass [1-9]/m` on stdout.
