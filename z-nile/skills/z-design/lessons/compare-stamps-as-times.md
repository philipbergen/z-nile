---
title: Compare timestamps of different forms as times, not as text
when: design
tags: [time, parsing, spans]
check: Where the design compares a stamp a file writes with a span's edges, are both in the same form (precision, fraction, zone), and if not, does the comparison go through a time (sessions.unix), with a case for a stamp in the edge's own second?
---
ISO stamps compare as text only when they share one form. `2026-11-27T19:30:46Z` against `2026-11-27T19:30:46.000Z` sorts `Z` after `.`, so a step stamped in a span's first second is counted though it may have come before it, and one in the span's last second is dropped.

**Why:** f0459's agy transcript writes whole seconds, while spans arrive with milliseconds; the reader compared them as strings and the spec's edges were minutes from every step, so nothing caught it (design-review-001 F16).

**How to apply:** read the stamp form the file actually writes (a live sample), convert both sides with `sessions.unix`, say which second a whole-second stamp stands for, and add a case with a step in the span's first and last second.
