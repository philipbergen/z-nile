---
title: What an unjailed process reads from a folder specs can write is untrusted input
when: both
tags: [jail, untrusted-input, sql]
check: For each file an unjailed process reads back from a jailed-writable .cache or scratch folder, is every parent and target Lstat-verified non-symlink, opened O_NOFOLLOW|O_NONBLOCK as a regular file under a byte cap, field-type-checked, and kept out of raw SQL or shell interpolation?
---
A jail denies a spec every write outside `.cache`, but `.cache` is writable, so a file there is whatever the spec wrote.

**Why:** R0081 code review 003 F1: a spec overwrote a sibling worker's results part; `upsertSql` put the record's `seconds` into SQL unquoted, and the unjailed orchestrator ran `ATTACH` and created a database file at the clone's root.

**How to apply:** validate each record field by field, accept a part only if it names its own file, and format numbers (`%d`, `%.6f`) before they reach SQL.

**Note** (c0178 design review 005 F19, 2026-11-24): the carry-out copied `spec-durations.tsv` and the results file out of a folder specs write, by an unjailed process, so a link below the top level, a FIFO or an 8 GiB file would be copied; the volume steps had no time limit, and the device was read from `diskutil list` text. Check: does the top process copy only a regular file under a size limit, opened without following links, and run each external tool under a limit with a plist reading?

**Note** (f0616 design review 001 F3, 2026-12-15): unjailed `znlive serve` planned to read `<reqDir>/guard/opened.log` from jailed-writable worker scratch via plain `os.ReadFile`, which would follow a spec-planted symlink to host secrets or hang on a FIFO. Always `Lstat` parent dirs and target, open with `O_RDONLY|O_NOFOLLOW|O_NONBLOCK`, `fstat` `IsRegular()`, cap bytes read, and fail closed without leaking targets.
