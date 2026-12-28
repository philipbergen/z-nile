# Trace: R0582

Commit: dcd369bfeb4c17d80c78e2a7fe87c1726172d6e8

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0757:P1: Grand Plan (`z-nile/app/{index.html,live.js}`) lacks a collapsible left Actions drawer that consolidates pending approvals, open questions, and landings and visually links them to their corresponding tributary cards. | .trackers/z-nile/issues/active/f0757/f0757.md:54 | .trackers/z-nile/issues/active/f0757/check.sh:42 | z-nile/app/live.js:3053 |
| f0757:S1: Add a collapsible left Actions drawer to Grand Plan listing pending approvals, open questions, and landings with filter pills, `'N act'` badges on tributary cards, and working f0482 owner-verified 1-click actions, connected to those tributary cards by straight SVG connector lines. | .trackers/z-nile/issues/active/f0757/f0757.md:54 | .trackers/z-nile/issues/active/f0757/check.sh:42 | z-nile/app/live.js:3144 |
| f0757:AC1: Collapsible left Actions drawer lists approvals, questions, and real staged.md landings with filter pills, N act badges, and isolated SVG overlay measurement | .trackers/z-nile/issues/active/f0757/f0757.md:90 | .trackers/z-nile/issues/active/f0757/check.sh:42 | z-nile/app/live.js:3053 |
| f0757:AC2: Actions drawer renders f0482 owner-verified 1-click actions only with active owner token and zero browser storage | .trackers/z-nile/issues/active/f0757/f0757.md:92 | .trackers/z-nile/issues/active/f0757/check.sh:44 | z-nile/app/live.js:3165 |
| f0757:AC3: Lines Hover/Bus toggle and fixed 18px 45-degree stub SVG overlay connect only left Actions drawer cards to target tributary top-left corners | .trackers/z-nile/issues/active/f0757/f0757.md:93 | .trackers/z-nile/issues/active/f0757/check.sh:46 | z-nile/app/live.js:5481 |
| f0757:AC4: Actions drawer and SVG overlay CSS use gold-e tokens only with WCAG contrast, zero purple, zero opacity dimming, and clean light/dark renders | .trackers/z-nile/issues/active/f0757/f0757.md:94 | .trackers/z-nile/issues/active/f0757/check.sh:48 | z-nile/app/index.html:409 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0757:P1, f0757:S1, f0757:AC4 |
| z-nile/app/live.js | f0757:P1, f0757:S1, f0757:AC1, f0757:AC2, f0757:AC3, f0757:AC4 |
| z-nile/tests/tooling/app-live.node.js | f0757:AC1, f0757:AC2, f0757:AC3 |
