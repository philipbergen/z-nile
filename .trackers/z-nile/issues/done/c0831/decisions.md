# decisions

## D1 | design | 2026-12-28 | Skip undefined kit helpers instead of editing KIT_NAMES
- Trigger: choice
- Choice: Guard if (t === 'undefined') continue; in z-nile/tests/acceptance/f0578/surfaces.test.mjs:103 (matching app-surfaces.node.js:281) and leave KIT_NAMES in facts.mjs unchanged; refresh only S= in done/f0578/check.sh
- Alternatives: Remove money and prng from KIT_NAMES in z-nile/tests/acceptance/f0578/facts.mjs
- Pros: Exact parity with app-surfaces.node.js:281; keeps L= and G= digests in done/f0578/check.sh intact; passes both before and after f0446 deletes money and prng; minimal 2-line diff
- Cons: KIT_NAMES retains two retired helper names as harmless allowlist entries
- Ref: none
