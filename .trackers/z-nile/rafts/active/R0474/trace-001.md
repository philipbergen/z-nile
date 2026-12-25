# Trace: R0474

Commit: f47b5f053249f8b5d683c3523fa5035ff330376b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0667:P1: Real blocking questions that surface during implementation (`z-run` / `zz-execute` / `final-review`) are answered ad hoc to unblock the raft and then forgotten—never attributed back to the `z-idea` or `z-design` phase that missed them, so the same blind spots keep escaping into build time. | .trackers/z-nile/issues/active/c0667/c0667.md:29 | .trackers/z-nile/issues/active/c0667/check.sh:51 | none |
| c0667:S1: Go only, no Luau: update `z-nile/skills/zz-execute/SKILL.md` and `z-nile/skills/zz-rules/SKILL.md` so each answered real execution-phase `questions.md` / `## Open to the human` entry carries `Escape: z-idea / z-design / zz-execute / host` and is harvested into the raft's existing `harvest.md` as `- questions.md Q<n> (erred <phase>, upstream <...>): <lesson id or one-off: why>` for `./zn lessons` and `f0533` (nightly dream) to aggregate; pinned by a Go unit test. | .trackers/z-nile/issues/active/c0667/c0667.md:32 | .trackers/z-nile/issues/active/c0667/check.sh:57 | none |
| c0667:AC1: `lessons.ParseHarvest` parses `- questions.md Q<n> (erred <phase>[, upstream <skill>]): <lesson id or one-off: why>` (including `host`, `none`, and ungrouped entries), `Sources` emits `<item> questions.md Q<n>` sorted numerically (`Q2` before `Q10`), `Uncovered` ignores `questions.md`, `Unattributed` reports ungrouped `questions.md Q<n>`, and `ParseHarvest` rejects mismatched refs (`questions.md F1`, `design-review-001 Q1`) and duplicate `questions.md Q1` entries. | .trackers/z-nile/issues/active/c0667/c0667.md:33 | .trackers/z-nile/issues/active/c0667/check.sh:51 | none |
| c0667:AC2: `lessons.Check` validates `questions.md Q<n>` entries without requiring a `questions.md` file in the item folder, accepts `z-idea`, `z-design`, `zz-execute`, `host`, and `none` in `erred`, refuses ungrouped `questions.md Q<n>`, `upstream: host`, `erred host` naming a lesson without upstream or naming a `host/` lesson, `erred host` on review findings and notes, `erred none` with upstream or lessons, and `when: build` lessons for design steps, and accepts `recurs: <item> questions.md Q<n>` targeting a one-off `questions.md` entry in another item. | .trackers/z-nile/issues/active/c0667/c0667.md:35 | .trackers/z-nile/issues/active/c0667/check.sh:53 | none |
| c0667:AC3: `z-nile/skills/zz-execute/SKILL.md` and `z-nile/skills/zz-rules/SKILL.md` document `Escape: z-idea / z-design / zz-execute / host / none` on answered real execution-phase `questions.md` / `## Open to the human` entries (using `none` for genuinely emergent questions and excluding clean `awaiting-approval` / `awaiting-land` exits from `f0663`) and the `- questions.md Q<n> (erred <phase>[, upstream <skill>]): <lesson id or one-off: why>` harvest format in `harvest.md`. | .trackers/z-nile/issues/active/c0667/c0667.md:37 | .trackers/z-nile/issues/active/c0667/check.sh:55 | none |
| c0667:AC4: No `.luau` file exists in `acceptance/`, `gofmt -l internal/cmd/lessons` is empty, `go vet ./internal/cmd/lessons/...` passes, and `TestQuestionsEscapeHarvest` is listed by `go test -list` and passes with all tests in `./internal/cmd/lessons/...`. | .trackers/z-nile/issues/active/c0667/c0667.md:47 | .trackers/z-nile/issues/active/c0667/check.sh:57 | none |
| c0667:AC5: none | .trackers/z-nile/issues/active/c0667/c0667.md:122 | .trackers/z-nile/issues/active/c0667/check.sh:51 | none |
| c0667:AC6: none | .trackers/z-nile/issues/active/c0667/c0667.md:125 | .trackers/z-nile/issues/active/c0667/check.sh:51 | none |

## Source files

| file | claims |
|---|---|
