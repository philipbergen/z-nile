# Review 003: c0485 (design mode)
Inputs: stage `refs/zn/stage/c0485` (`base_sha` `24eec30637772a6a9946b4d8e34134b608ebea19`, main `HEAD` `7cf5a8062b42401d694890b2486e49b1977fb0a5`); `.cache/plumbing/c0485/.trackers/z-nile/issues/c0485/{c0485.md,check.sh,acceptance/path_zn_test.go,guesses.md,harvest.md,design-review-002.md,design-refute-002.md}`; `z-nile/tests/acceptance/f0627/handoff_test.go`; `.trackers/z-nile/issues/active/c0732/acceptance/raft_plan_docs_test.go`; `z-nile/go/internal/handoff/handoff.go`.

Round 2 check summary:
- Round 2 F1: closed (`allowProseRe` in `acceptance/path_zn_test.go:45` removes `says|said|names|from` and restricts the comparison alternative to bare `./zn` only; `gofmt -l` is clean; Go compilation and stub-fixture runs confirm the clean stub passes all four `TestC0485AC*` tests while all six live `./zn` invocations cited in Round 2 F1 plus negative mutants ``A `draft` from `./zn work next` ``, ``Run from `./zn` with no name at all``, ``instead of `./zn work` ``, and ``says `./zn check` `` fail `TestC0485AC2_BareZnInvocationsAndMirror`, and across all live files on `origin/main` `allowProseRe` no longer masks any live `./zn` invocation).
- Round 2 F2: closed (`z-nile/tests/acceptance/f0627/handoff_test.go` is listed on `c0485.md`'s `Overrides:` line among 77 unique declared overrides, Design step 7, Chore checklist **Overrides**, E3, and Implementation step 7 scope the edit to the three `./zn stop`/`./zn commit` needles on lines 196, 201, and 202 of `TestF0627TheTwoSentences`, and grepping `ReadFirst`/`WriteAtStop` confirms no other promoted test is affected).
- Round 2 F3: closed (`z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` is listed directly on `c0485.md`'s `Overrides:` line, all stale "cannot be placed on `Overrides:` yet" / "add to `Overrides:` once `c0732` lands" prose is removed from `c0485.md` and `guesses.md` G2, Design step 7 and Implementation step 7 match lines 81 and 119 of the active `c0732` test, and `ZN_STAGE_DIR=.cache/plumbing/c0485 ./zn check-design c0485` exits 0).
- `harvest.md`: accurately attributes and records Round 2 F1–F3.

No findings.

Verdict: approve
