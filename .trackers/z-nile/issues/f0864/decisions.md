# decisions

## D1 | design | 2026-12-31 | Dedicated app visual (browser) gate stage
- Trigger: choice
- Choice: Add a separate app_visual_wanted/app_visual stage in z-nile/check.sh instead of appending to APP_NODE
- Alternatives: Append app-visual.node.js to APP_NODE (would break promoted f0578/gate-checks.test.mjs which copies only the five APP_NODE files)
- Pros: Keeps f0578 and c0609 promoted specs green with Overrides: none; skips non-UI gates at 0ms
- Cons: Adds a second narrow stage definition alongside app_page_wanted in z-nile/check.sh
- Ref: none

## D2 | design | 2026-12-31 | Standalone zero-npm-dep Node 22+ CDP helper
- Trigger: choice
- Choice: Implement z-nile/tests/tooling/app-visual.node.js using Node built-in WebSocket/http and headless Chrome/Chromium CDP with exported pure evaluators
- Alternatives: Wrap /usr/share/omarchy/bin/omarchy-agent-look-page only (absent on macOS and cannot deterministically assert the five layout/console rules)
- Pros: Runs identically on macOS and Linux with zero npm deps, ~2s wall time, and unit-testable pure rules; still documents omarchy-agent-look-page and /browser + read_file for agy
- Cons: Maintains a small CDP WebSocket client (~260 lines) in z-nile/tests/tooling/
- Ref: none

## D3 | design | 2026-12-31 | Default idle #/plan gate with active overlap/overlay detectors
- Trigger: choice
- Choice: Run default #/plan in the gate while enforcing all five rules (including sidepane-overlap and overlay-dangling) on any rendered open/hovered state and broken fixtures
- Alternatives: Force open-sidepane and off-screen-hover in default gate now (would block f0864 on unfixed backlog defects d0862 and d0863)
- Pros: Lands f0864 cleanly on green main while proving all five detectors end-to-end and letting d0862/d0863 exercise --click/--hover immediately
- Cons: Open-sidepane and off-screen-hover regressions in default #/plan are only gated once d0862/d0863 add their checks
- Ref: none
