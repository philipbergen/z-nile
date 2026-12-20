# Trace: R0345

Commit: 6f65f197daed91b0c167b86fbd3b5dfeb49b93b2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0692:P1: Make agents eagerly advance across pipeline stages in parallel and branch off unapproved work to unblock flow | .trackers/z-nile/issues/active/c0692/c0692.md:32 | .trackers/z-nile/issues/active/c0692/check.sh:11 | none |
| c0692:AC1: `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md` define eager parallel execution with exact placement (`**Eager parallel execution:**` between `**Approval monitor on wait:**` and `**No check may ever change the real repository.**`; `## Eager parallel execution` between `## Approval monitor on wait` and ``## Headless (under `./zn dispatch`)``), direct post-approval advance (`./zn ready` + `z-code`), concurrent independent ready work during approval waits, pause boundaries (Tier 3 / required `./zn approve`), and non-goal fences (`f0512`, `c0252`, `f0602`, no self-approval, no `--check` bypass, no `./zn` tooling changes, headless `ZN_DISPATCH=1` routed to `## Headless`). | .trackers/z-nile/issues/active/c0692/c0692.md:40 | .trackers/z-nile/issues/active/c0692/check.sh:11 | none |
| c0692:AC2: All 12 existing promoted, tooling, and meta doc specs covering `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md` pass unchanged with `ZN_LUAU_SPECS=run`. | .trackers/z-nile/issues/active/c0692/c0692.md:122 | .trackers/z-nile/issues/active/c0692/check.sh:27 | none |
| c0692:AC3: none | .trackers/z-nile/issues/active/c0692/c0692.md:136 | .trackers/z-nile/issues/active/c0692/check.sh:43 | none |
| c0692:AC4: none | .trackers/z-nile/issues/active/c0692/c0692.md:139 | .trackers/z-nile/issues/active/c0692/check.sh:43 | none |

## Source files

| file | claims |
|---|---|
