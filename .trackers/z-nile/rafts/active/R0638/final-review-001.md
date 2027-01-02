# Review 001: R0638 (final mode)
Inputs: HEAD f5b8032f726b1bf50b50b27ace1a6b518745e4b3 (top finish commit c01a7d0d85db3bb0af2ea17f678482b8581bc8f5); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0638/R0638.md`, `check.sh`; `.trackers/z-nile/issues/active/f0885/f0885.md`, `check.sh`, `acceptance/f0885_test.go`, `decisions.md`, `explainer.html`, `idea-review-001.md`, `idea-refute-001.md`; `zn capture f0885`; `trace.md`; `taste.md`; `z-nile/README.md` (`## Avoid / Tried & rejected`).

### F1 [high] `applyOverlaysLocked` copies `statsFromSnap(base)` from un-overlayed `base` snapshots, silently dropping all `BusSpend` rows from `/api/stats` and forcing eager stats serialization under `idx.mu`
Where: `z-nile/go/internal/trackerindex/index.go:2803-2816` (and masked regression test `z-nile/go/internal/trackerindex/swr_test.go:360-370`)
Evidence:
- In both `fullRebuildLocked` (`z-nile/go/internal/trackerindex/index.go:2114-2130`) and `tryIncrementalRebuildLocked` (`z-nile/go/internal/trackerindex/index.go:2278-2294`), `base` / `nextBase` is built with `Key: fast` before `applyOverlaysLocked` attaches `idx.busSpend` to `out.Items` (`index.go:2715-2769`). Thus `base.Key.{MainCommitSHA,TrackerTreeSHA,SpendRefSHA} == key.{MainCommitSHA,TrackerTreeSHA,SpendRefSHA}` is already true on entry, while every item in `base.Items` has `BusSpend == nil`.
- `index.go:2806-2816` matches that condition, calls `statsFromSnap(base)` on the un-overlayed `base`, and seals `out.statsOnce` with that bus-spend-free `statsBody` and `statsETag`. Subsequent non-spend overlay rebuilds continue inheriting that same bus-spend-free payload until `SpendRefSHA` changes, and the next incremental rebuild drops `BusSpend` again.
- Verified with `go test -v -count=1 -covermode=count -coverprofile=... -run TestStatsJSONFast ./internal/trackerindex`: `index.go:2806-2814` executed `1` time during `fullRebuildLocked`, while `z-nile/go/internal/trackerindex/statsview.go:160` (`rows = it.BusSpend`) executed `0` times (`znile/internal/trackerindex/statsview.go:160.4,161.1 1 0`). `f0010`'s 500-token `BusSpend` row was completely dropped.
- `TestStatsJSONFast_DoneCountersFixesAndExplainerFromRAM` (`swr_test.go:360-370`) missed this regression only because `d0009` declares `fixes: [f0010]`, causing `stats.BuildFacts` (`z-nile/go/internal/stats/query.go:146-184`) to causally re-attribute `d0009`'s defect spend row to `TicketID: "f0010"`, which satisfied `sr.TicketID == "f0010" && sr.TokensTotal > 0` without checking `ReworkKind` or token count.
- Additionally, calling `statsFromSnap(base)` unconditionally inside `applyOverlaysLocked` forces synchronous `encodeStatsView(base)` (iterating all tickets, parsing all provenance, building `StatsFacts`, marshaling JSON, and SHA-256 hashing) while holding `idx.mu` on every rebuild even when `/api/stats` is never requested (e.g., CLI-only callers), contradicting `decisions.md` D2 and regressing rebuild latency.
Critique:
- This is a silent data-loss regression on `/api/stats` (`StatsJSON` / `StatsJSONFast`) introduced by the undocumented build-time edit in `index.go:2803-2816` (noted in Verification log as preserving stats ETag across `POST /api/stats/views` pokes).
- Tempting fixes that fail: (a) checking `if len(base.statsBody) > 0` without synchronization races with concurrent lock-free SWR `StatsJSONFast()` readers running `base.statsOnce.Do` under `-race`; (b) gating only on `base == idx.snap` while still calling `statsFromSnap(base)` still forces eager stats serialization under `idx.mu` on every live heartbeat, claim, or poke even when no client ever opened `/api/stats`.
Consequences:
- Two invariants must hold together: (1) only a snapshot that already had overlays applied (`overlaysApplied == true`, never a raw `base`/`nextBase` from `fullRebuildLocked` or `tryIncrementalRebuildLocked`) may pass cached stats forward; and (2) copying cached stats must be strictly lazy and race-free, reading only an already-computed cached value without triggering `encodeStatsView(base)`.
- When `/api/stats` has not yet been requested before a poke, `out` stays lazy (0 stats work); once `/api/stats` warms a snapshot, subsequent non-spend overlay rebuilds (such as `POST /api/stats/views` pokes) reuse the cached `(body, etag)` in O(1) without recomputing or rotating the ETag; and any change to `MainCommitSHA`, `TrackerTreeSHA`, or `SpendRefSHA` leaves `out` cold so it recomputes fresh stats including the latest `BusSpend`.
Recommendation:
- Add `overlaysApplied bool` and a race-free atomic cache pointer (e.g., `type cachedStats struct { body []byte; etag string }` with `statsCached atomic.Pointer[cachedStats]`) on `trackerindex.Snapshot`. Set `out.overlaysApplied = true` at the end of `applyOverlaysLocked`, and store into `snap.statsCached` inside `statsFromSnap`'s `snap.statsOnce.Do`.
- In `applyOverlaysLocked`, preserve cached stats only when `base.overlaysApplied && key.MainCommitSHA != "" && base.Key.MainCommitSHA == key.MainCommitSHA && base.Key.TrackerTreeSHA == key.TrackerTreeSHA && base.Key.SpendRefSHA == key.SpendRefSHA`, reading `cs := base.statsCached.Load()` (never calling `statsFromSnap(base)` eagerly) and sealing `out.statsOnce` + `out.statsCached.Store(cs)` only when `cs != nil`.
- Tighten `TestStatsJSONFast_DoneCountersFixesAndExplainerFromRAM` (`z-nile/go/internal/trackerindex/swr_test.go:360-370`) to verify `f0010`'s own `first-pass` `BusSpend` row (`sr.TicketID == "f0010" && sr.ReworkKind == stats.ReworkFirstPass && sr.TokensTotal == 500`), and add tests in `z-nile/go/internal/trackerindex/gzip_test.go` covering: (1) cold full rebuild and incremental rebuild with `BusSpend` preserve `BusSpend` in `StatsJSONFast()`, (2) a live poke when `/api/stats` has never been requested does not eagerly compute stats (`snap.statsCached.Load() == nil`), and (3) once `StatsJSONFast()` warms `snap`, a live poke preserves `statsETag` and `BusSpend` cleanly under `-race` with concurrent `StatsJSONFast()` readers.
Erred: zz-execute
Upstream: none

