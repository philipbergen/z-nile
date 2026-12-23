# Review 001: R0405 (final mode)
Inputs: commit 6d3a1ea9f5 (layer commit 06d7e08964), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0405/R0405.md`, `.trackers/z-nile/issues/active/c0575/c0575.md`, `guesses.md`, `check.sh`, `acceptance/fixtures_test.go`, `z-nile/go/internal/trackerfmt/contract.go`, `z-nile/tests/acceptance/c0283/approve.spec.luau`, `.trackers/z-nile/issues/f0339/f0339.md`, `taste.md`

### F1 [high] Nine of the ten specs compute a wrong `zn-contract` SHA-256 hash that does not match `trackerfmt.HashContract`
Where:
- `z-nile/tests/acceptance/f0465/pre-code-ready.spec.luau:99-137`
- `z-nile/tests/acceptance/f0465/pre-code-work.spec.luau:108-146`
- `z-nile/tests/acceptance/f0465/rework-code.spec.luau:106-141`
- `z-nile/tests/acceptance/f0465/rework-design-idea.spec.luau:112-147`
- `z-nile/tests/acceptance/f0465/rework-guards.spec.luau:89-124`
- `z-nile/tests/acceptance/c0594/port_cases_test.go:15-60` (and twin `z-nile/go/internal/porttest/port_cases_test.go:15-60`)
- `z-nile/tests/acceptance/f0512/approve_autoland_test.go:18-58`
- `z-nile/tests/acceptance/f0618/ac3_approve_test.go:17-62`
- `z-nile/tests/acceptance/f0709/batch_test.go:61-85`
Evidence: `z-nile/go/internal/trackerfmt/contract.go:215-341` defines the canonical contract hash (`BuildContract` + `HashContract`, mirrored in `z-nile/tests/acceptance/c0283/approve.spec.luau:48-99`):
1. `NormalizeContractText` converts `\r\n`/`\r` to `\n` and appends a trailing `\n` on non-empty text (never trimming whitespace).
2. `contractDesignText` joins `"## " + h + "\n" + contractBodyOf(lines, h)` for each of `Problem`, `Solution`, `Design`, `Acceptance criteria`, `Test plan` (keeping exact section lines without `TrimSpace`), then passes the joined string through `NormalizeContractText`.
3. `CanonCheckSh` normalizes `check.sh` with a trailing `\n` and replaces `/issues/active/`, `/issues/done/`, `/rafts/active/`, and `/rafts/done/` with `/issues/` or `/rafts/`.
4. `BuildContract` keys acceptance specs by their relative path under `acceptance/` (no `spec:` prefix), normalizes `guesses` and each spec with `NormalizeContractText`, keeps non-normal `risk` raw (no trailing `\n`), sorts keys in order `design`, `check.sh`, `guesses`, `risk`, then sorted spec names, and `HashContract` hashes `<name>\n<len(text)>\n<text>` chunks joined by `\n`.

Every helper in the 9 specs above diverges from this algorithm:
- The 5 `f0465/*.spec.luau` specs, `c0594/port_cases_test.go` (+ twin), `f0512/approve_autoland_test.go`, and `f0618/ac3_approve_test.go` all omit `"## " + h + "\n"` before each section body, call `TrimSpace` / `^%s+`/`%s+$` on section bodies, and strip trailing newlines (`%s+$` / `strings.TrimRight(..., " \t\r\n")`) from `design`, `check.sh`, `guesses`, and specs instead of ensuring a trailing `\n` (and only replace `/issues/active/`, omitting `/issues/done/`, `/rafts/active/`, `/rafts/done/`).
- `f0709/batch_test.go:61-76` copies its dummy `preApproval` format: it hashes the entire `doc` (including frontmatter and `Non-goals`), prefixes spec keys with `"spec:"`, and hashes `name + "=" + sha256Hex(val)` instead of `<name>\n<len>\n<text>`.
Critique: Because `f0339` has not landed yet and `c0575`'s sequestered `acceptance/fixtures_test.go` only checks static text markers (`name="zn-contract"`), `check.sh` passed even though all 9 specs write `explainer.html` files with wrong `zn-contract` digests. When `f0339` lands, `explain.CheckItem` will reject every `zn approve` call in all 9 specs as stale, defeating `c0575`'s entire goal ("so they stay green before and after `f0339`"). Simply adding `"## "` without fixing trailing-newline normalization or `CanonCheckSh` (or leaving `f0709` on `spec:`) would still mismatch `trackerfmt.HashContract`.
Consequences: Updating all 9 helpers to match `trackerfmt.BuildContract` + `trackerfmt.HashContract` byte-for-byte changes the `zn-contract` hex inside `explainer.html`, which does not change any `c0594` golden file (the goldens list the file path, not `explainer.html`'s contents), keeps `c0594`'s 4 twin pairs byte-identical, and requires verifying the computed digest against `trackerfmt.HashContract` directly (e.g. via a bounded `go test` / probe comparing against `trackerfmt.BuildContract` + `HashContract`, or reading `approval.md`'s recorded hash column from a fixture run since `zn approve` already writes `trackerfmt.HashContract` into `approval.md` on `main`!).
Recommendation: Fix `contractHash` / `*ExplainerHTML` in all 9 specs (plus add the 3 missing `CanonCheckSh` path replacements in `f0690/distributed_test.go:105` for full parity):
- In the 5 `f0465/*.spec.luau` specs, mirror `z-nile/tests/acceptance/c0283/approve.spec.luau:48-99` (exact `normalize` preserving trailing `\n`, `bodyOf` without trimming, `"## " .. h .. "\n"` prefix per heading, all 4 `CanonCheckSh` replacements, `guesses` normalized, non-normal `risk` raw).
- In `c0594/port_cases_test.go` (+ twin `z-nile/go/internal/porttest/port_cases_test.go`), `f0512/approve_autoland_test.go`, `f0618/ac3_approve_test.go`, and `f0709/batch_test.go`, implement the exact `trackerfmt.BuildContract` + `trackerfmt.HashContract` algorithm (just as `f0690/distributed_test.go:97-142` already does, plus all 4 `CanonCheckSh` replacements and non-normal `risk` handling where applicable).
- Verify with a bounded check (`./zn run --time 60 -- ...`) that for every one of the 10 specs, the `zn-contract` hex written into `explainer.html` equals `trackerfmt.HashContract(trackerfmt.BuildContract(...))` (which also equals the 3rd TSV column of `approval.md` written by `zn approve` on `main`).
Erred: zz-execute
Upstream: z-design

### F2 [high] `f0690/distributed_test.go` does not refresh `c0001/explainer.html` in `extend guesses G1+G2` before `approve c0001`
Where: `z-nile/tests/acceptance/f0690/distributed_test.go:756-764`
Evidence: `c0575.md` Design item 9 specifies: "and refresh `c0001/explainer.html` in `extend guesses G1+G2` (before `approve c0001`)." In `TestF0690AC2_EmergentItemAndSharedGuards` (`distributed_test.go:756-764`), the test overwrites `c0001/guesses.md` with G1+G2 on `R0001/1/c0001`, stages only `c0001/guesses.md`, commits `"extend guesses G1+G2"`, pushes, and immediately runs `f.runZn(f.hostB, true, nil, "approve", "c0001")` asserting exit 0. `c0001/explainer.html` is never updated with the G1+G2 `guesses.md`.
Critique: Because `c0001/explainer.html` still holds the earlier G1-only (or empty-guesses) contract hash, once `f0339` lands `zn approve c0001` will fail with a stale `zn-contract` refusal. Writing `explainer.html` unconditionally in that post-finish commit would violate `G1` if any subsequent pre-`f0339` stack check runs on `R0001/1/c0001`.
Consequences: Refreshing `c0001/explainer.html` gated on `hasExplainer()` (consistent with `G1` and line 369 of the same file) and staging `explainer.html` when written keeps pre-`f0339` runs untouched and ensures post-`f0339` runs have a matching `zn-contract` hash for `c0001` with G1+G2.
Recommendation: In `z-nile/tests/acceptance/f0690/distributed_test.go:756-761`, store the G1+G2 text in a local `g12Text`, and when `hasExplainer()` is true, rewrite `rootRel+"/issues/active/c0001/explainer.html"` with `explainerHTML("c0001", c1Doc, checkSh, "hold.spec.luau", specFile, g12Text)` (using the exact `c1Doc` seeded in `newFixture`) and stage it alongside `guesses.md` before committing `"extend guesses G1+G2"`.
Erred: zz-execute
Upstream: none

## Code mode checks
- **Correctness**: Failed (F1, F2). `./zn check c0575` (proof-cache hit) and `z-nile/check.sh --affected` (GATE PASSED, 50.8s; all 5 `f0465` Luau specs + `go test` on `internal/modtest`, `internal/porttest`, `internal/znguards/repoguards`) pass on pre-`f0339` `main`, but 9 specs emit wrong `zn-contract` hashes (F1) and `f0690` omits the `extend guesses G1+G2` explainer refresh (F2), so all 10 specs would fail once `f0339` lands.
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` shows only `A .trackers/z-nile/issues/active/c0575/acceptance/watch.txt` (written by `./zn finish` per `zz-test`); `check.sh` and `acceptance/fixtures_test.go` are unchanged.
- **Weak tests**: Design note (no edit to sequestered spec recommended): `c0575/acceptance/fixtures_test.go` checks static HTML/text markers rather than verifying the computed `zn-contract` hash against `trackerfmt.HashContract`, which let F1 pass AC1; its whole-file `scriptTagRe` also forced the `\x3cscript` regex escape in `c0594/port_cases_test.go:375`.
- **Design adherence**: Failed (F1, F2). Unrecorded minor deviations: `c0594/port_cases_test.go:375` (`\x3cscript` in `boardData` RE2 regex, functionally equivalent) and `f0465/rework-design-idea.spec.luau:92-95` (added `## Steelman` to fixture `issueDoc`, harmless).
- **Architecture rules**: Pass. Stdlib-only Go, `gofmt`/`go vet` clean; strict Luau, `stylua`/`selene` clean, zero `@znile/engine` requires.
- **Performance**: Pass. Inline fixture helpers add negligible O(1) work.
- **Repository safety**: Pass. All edited specs write only inside throwaway fixture directories; no guard weakened; no signal/kill calls added.
- **Lessons**: Checked `./zn lessons approve explainer sequestration watch.txt` (none). `lessons_harvest = "suspended"` on `origin/main`.
- **Ruling line**: Pass (none added).
- **Bounded commands**: Pass (no unbounded probes or background loops in diff).
- **Regressions & Overrides**: Pass. All 10 edited specs and 3 `c0594` approve goldens are named on `c0575.md`'s `Overrides:` line; all 4 `c0594` twin pairs are byte-identical.
- **Mutants**: Suspended (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Avoid list & Taste**: Pass. No Avoid entry violated; `c0575`'s own acceptance test is Go stdlib (`taste.md`), and existing `f0465` Luau specs receive fixture-only updates.
- **Unreviewed design (`c0575`, `risk: normal`, no `design-review-NNN.md`)**: `c0575.md` matches the owner's 2026-12-20 Option A scope decision, has grounded guesses `G1`–`G3`, complete Producer/Consumer/Lifecycle matrix, and accurate `Overrides:`. Its `Design` bullet describing `trackerfmt/contract.go` omitted the `"## <heading>\n"` prefix and trailing-newline rule, contributing to F1 (`Upstream: z-design`), and `acceptance/fixtures_test.go` checks only static markers; neither requires raising `Level:` since the canonical algorithm is already in `trackerfmt/contract.go` and F1/F2 are straightforward build fixes.

## Judged criteria (final mode)
none

Verdict: changes
