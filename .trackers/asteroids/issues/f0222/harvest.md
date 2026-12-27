# Harvest: f0222

- design-review-001 F1 (erred zz-test, upstream z-design): one-off: per-seat throttling and per-step coalescing rules were omitted from CockpitSession and contradicted in session.spec; fixed in C3–C4 and session.spec
- design-review-001 F2 (erred z-design): one-off: pair-mode timeout ghost ship, slot-2-readies-first softlock, and solo ready gating were unspecified; fixed in C1, C5, C6 and session.spec
- design-review-001 F3 (erred z-design): one-off: server arrival adapter skipped Wallet.arrive verdict handling and early-Ready buffering; fixed in SA1–SA6 and server.spec
- design-review-001 F4 (erred z-design): one-off: input.spec passed Pad.steer edge return instead of steer.held and omitted positive setTouchButton assertions; fixed in I2, I5, I6, CI2 and input.spec
- design-review-001 F5 (erred zz-test, upstream z-design): one-off: place.spec relied on substring regexes instead of building portal/games.project.json and behavioral adapter specs; fixed in AC7, AC10, AC11, AC12
- design-review-001 F6 (erred z-design): one-off: 2-D to 3-D camera mapping and solo cockpit flicker were underspecified; fixed in CI1–CI3 and CV1–CV4
- design-review-001 F7 (erred z-design): one-off: skipped scratch prototype verification despite f0220/f0221 prototype.patch already on origin/main; fixed by running full E8 standalone clone + E7 bench
- design-review-001 F8 (erred z-design): one-off: omitted tests/inputs.tsv, asteroids-arch Layout update, and deleted scaffold Main files from Design/Touched modules; fixed in f0222.md and place.spec
- design-review-001 F9 (erred zz-test, upstream z-design): one-off: tiling.spec missed diagonal corner tiles and snapshot.spec missed sparse/non-finite isSafe cases; fixed in T5, tiling.spec, and snapshot.spec
- design-review-001 F10 (erred asteroids-arch, upstream z-design): one-off: undeclared CockpitSession -> Pilot dep in prose and avoidable any in Snapshot.events; fixed in deps block and CockpitSnapshot types
- design-review-001 F11 (erred z-design): one-off: omitted ./zn run --time wrapper on E7 Phase 1 benchmark command; fixed in E7 and Implementation step 5
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: server/client acceptance specs pinned undocumented internal adapter shapes and invalid snapshot payload; fixed in f0222.md, server.spec, client.spec, and E8 round-2 variant
- design-review-002 F2 (erred zz-test, upstream z-design): one-off: server.spec missed active PlayerRemoving slot release, revoked-admission Heartbeat gating, and delayed vs immediate Kick; fixed in server.spec and E8 round-2
- design-review-002 F3 (erred zz-test, upstream z-design): one-off: place.spec omitted RemoteEvent assertions on portal/games.project.json Remotes folder; fixed in place.spec
- design-review-002 F4 (erred z-design): one-off: guesses.md G5 drifted from updated Rule C5 slot-agnostic wait; fixed in guesses.md
- design-review-004 F1 (erred zz-test, upstream z-design): one-off: shared env.require hijacked nested ./ and @self/ requires, noop fallback returned false instead of nil, and full @game sibling paths bypassed stub fallback; fixed with per-module resolve(fromNode, spec), nil noop returns, and Games/asteroids prefix guard
- design-review-004 F2 (erred z-design): one-off: W1 rework omitted the mandatory Producer / Consumer / Lifecycle Matrix and left Affected specs stale (missing f0568/f0187 and R0554 concurrent blast radius); fixed in f0222.md
- design-review-004 F3 (erred z-design): one-off: W1 rework edited four acceptance specs without recording a W1 stub-fixture run in Unknowns & experiments; fixed with E9 (26/26 passed)
