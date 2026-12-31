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
