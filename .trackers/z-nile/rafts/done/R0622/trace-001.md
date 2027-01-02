# Trace: R0622

Commit: 4e050e3dd0bc4382b6c721b3019e81b2b0031cae

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0516:P1: Matching lessons by path alone via `c0166` can still return dozens of weakly related lessons for a ticket, diluting reviewer attention and wasting tokens because `c0166` does not rank matched lessons by relevance or cap the non-core count. | .trackers/z-nile/issues/active/c0516/c0516.md:53-70 | .trackers/z-nile/issues/active/c0516/check.sh:47 | z-nile/go/cmd/zn/main.go:228 (and bm25.go / lessons.go / relevance.go under z-nile/go/internal/cmd/lessons/) |
| c0516:S1: Building on `c0166` (`depends_on: [c0166]`), `./zn lessons --for <id>` ranks path-matched lessons by Okapi BM25 score over tokenized terms from the ticket's `## Problem` and `## Design` sections (breaking ties deterministically by lesson ID) and returns `c0166`'s existing always-read core lessons plus the top-K highest-scoring non-core matches (default `K=15`, configurable via `--limit <K>`). | .trackers/z-nile/issues/active/c0516/c0516.md:55-86 | .trackers/z-nile/issues/active/c0516/check.sh:47 | z-nile/go/cmd/zn/main.go:228 (and bm25.go / lessons.go / relevance.go under z-nile/go/internal/cmd/lessons/) |
| c0516:AC1: `./zn lessons --for <id>` ranks path-matched non-core lessons by Okapi BM25 over the ticket's `## Problem` and `## Design` sections (ignoring `## Non-goals`), breaks equal scores deterministically by lesson ID, caps non-core matches to `15` by default and to `<K>` with `--limit <K>`, and always keeps every `c0166` core lesson even at `--limit 0` (`acceptance/bm25_test.go`). | .trackers/z-nile/issues/active/c0516/c0516.md:55-84 | .trackers/z-nile/issues/active/c0516/check.sh:47 (TestC0516AC1_BM25RankingAndCap) | z-nile/go/cmd/zn/main.go:228 (and bm25.go / lessons.go / relevance.go under z-nile/go/internal/cmd/lessons/) |
| c0516:AC2: `./zn lessons` exits 2 for `--limit` without `--for`, negative/decimal/non-integer/missing `--limit`, repeated `--limit`, or `--limit` combined with exclusive modes, and documents `--limit` in `zn lessons` usage, `zn --help`, and `zz-rules/SKILL.md` (`acceptance/bm25_test.go`). | .trackers/z-nile/issues/active/c0516/c0516.md:74-86 | .trackers/z-nile/issues/active/c0516/check.sh:48 (TestC0516AC2_LimitFlagValidationAndDocs) | z-nile/go/cmd/zn/main.go:228 (and lessons.go / zz-rules/SKILL.md) |
| c0516:AC3: none | .trackers/z-nile/issues/active/c0516/c0516.md:148-149 | .trackers/z-nile/issues/active/c0516/check.sh:50 | z-nile/go/cmd/zn/main.go:228 (no Judged criteria; placeholder derived from `### Judged` `none`) |
| c0516:AC4: none | .trackers/z-nile/issues/active/c0516/c0516.md:151-152 | .trackers/z-nile/issues/active/c0516/check.sh:50 | z-nile/go/cmd/zn/main.go:228 (no Observed criteria; placeholder derived from `### Observed` `none`) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0516:P1, c0516:S1, c0516:AC1, c0516:AC2 |
