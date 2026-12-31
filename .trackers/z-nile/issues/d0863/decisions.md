# decisions

## D1 | design | 2026-12-31 | In-flow desktop right track via CSS :has() for open sidepane
- Trigger: choice
- Choice: Place open non-expanded .gv-sidepane in flow inside .gv-shell right grid track at min(520px,42vw) under @media (min-width:1025px), hiding .gv-outbox in that slot
- Alternatives: Permanently widen .gv-shell right track to 520px; keep position:fixed and widen track on open; shrink .gv-sidepane to 336px
- Pros: Zero JS changes; zero overlap with .gp-grid or wrapped #top; preserves 336px outbox when closed, 60vw expanded overlay (f0843), and <=1024px fixed drawer
- Cons: Relies on CSS :has() (baseline across Chrome 105+, Safari 15.4+, Firefox 121+) and briefly hides .gv-outbox while sidepane is open (previously covered by z-index:65 anyway)
- Ref: none
