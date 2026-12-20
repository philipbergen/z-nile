# Trace: R0148

Commit: 043f76e5ffc7acceb4cbf17862762ee6cb857ab3

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0405:P1: A busy answer from `Wallet` (`arcade/src/server/Wallet.luau`) always clears the pass allowance, so a PLAY that is still busy after the portal's 10-second wait (`Play.CHECK_SECONDS`) writes no pass, and a player with nothing to pay with is teleported to the game place and sent back without being offered the purchase. | .trackers/arcade/issues/active/d0405/d0405.md:30 | arcade/tests/place/wallet-order.spec.luau:348 ("d0405: a busy answer while a read is late keeps the pass allowance") | arcade/src/server/Wallet.luau:255 |
| d0405:S1: A busy answer keeps the pass allowance when the read in progress for that player and title is late, meaning its store call was not back within `Wallet.WAIT_SECONDS` (5 seconds, the Wallet's own late flag), so a PLAY pressed during a slow store call ends with a pass written or the purchase offered. | .trackers/arcade/issues/active/d0405/d0405.md:31 | arcade/tests/place/wallet-order.spec.luau:348 ("d0405: a busy answer while a read is late keeps the pass allowance") | arcade/src/server/Wallet.luau:256,293 |
| d0405:AC1: `tests/place/wallet-order.spec.luau` | .trackers/arcade/issues/active/d0405/d0405.md:47 | .trackers/arcade/issues/active/d0405/check.sh:12, arcade/tests/place/wallet-order.spec.luau:348 ("d0405: a busy answer while a read is late keeps the pass allowance") | arcade/src/server/Wallet.luau:255 |
| d0405:AC2: None. | .trackers/arcade/issues/active/d0405/d0405.md:50 | .trackers/arcade/issues/active/d0405/check.sh:12 (no judged criteria) | arcade/src/server/Wallet.luau:255 |
| d0405:AC3: None. | .trackers/arcade/issues/active/d0405/d0405.md:53 | .trackers/arcade/issues/active/d0405/check.sh:12 (no observed criteria) | arcade/src/server/Wallet.luau:255 |

## Source files

| file | claims |
|---|---|
| arcade/src/server/Wallet.luau | d0405:P1, d0405:S1, d0405:AC1 |
