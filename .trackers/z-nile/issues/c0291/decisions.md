# decisions

## D1 | design | 2026-12-25 | Separate note files instead of union merge
- Trigger: choice
- Choice: Store each note as <skills folder>/<skill>/lessons/<slug>/<YYYY-MM-DD>-<label>.md and compose in ascending name order.
- Alternatives: 1. .gitattributes lessons/*.md merge=union; 2. custom git merge driver; 3. engine-side conflict resolver
- Pros: Works cleanly across git merge, merge-tree, and GitHub with zero config; rule and check: edits still conflict; matches dream/lessons.go.
- Cons: Leaves 94 older appended paragraphs in place; adds notes-folder loading and validation rules.
- Ref: none

## D2 | design | 2026-12-25 | Narrow dispatch.IsLesson to kebab slugs and note shapes
- Trigger: choice
- Choice: Allow only slug-shaped lesson files and YYYY-MM-DD-kebab note files one directory below lessons/ with zero new imports.
- Alternatives: 1. Allow any lessons/*/*.md; 2. Import internal/cmd/lessons from internal/dispatch
- Pros: Fails closed at prep/raft gates before bad names or CLAUDE.md/AGENTS.md reach main; keeps dispatch acyclic; all 409 existing lessons already match.
- Cons: Misnamed notes fail with the generic outside-skill-lessons message until lessons --check runs.
- Ref: none
