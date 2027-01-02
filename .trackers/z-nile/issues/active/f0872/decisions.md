# decisions

## D1 | design | 2026-12-31 | Keep all five views inside the existing plan live surface
- Trigger: choice
- Choice: Mount one .shell-views wrapper with five data-view-slot sections under the existing plan surface
- Alternatives: Add inbox/outbox/stats/reports to SURFACES with four new data-mock blocks
- Pros: Zero SURFACES churn before f0873-f0876 exist, keeps all f0578/f0630 surface checks green with Overrides: none, O(5) DOM-preserving switches
- Cons: Downstream f0873-f0876 register their own surface entries when built
- Ref: none

## D2 | design | 2026-12-31 | Use Go httptest.Server plus headless Chrome for AC4 latency check
- Trigger: choice
- Choice: Drive real z-nile/app inside a same-origin iframe from Go httptest.Server under headless Chrome
- Alternatives: Install Playwright npm package or rely only on the Node mock DOM harness
- Pros: Meets the captured headless Chromium <100ms requirement with zero npm dependencies and standard-library Go only, running in <1s
- Cons: Requires local Chrome/Chromium binary (configurable via F0872_CHROME_BIN)
- Ref: none

## D3 | implementation | 2027-01-02 | Plan-scoped top-bar buttons switch to Grand Plan before acting
- Trigger: guess
- Choice: Switch to Grand Plan (#/plan) via ensurePlanView() before opening Setup, Coverage, Stats pane, or filtering running items
- Alternatives: Hide plan-only buttons on non-plan views or mutate hidden Grand Plan state silently
- Pros: Keeps the top bar persistent across all 5 views (AC1) and gives immediate visible feedback without URL/panel desync
- Cons: Clicking Setup or Stats pane from Inbox navigates back to Grand Plan
- Ref: G2

## D4 | implementation | 2027-01-02 | Stats view owns #/stats; rename pane button and deduplicate Refresh
- Trigger: guess
- Choice: Stats view owns #/stats (superseding f0630 R20); rename pane button to Stats pane; drop duplicate river-control Refresh button
- Alternatives: Keep both Refresh buttons and duplicate Stats labels
- Pros: Removes dead kind===stats code and eliminates ambiguous duplicate labels while keeping f0578/f0580/f0630 suites green
- Cons: Direct #/stats deep-links open the Stats view rather than the on-screen pane
- Ref: G3
