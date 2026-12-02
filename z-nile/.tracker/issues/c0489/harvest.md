# Harvest: c0489

- design-review-001 F1 (erred z-design): one-off: project `.luaurc` alias resolution for `.trackers/<project>/issues/<id>/acceptance/` and `trackerstate.CONFIG` protection of `.luaurc`/`.config.luau` added to c0489 design
- design-review-001 F2 (erred zz-arch, upstream z-design): one-off: kept `watch-passed` out of `trackerstate.under`, specified exact `trackerstate.judge` tombstone transition, and added `publish.splitRoot` and `dispatcher.backstop` updates
- design-review-001 F3 (erred zz-arch, upstream z-design): one-off: specified pure `treehash.blastPaths` expanding all `.trackers/<project>/` roots so sibling tracker writes never invalidate scoped `c0488` gate skips
- design-review-001 F4 (erred z-design): one-off: tightened Go `host.Locate` against symlink/untrusted `.trackers`, reserved `next`/`watch-passed` project names, and added `cmd/zn/front.go` `projectFor` update
- design-review-001 F5 (erred z-design): z-design/finished-overrides-land-before-ready
- design-review-001 F6 (erred z-design): one-off: replaced wildcard prose in `Overrides:` with the complete `git grep` file-by-file inventory of promoted specs and helpers
- design-review-001 F7 (erred z-design): z-design/new-rules-migrate-existing-work
- design-review-001 F8 (erred z-design): z-design/spec-design-correspondence
- design-review-001 F9 (erred z-design): z-design/touched-paths-exist
- design-review-001 F10 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
- design-review-002 F1 (erred z-design, upstream zz-review): one-off: fixed `.trackers/<project>/.luaurc` `@arcade` target to `../../arcade/src/shared` and switched AC8 alias probe to `lune run` inside `f.main`
- design-review-002 F2 (erred zz-test, upstream z-design): z-design/spec-design-correspondence
- design-review-002 F3 (erred zz-review): zz-review/sequestration-reference-not-a-ref
- design-review-002 F4 (erred z-design): z-design/confirm-overrides-with-a-suite-run
- design-review-002 F5 (erred z-design): z-design/touched-paths-exist
- design-review-003 F1 (erred z-design, upstream zz-review): one-off: added `tests/run.luau` `ROOT`-relative path rewriting, `sel.affected` `--own-acceptance`, `specs.luau` path normalization, and `.trackers/z-nile/` handling in `watch.forSuite` and `watchcmd.luau`
- design-review-003 F2 (erred zz-test, upstream z-design): one-off: replaced invalid Luau alternation patterns with valid string checks, added bidirectional `M -> HEAD` sequestration walk, and verified escaped boundary-anchored line-aware `rewriteDoneCheck` across all 326 `done/**/check.sh` files (17 live files)
- design-review-003 F3 (erred zz-test, upstream z-design): z-design/spec-design-correspondence
