# decisions

## D1 | implementation | 2026-12-26 | Avoid deliveryutil-trace import cycle by keeping Closes: git reads local in trace.go
- Trigger: choice
- Choice: Keep the four Closes: git reads local in cmd/trace/trace.go while sharing ValidateClosingRaft via deliveryutil/closing.go for ready and work
- Alternatives: New internal/cmd/closinggit package; move helpers into guardutil
- Pros: Breaks deliveryutil -> preflight -> trace -> deliveryutil cycle without adding files outside f0450 Touched modules
- Cons: Minor duplication of 4 short git calls between trace.go and deliveryutil/closing.go
- Ref: none
