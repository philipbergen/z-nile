# Trace: R0485

Commit: 8e06d7b35d6218995a93e25f313e466424a62a01

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0166:P1: The user, 2026-10-26: "Have reviewers read only the relevant lessons, picked by the files and areas an issue touches, instead of all of them." | c0166.md:70 | acceptance/relevant_lessons_test.go:239 (`TestAC1_RelevantLessonSelection`) | z-nile/go/internal/cmd/lessons/relevance.go:100 |
| c0166:P2: And, in the same capture: "It's an important feedback to previous efforts when a review finds an issue, that needs to go back to either the code or the design or prep prompt where the mistake was made or where the prompt was unclear. We need lessons that are actionable, searchable, and effective. They need to support high chance of success. When we hit 5 rounds that's a failure of making it clear what the goal was previously. Make each prompt so clear that 5 rounds of review is rare." | c0166.md:70 | acceptance/relevant_lessons_test.go:322 (`TestAC2_LessonsCheckActionableAndReachable`) | z-nile/go/internal/cmd/lessons/lessons.go:1966 |
| c0166:P3: Today zz-review item 10 has every design reviewer run `./zn lessons --when design --full` (about 124 lessons on 2026-10-26) and every code reviewer `--when build --full` (about 62), and ask each lesson's `check` of the draft or diff. There are 131 lesson files, and every harvest adds more, so each review pays to read them all, most have nothing to do with what the issue touches, and the checks that do apply are diluted among the rest. Rafts still reach 5 review rounds (R0039), which means the earlier prompt (capture, design, ready prompt) did not make the goal clear. | c0166.md:145 | acceptance/relevant_lessons_test.go:457 (`TestAC4_SkillsAndCheckShWiring`) | z-nile/skills/zz-review/SKILL.md:109 |
| c0166:P4: What should happen: | c0166.md:221 | acceptance/relevant_lessons_test.go:239 (`TestAC1_RelevantLessonSelection`) | z-nile/go/internal/cmd/lessons/relevance.go:100 |
| c0166:P5: (a) Each design and code reviewer reads only the lessons relevant to the files and areas the issue touches (its Touched modules or diff paths, its project, the skills it exercises), and asks only those `check`s. | c0166.md:94 | acceptance/relevant_lessons_test.go:239 (`TestAC1_RelevantLessonSelection`) | z-nile/go/internal/cmd/lessons/relevance.go:100 |
| c0166:P6: (b) Lessons are actionable (each has a concrete check question), searchable (selectable by path and area, not only by skill, phase and tag) and effective (it is measured whether a lesson stops its defect from recurring, and an ineffective one is rewritten). | c0166.md:102 | acceptance/relevant_lessons_test.go:322 (`TestAC2_LessonsCheckActionableAndReachable`) | z-nile/go/internal/cmd/metrics/lessons_sections.go:158 |
| c0166:P7: (c) A review finding goes back into the code, design or prep prompt where the mistake was made or which was unclear. c0136 owns that routing (this issue depends on it); this issue relies on it and must not leave it out. | c0166.md:57 | acceptance/relevant_lessons_test.go:373 (`TestAC3_StaleRecurrenceMaxRoundsAndMetrics`) | z-nile/go/internal/cmd/lessons/relevance.go:195 |
| c0166:P8: (d) Five review rounds is rare. A raft that reaches it is treated as a failure of the earlier prompt: it is reported, and traced to the prompt that was unclear. | c0166.md:130 | acceptance/relevant_lessons_test.go:373 (`TestAC3_StaleRecurrenceMaxRoundsAndMetrics`) | z-nile/go/internal/cmd/lessons/relevance.go:462 |
| c0166:S1: Map touched paths and areas to lessons: a `paths:` or `areas:` field on each lesson, or a tag-to-path table. | c0166.md:70 | acceptance/relevant_lessons_test.go:239 (`TestAC1_RelevantLessonSelection`) | z-nile/go/internal/lessonareas/lessonareas.go:53 |
| c0166:S2: A selector, e.g. `./zn lessons --for <id>` or `--paths <p>...`, that the review brief runs instead of the full `--when` list; a small always-read core (e.g. tags `review`, `process`). | c0166.md:124 | acceptance/relevant_lessons_test.go:239 (`TestAC1_RelevantLessonSelection`) | z-nile/go/internal/cmd/lessons/lessons.go:2065 |
| c0166:S3: `lessons --check` flags a lesson no selector can reach (so none goes unread) and one without a concrete `check:` question. | c0166.md:102 | acceptance/relevant_lessons_test.go:322 (`TestAC2_LessonsCheckActionableAndReachable`) | z-nile/go/internal/cmd/lessons/lessons.go:1185 |
| c0166:S4: zz-stats reports review rounds per raft, and lessons whose defect recurred after they existed. | c0166.md:139 | acceptance/relevant_lessons_test.go:373 (`TestAC3_StaleRecurrenceMaxRoundsAndMetrics`) | z-nile/go/internal/cmd/metrics/lessons_sections.go:17 |
| c0166:S5: A raft that reaches 5 rounds gets a note tracing which earlier prompt was unclear, harvested as a lesson for that step. | c0166.md:135 | acceptance/relevant_lessons_test.go:373 (`TestAC3_StaleRecurrenceMaxRoundsAndMetrics`) | z-nile/go/internal/cmd/lessons/relevance.go:165 |
| c0166:AC1: `./zn lessons --for <id>`, `--diff`, `--paths`, and `--mode <design/raft/final>` select relevant lessons via `paths:` frontmatter and `z-nile/lesson-areas.md` (unioning `origin/main` and working tree), isolate projects, print stderr count `lessons: <n> for <target> (<k> core)`, warn and fall back when Touched modules are empty or non-repo-relative, and refuse unsupported modes (`acceptance/relevant_lessons_test.go`). | c0166.md:221 | acceptance/relevant_lessons_test.go:239 (`TestAC1_RelevantLessonSelection`) | z-nile/go/internal/cmd/lessons/lessons.go:2065 |
| c0166:AC2: `./zn lessons --check` validates `paths:` frontmatter, `z-nile/lesson-areas.md`, reserved/unlisted tags, selector reachability, non-title-repeating `check:` questions, and the 4-word concreteness floor, while keeping fixtures without `z-nile/lesson-areas.md` green (`acceptance/relevant_lessons_test.go`). | c0166.md:222 | acceptance/relevant_lessons_test.go:322 (`TestAC2_LessonsCheckActionableAndReachable`) | z-nile/go/internal/cmd/lessons/lessons.go:1185 |
| c0166:AC3: `./zn lessons --stale` (and `--uncovered`) fail when a branch adds a later harvest source without updating the lesson's `check:` line, `./zn lessons --rounds <id>` checks design and final loops against configured `[rounds]` caps requiring a `## Prompt failure` bullet and `c0136` grouped harvest note, and `./zn metrics` prints `## Review rounds at max` and `## Lesson recurrence` (`acceptance/relevant_lessons_test.go`). | c0166.md:223 | acceptance/relevant_lessons_test.go:373 (`TestAC3_StaleRecurrenceMaxRoundsAndMetrics`) | z-nile/go/internal/cmd/metrics/lessons_sections.go:158 |
| c0166:AC4: `zz-review`, `zz-rules`, `z-design`, `z-raft`, `zz-execute`, `zz-stats`, and `z-nile/check.sh` document and wire `--for`, `--mode`, `--stale`, `--rounds`, `paths:`, and `z-nile/lesson-areas.md` while keeping `c0111`/`c0117`/`c0455`/`c0458` pins green (`acceptance/relevant_lessons_test.go`). | c0166.md:224 | acceptance/relevant_lessons_test.go:457 (`TestAC4_SkillsAndCheckShWiring`) | z-nile/check.sh:467 |
| c0166:AC5: none | not met: "no AC5 in c0166.md" | none | none |
| c0166:AC6: none | not met: "no AC6 in c0166.md" | none | none |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0166:AC4 |
| z-nile/go/cmd/zn/main.go | c0166:AC1, c0166:AC3 |
| z-nile/go/cmd/zn/wave_a3.go | c0166:AC1, c0166:AC3 |
| z-nile/go/internal/cmd/metrics/lessons_sections.go | c0166:P6, c0166:S4, c0166:AC3 |
| z-nile/go/internal/cmd/metrics/lessons_sections_test.go | c0166:P6, c0166:S4, c0166:AC3 |
| z-nile/go/internal/cmd/metrics/sections.go | c0166:S4, c0166:AC3 |
| z-nile/go/internal/lessonareas/lessonareas.go | c0166:S1, c0166:AC1, c0166:AC2 |
| z-nile/go/internal/lessonareas/lessonareas_test.go | c0166:S1, c0166:AC1, c0166:AC2 |
| z-nile/tests/lib/engine.luau | c0166:AC2, c0166:AC4 |