### F2 [medium] Multi-header `Accept-Encoding` and `If-None-Match` fields are truncated by `r.Header.Get(...)` (RFC 9110 §5.3)
Where: `z-nile/go/internal/web/etag.go:150,160,178,185,217,224`
Evidence:
- `servePreEncodedGzip` (`etag.go:150,160`), `serveFacts` (`etag.go:178,185`), and `servePreEncodedWithType` (`etag.go:217,224`) read `r.Header.Get("Accept-Encoding")` and `r.Header.Get("If-None-Match")`. In Go's `net/http`, `Header.Get` returns only the first header value and discards subsequent header lines with the same name.
- Concrete failing inputs:
  1. A request with two `Accept-Encoding` header lines (`Accept-Encoding: br` and `Accept-Encoding: gzip`, e.g., via `req.Header.Add` or an intermediate proxy) produces `r.Header.Get("Accept-Encoding") == "br"`, causing `acceptsGzip` to return `false` and serve uncompressed instead of gzip.
  2. A request with `Accept-Encoding: gzip` followed by `Accept-Encoding: gzip;q=0` produces `r.Header.Get("Accept-Encoding") == "gzip"`, causing `acceptsGzip` to return `true` and serve gzip despite the explicit `gzip;q=0` refusal.
  3. A request with two `If-None-Match` header lines where the matching ETag is on the second line misses the 304 check and returns 200.
Critique:
- RFC 9110 §5.3 specifies that multiple header field lines for list-based headers are semantically identical to joining them with `,`. Truncating to the first header breaks RFC 9110 negotiation required by Design rule 2.
- Tempting wrong fix: updating only `servePreEncodedGzip` while leaving `serveFacts` and `servePreEncodedWithType` on `r.Header.Get`, causing fallback routes to diverge from the primary path.
Consequences:
- A small zero-allocation-on-common-path helper `headerCSV(h http.Header, key string) string` (returning `""` for 0 values, `vals[0]` for 1 value, and `strings.Join(vals, ",")` for 2+ values) keeps the hot single-header path allocation-free while making all three serving helpers (`servePreEncodedGzip`, `serveFacts`, `servePreEncodedWithType`) conform uniformly to RFC 9110 §5.3.
Recommendation:
- Add `headerCSV(h http.Header, key string) string` in `z-nile/go/internal/web/etag.go` and use it for both `Accept-Encoding` and `If-None-Match` in `servePreEncodedGzip`, `serveFacts`, and `servePreEncodedWithType`.
- Add unit tests in `z-nile/go/internal/web/gzip_test.go` using `req.Header.Add` to verify multi-header `Accept-Encoding` (`["br", "gzip"]` -> 200 gzip; `["gzip", "gzip;q=0"]` -> 200 plain) and multi-header `If-None-Match` (`[`"other"`, `W/"test-1-gzip"`]` -> 304).
Erred: zz-execute
Upstream: z-design

