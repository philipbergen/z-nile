# Trace: R0624

Commit: 80953132682bb3b9d4760f4925c35e0a13b1e412

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0517:P1: Today `./zn lessons --graduate` only counts distinct items citing a lesson in `harvest.md`, leaving maintainers with no read-only report comparing each active lesson's `harvest.md` catch citations against post-lesson shipped defects so they can distinguish effective lessons from unused or ineffective ones. | .trackers/z-nile/issues/active/c0517/c0517.md:55-92 | .trackers/z-nile/issues/active/c0517/check.sh:18 | z-nile/go/cmd/zn/wave_a3.go:74 |
| c0517:S1: Building on `c0166` (`depends_on: [c0166]`), add read-only `./zn lessons --stats` to read committed `harvest.md` citations and committed shipped defect tickets whose `created:` `YYYY-MM-DD` date is strictly after the lesson file's first git commit date and whose `### Touched modules` backticked paths match the lesson's `c0166` path metadata (counting `0` post-lesson defects when a lesson has no path metadata or a defect has no `### Touched modules`), printing one deterministic row per active lesson with `lesson_id`, `catch_citations`, `post_lesson_defects`, and status (`graduate-candidate` if `catch_citations >= 5` and `post_lesson_defects == 0`, `ineffective` if `post_lesson_defects > 0`, `unused` if both are `0`, else `active`). | .trackers/z-nile/issues/active/c0517/c0517.md:55-100 | .trackers/z-nile/issues/active/c0517/check.sh:18 | z-nile/go/cmd/zn/wave_a3.go:74, z-nile/go/cmd/zn/main.go:229 |
| c0517:AC1: `./zn lessons --stats` outputs one deterministic TSV row per active lesson (`lesson_id`, `catch_citations`, `post_lesson_defects`, `status`), classifying `ineffective` (`post_lesson_defects > 0`), `graduate-candidate` (`catch_citations >= 5` and `post_lesson_defects == 0`), `unused` (`0` and `0`), and `active` (otherwise), counting only committed shipped `done/` defects with `created:` strictly after the lesson's first commit date whose `### Touched modules` match the lesson's `c0166` path metadata and counting `0` when path metadata or `Touched modules` is absent (`acceptance/stats_test.go :: TestAC1_StatsClassifiesCommittedLessons`). | .trackers/z-nile/issues/active/c0517/c0517.md:55-92 | .trackers/z-nile/issues/active/c0517/check.sh:18 | z-nile/go/cmd/zn/wave_a3.go:74 |
| c0517:AC2: `./zn lessons --stats` ignores uncommitted working-tree edits/untracked files, modifies no files, exits 2 when combined with other flags or positional args, leaves `./zn lessons --graduate` unchanged, and documents `--stats` in `lessonsUsage`, `cmd/zn/main.go`, and `zz-rules/SKILL.md` (`acceptance/stats_test.go :: TestAC2_StatsIsolationFlagsGraduateAndDocs`). | .trackers/z-nile/issues/active/c0517/c0517.md:85-103 | .trackers/z-nile/issues/active/c0517/check.sh:19 | z-nile/go/cmd/zn/wave_a3.go:74, z-nile/go/cmd/zn/main.go:229 |
| c0517:AC3: none | .trackers/z-nile/issues/active/c0517/c0517.md:155-156 (vacuous: ### Judged is none) | .trackers/z-nile/issues/active/c0517/check.sh:18 (vacuous: no Judged criterion) | z-nile/go/cmd/zn/wave_a3.go:74 (vacuous: no Judged criterion) |
| c0517:AC4: none | .trackers/z-nile/issues/active/c0517/c0517.md:158-159 (vacuous: ### Observed is none) | .trackers/z-nile/issues/active/c0517/check.sh:19 (vacuous: no Observed criterion) | z-nile/go/cmd/zn/wave_a3.go:74 (vacuous: no Observed criterion) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0517:S1, c0517:AC2 |
| z-nile/go/cmd/zn/wave_a3.go | c0517:P1, c0517:S1, c0517:AC1, c0517:AC2, c0517:AC3, c0517:AC4 |
