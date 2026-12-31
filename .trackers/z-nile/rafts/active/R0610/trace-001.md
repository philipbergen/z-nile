# Trace: R0610

Commit: 7d5c3a9a5c2ee4bf3056fc0a315b76257928405f

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0851:P1: Show live loading/progress indicators on Units index and Themes banners instead of static absent/unavailable messages | .trackers/z-nile/issues/active/f0851/f0851.md:41 | .trackers/z-nile/issues/active/f0851/check.sh:12 (runs `tests/tooling/ui-index-progress-indicators.spec.luau`: "shows live progress indicators for active states and concise terminal copy with retry for absent/error states") | z-nile/app/live.js:1926 |
| f0851:AC1: `tests/tooling/ui-index-progress-indicators.spec.luau` | .trackers/z-nile/issues/active/f0851/f0851.md:71 | .trackers/z-nile/issues/active/f0851/check.sh:12 | z-nile/app/live.js:4413 |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js | f0851:P1, f0851:AC1 |
