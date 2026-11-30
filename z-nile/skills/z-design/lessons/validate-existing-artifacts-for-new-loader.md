---
title: Validate existing repository artifacts when exposing them to a stricter tool loader
when: design
tags: [validation, loader, parity, yaml, manifest]
check: Did prep run the target tool's validator or loader across all existing repository files the new manifest exposes, not just the new files added by the ticket?
---
When a design wires existing repository files into a new harness or tool manifest (such as exposing every `*/skills` folder through `.agents/skills.json`), a stricter loader can silently skip existing files whose syntax the old harness tolerated.

**Why:** R0208 / f0475 (2026-11-30, `final-review-001` F1): prep validated newly created `.agents/agents/verifier.md` with `agy plugin validate --strict`, but did not run it across existing `*/skills` folders. `z-nile/skills/z-code/SKILL.md:3` started an unquoted `description:` scalar with a backtick (a YAML 1.2 reserved indicator), so Antigravity silently skipped `z-code` (loading 27 of 28 skills) while `./zn skills --check` and `./zn doctor --parity` reported all 28 skills `ok`.

**How to apply:** In prep, run the target tool's strict validator or loader across every existing file the new manifest exposes, fix any pre-existing syntax defects in scope, and mirror the loader's syntax constraints in the repository's pure offline parity check (without breaking minimal synthetic test stubs).
