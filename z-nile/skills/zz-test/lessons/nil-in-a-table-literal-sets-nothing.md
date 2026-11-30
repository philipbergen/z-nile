---
title: A nil in a table literal sets no key, so a defaults helper keeps the default
when: both
tags: [luau, specs, fixtures]
check: Does any case build its input by overriding a table of defaults with a literal such as `facts({ session = nil })`, and if so, does the helper clear the key (a sentinel such as NONE), and does the case fail when the default is left in place?
---
In Luau `{ session = nil }` has no `session` key, so a helper that copies the overrides onto defaults keeps the default value, and a case meant to cover "no session" runs the default case instead and passes for the wrong reason.

**Why:** f0459's modelguard spec checked that a terminal with no CLI and a transcript that cannot be read run as before by passing `cli = nil` and `session = nil` to its `facts` helper; both kept their defaults (agy, the right model), so the cases passed against any guard. Running the specs on a prototype showed the "cannot be read" case green with no reading at all; the prep lead found it, no review did.

**How to apply:** give the helper a sentinel (`local NONE = {}` and `f[k] = if v == NONE then nil else v`), or build such inputs whole, and check the mutant that ignores the missing value fails the case.
