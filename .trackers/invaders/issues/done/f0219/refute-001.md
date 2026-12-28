Commit: da0b6bf7204bdc3121795191873297f643395624
Patch: eb9e46b50f62c3665f3a6ca56dbc710d4e914188
- F1: deferred c0824: low UI clarity finding (`OfferView.render` sets `reviveBtn.Active = false` and `declineBtn.Active = false` and drops taps outside `"offer"`, leaving both buttons drawn on `"over"`); deferred to backlog chore `c0824` (`invaders-offerview-hide-buttons`) so layer 2 (`da0b6bf720`), `final-review-002.md` (`approve`), and the `R0550` gate results stay intact.
