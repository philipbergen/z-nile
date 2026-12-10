---
title: A later wave of a port calls and extends the earlier wave's helpers; it never copies them
when: build
tags: [go, port, duplication, consolidation, waves]
check: For each helper this layer adds (an emitter, a publish wrapper, a session reader, a stop path), does an earlier wave already have one (grep the earlier wave's packages for the Luau function it ports), and if so does this layer call it, extend it in place, or re-export it, with any copy that must stay recorded as a deviation and escalated against the design's promise?
recurs: R0269 final-review-001 F3
---
Wave B (R0269 F3) copied unexported `query` helpers into `stateutil` and `guess`; Wave C (R0273 final-review-001 F4) kept its own live emitter, `PublishCommit`/`MoveOnOrigin`, stop path and session readers beside Wave B's, while the approved design promised "zero parallel implementations". Two copies drift: Wave C's stop stamped with `FreshStamp` where Wave B's (and Luau's `stamps.stamp`) used `CryptoStamp`, and the two emitters disagreed on `ZN_LIVE_BIN`, the fence refusal and the latch.

**How to apply:** before writing a helper, find the earlier wave's port of the same Luau function; move the one implementation to the package both waves import (re-export aliases where callers need the old name, a test seam where tests need one), delete the copy in the same change, and list every package edited outside Touched modules in the Verification log with the design guess that allows it.