## Checks summary (final mode + design mode audit for unreviewed `f0885`)
- **Correctness**: `ZN_PROOF_CACHE=off zn check f0885` passed 4/4 criteria; `z-nile/check.sh --project z-nile --affected` passed (`GATE PASSED (affected)`, 189.0s). Coverage inspection exposed F1 (`BusSpend` dropped in `applyOverlaysLocked`) and code inspection exposed F2 (multi-header `Accept-Encoding`/`If-None-Match`).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/z-nile/issues/active/f0885/acceptance/watch.txt` (generated by `zn finish`); `R0638/check.sh`, `f0885/check.sh`, and `f0885/acceptance/f0885_test.go` are unchanged from `origin/main`.
- **Weak tests**: F1 notes that existing `TestStatsJSONFast_DoneCountersFixesAndExplainerFromRAM` (`swr_test.go:360-370`) masked the `BusSpend` drop via `d0009`'s causal `fixes: [f0010]` re-attribution. New tests in `f0885_test.go`, `trackerindex/gzip_test.go`, `web/gzip_test.go`, and `livecmd/busindex_test.go` are deterministic, parallel (`t.Parallel()`), and cover positive and negative cases (modulo multi-header cases in F2 and `BusSpend`/laziness cases in F1).
- **Design adherence**: Matches `f0885.md` Design and `decisions.md` D1-D3 except for the build-time `applyOverlaysLocked` addition in `index.go:2803-2816` (F1). The local test/watch deviations (`units_test.go:281` and `live-cli.watch.txt`) are properly recorded in the Verification log.
- **Design mode audit (`f0885`, no prior `design-review-NNN.md`)**: Scope matches `zn capture f0885` across all 6 endpoints; Producer/Consumer/Lifecycle Matrix has all four lines concrete; E1/E3 ran bounded via `zn run`; E3 stub-fixture check recorded; `zn explain f0885` passed (`ok`, distinct Before/After inline SVGs, 17 touched modules, 3 choices, zero purple); `acceptance/f0885_test.go` has one black-box test per AC without over-pinning. Design is appropriately `normal` (no `Level:` raise needed); the multi-header omission is captured in F2 (`Upstream: z-design`).
- **Architecture rules (`zz-arch`)**: Pass. Standard library only (`compress/gzip`), pure helpers vs thin adapters, every exported identifier documented in one line, `gofmt`/`go vet` clean, acyclic dependencies, no unbounded goroutines or waits.
- **Performance**: Cache-hit serving across all 6 endpoints is zero-encode, zero-gzip, and lock-free (`SnapshotFast` + `h.statsCached`), except F1's eager `statsFromSnap(base)` inside `applyOverlaysLocked` under `idx.mu`.
- **Repository safety**: Pass. `f0885/check.sh` uses `mktemp -d "$PWD/.cache/f0885-check.XXXXXX"` with cleanup trap and `pickman_signal_jail -- go test`; `f0885_test.go` uses `t.TempDir()`, `@example.invalid` commits, strips `z-nile/bin`, and makes no writes outside `.cache` and no signal/kill calls; no guard files modified.
- **Lessons & Escapes**: Searched `zn lessons` for related patterns (none matched); `[gate] lessons_harvest = "suspended"` on `origin/main`; feature ticket with no `reworks:` and no escapes.
- **Ruling line (11a)**: Pass (no `shipped:` or `Ruled (user, ...)` lines added).
- **Bounded commands**: Pass (no unbounded scripts, probes, or loops in diff or `check.sh`).
- **Regressions & Overrides**: Pass (`Overrides: none`; audited promoted acceptance specs `d0848`, `f0446`, `f0712`, `f0745`, `f0758`, `f0815`, `f0843`, `f0871` — none broken or altered).
- **Mutants**: Suspended (`[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`).
- **Comprehension goldfish & Evidence verification**: F1 caught a late build-time addition (`index.go:2803-2816`) that broke an earlier invariant (`BusSpend` inclusion in `/api/stats` and lazy encoding); `trace.md` verified with `zn trace R0638 --check --file ...` (`ok: R0638`).
- **Code simplification**: Pass (clean shared `servePreEncodedGzip` and `EncodedPayload`; no speculative abstractions or dead code).
- **Avoid list & Taste**: Pass (checked `z-nile/README.md` Avoid entry and `taste.md`; `explainer.html` uses the warm/gold/green/teal palette with zero purple).

## Judged criteria (final mode)
none

Verdict: changes
