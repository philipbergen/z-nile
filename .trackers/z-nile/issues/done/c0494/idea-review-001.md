# Idea review 001

## Findings

- F1: Solution bullet 2 ("Repeated preflight checks reuse a cached catalog when the installed CLI is unchanged and refresh it when the CLI changes") exceeds the smallest solution—neither Problem sentence mentions preflight latency—and leaves "the installed CLI is unchanged" undefined (binary mtime/path vs. version vs. remote catalog), making it hard to falsify and risking missed server-side model retirements.

## Verdict

revise
