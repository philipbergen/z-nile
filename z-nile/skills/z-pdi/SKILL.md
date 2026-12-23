---
name: z-pdi
description: Record a hunch as a Pre-Design Investigation (`<root>/pdis/PNNNN/`), gather read-only evidence into `report.md`, verify write isolation with `./zn pdi check`, and either promote it into a `z-idea` issue or close it outside the backlog.
---

# Pre-Design Investigation (`z-pdi`)

A PDI records a raw hunch, question, or concern outside the backlog (`<root>/pdis/<P-id>/`) so it can be investigated read-only before deciding whether it deserves an issue.

## Rules
- **Write isolation**: a PDI changes no repository code, configuration, or existing issue. Its only repository writes are inside its own folder `<root>/pdis/<P-id>/`, verified by `./zn pdi check <P-id>`.
- **Offline and local**: all `./zn pdi` subcommands read local git refs only and never fetch automatically.
- **Outside the backlog**: PDIs are excluded from `./zn list`, `./zn audit`, and rework counts.

## Workflow
1. In a worktree (never the main checkout), create the PDI folder:
   `./zn pdi new <slug> [--project <name>] [--title "<t>"] [--hunch "<text>"]`
2. Scaffold the evidence report:
   `./zn pdi report <P-id> --template`
3. Perform read-only investigation (measurements, code inspection, logs, web research & prior art) and fill every required section of `<root>/pdis/<P-id>/report.md`:
   - `## Scope`
   - `## Findings`
     - `### Measurements`
     - `### Code inspection`
     - `### Logs`
     - `### Web research & prior art`
   - `## Recommendation`
4. Validate the report and move the PDI to `reported`:
   `./zn pdi report <P-id>` (or `./zn pdi report <P-id> --file <path>`)
5. Check write isolation and schema:
   `./zn pdi check <P-id> [--base <ref>]`
6. Decide the outcome:
   - Promote to a `z-idea` issue linking the report: `./zn pdi promote <P-id> [--type <f|d|c>] [--slug <slug>] [--issue <id>]`
   - Close outside the backlog: `./zn pdi close <P-id> --reason "<single-line why>"`

Read-only inspection commands (`./zn pdi list`, `./zn pdi show <P-id>`, `./zn pdi check <P-id>`, `./zn pdi --help`) run anywhere, including the main checkout.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
