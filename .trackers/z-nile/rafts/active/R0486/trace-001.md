# Trace: R0486

Commit: 2aee78bb00df5c66b9624390d9f6f63e07dab300

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0291:P1: Lesson files conflict on almost every prep merge: preps append an '**Also:**' or 'Note (...)' paragraph at the end of the same lesson (z-nile/skills/*/lessons/*.md), so merging origin/main into a prep branch stops with a content conflict that is always resolved by keeping both paragraphs. On 2026-11-09 it stopped the merge gates of #257 (restated-rules-move-together.md, spec-design-correspondence.md) and #265 (spec-design-correspondence.md), each costing a hand resolution and a new 25-minute full gate. What should happen: two branches that each append notes to one lesson merge cleanly with both notes kept (for example a union merge for lesson files, or one note file per source), the merge never loses or reorders a note, './zn lessons --check' still validates the result, and a real edit to a lesson's rule or check still conflicts. | .trackers/z-nile/issues/active/c0291/c0291.md:43 | .trackers/z-nile/issues/active/c0291/check.sh:33 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC1: Distinct note files added on two branches merge cleanly (`git merge-tree --write-tree` and `git merge`) with both kept and `<slug>.md` unchanged; `zn lessons --full` returns a lesson without notes byte-for-byte and otherwise composes its file then notes in ascending name order after one blank line (adding missing trailing newlines); a word only in a note finds the lesson; `--check` passes ignoring hidden files; two edits to `check:` still conflict, and two notes of the same name conflict (`CONFLICT (add/add)`) for different texts while identical texts merge cleanly. | .trackers/z-nile/issues/active/c0291/c0291.md:54 | .trackers/z-nile/issues/active/c0291/check.sh:33 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC2: `zn lessons --check` (with `ZN_LESSONS_HARVEST=run`) passes valid notes and fails exit 1 naming every invalid state: orphan notes folder (non-empty and empty), nested subdirectory, misnamed note (`also.md`, invalid month, uppercase, doubled/trailing dash), empty/whitespace-only note, and an empty lesson body that has a valid note. | .trackers/z-nile/issues/active/c0291/c0291.md:74 | .trackers/z-nile/issues/active/c0291/check.sh:34 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC3: The prep gate (`zn land --prep` via `dispatch.IsLesson`) accepts valid lesson and note paths in `z-nile/skills/` and project `<project>/skills/`, and refuses deeper paths, non-`.md` files, instruction files (`CLAUDE.md`, `AGENTS.md`), misnamed notes (`also.md`), non-slug folders (`Upper/`), and doubled-dash labels with `"outside the issue's own folder and skill lessons"`. | .trackers/z-nile/issues/active/c0291/c0291.md:94 | .trackers/z-nile/issues/active/c0291/check.sh:35 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC4: `z-nile/skills/zz-rules/SKILL.md` states the note-file format, clean merge, `--full` output under the file's path, and staying conflicts under `Items` (`- **Lesson notes**:`), updates `## Lessons` to say a note is a file of its own in the lesson's notes folder and `"writes a new lesson only when none does"`, and no `SKILL.md` keeps `"writes a new file only when none does"`. | .trackers/z-nile/issues/active/c0291/c0291.md:117 | .trackers/z-nile/issues/active/c0291/check.sh:36 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC5: `../zn lessons --check` exits 0 on the repository tree. | .trackers/z-nile/issues/active/c0291/c0291.md:216 | .trackers/z-nile/issues/active/c0291/check.sh:37 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC6: None. | .trackers/z-nile/issues/active/c0291/c0291.md:218 | .trackers/z-nile/issues/active/c0291/check.sh:37 | z-nile/go/internal/dispatch/chain.go:166 |
| c0291:AC7: None. | .trackers/z-nile/issues/active/c0291/c0291.md:221 | .trackers/z-nile/issues/active/c0291/check.sh:37 | z-nile/go/internal/dispatch/chain.go:166 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/dispatch/chain.go | c0291:P1, c0291:AC1, c0291:AC2, c0291:AC3, c0291:AC4, c0291:AC5, c0291:AC6, c0291:AC7 |
| z-nile/go/internal/dispatch/dispatch_test.go | c0291:AC3 |
