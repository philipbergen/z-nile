# Harvest: c0524

- design-review-001 F1 (erred z-design): z-design/skill-edits-meet-the-docs-pins
- design-review-001 F2 (erred zz-test, upstream z-design): one-off: cachepaths.ALLOWED backs SHARED_BY_DESIGN and TOP_FILES and must extend to Go and root zn when engine Luau is deleted
- design-review-001 F3 (erred z-design): one-off: removing ./zn install routing requires runInstall to rebuild from origin/main when !assets.HasEmbedded() while preserving offline release installs
- design-review-001 F4 (erred z-design): one-off: replacing ./zn checkout anchoring with ZN_LAUNCHER_TOP while preserving work sibling-worktree, callerCwd, and standalone isolation
- design-review-001 F5 (erred z-design): one-off: minimal .cache/ runner fixtures omit zn and z-nile/go/ and need ZN_PREBUILT_ZN fallback plus pre-zn go_status check in z-nile/check.sh
- design-review-001 F6 (erred zz-arch, upstream z-design): one-off: new plumbing subcommands (replace-file, reach-check) must handle --help/-- and join wantsFrontDoor=false and zz-rules command lists
- design-review-001 F7 (erred zz-test, upstream z-design): one-off: check.sh Go test runs must copy z-nile/go into isolated .cache/ under ./zn run, and working-tree znbuild.sh must stage in mktemp -d without writing to checkout
- design-review-001 F8 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
- design-review-001 F9 (erred zz-arch, upstream z-design): one-off: ./zn find -newer needs -type d for deleted .go files and gobuild.sh needs order-independent --auto/--cmd plus CGO_ENABLED=0 -buildvcs=false
- design-review-001 F10 (erred z-design): one-off: chore Existing work audit must check .trackers/*/issues/active/ and prepared backlog items importing deleted Luau/Perl modules
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: cachepaths.sharedDirs must match Go filepath.Join(".cache", "<dir>") with strict DIR_DELIM and c0077/cache-paths.spec.luau must allow root zn key
- design-review-002 F2 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-002 F3 (erred z-design): one-off: tests/run.luau has both cached and uncached pre-jail paths and single-file in-process jailed runs, and f0480/znlib must clear ZN_PREBUILT_ZN
- design-review-003 F1 (erred z-design, upstream zz-review): one-off: checkout ./zn live/app must port zn:77-155 znlive launcher in cmd/zn/live_launcher.go when !assets.HasEmbedded() while keeping standalone livecmd in-process
