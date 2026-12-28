# decisions

## D1 | design | 2026-12-28 | Check-cost classification uses explicit header Check cost: yes or no
- Trigger: choice
- Choice: Add optional Check cost: yes or no header (default no) plus --check-cost flag on zn block; zz-review checks design questions that ask about check cost without Check cost: yes.
- Alternatives: Regex or keyword matching over free prose; adding a new Reason value to c0250's closed Reason list.
- Pros: Deterministic and zero false positives; preserves c0250's closed Reason list untouched.
- Cons: Requires author honesty (mitigated by zz-review checking prose).
- Ref: G1

## D2 | design | 2026-12-28 | Stable question escape numbering across archives
- Trigger: choice
- Choice: Number escalation-NNN.md as NNN and current escalation.md as max(archive NNN)+1, harvested with c0316's - escape question <n> grammar.
- Alternatives: Separate question log file; renumbering from 1 on each archive; merging into c0667 questions.md Q<n>.
- Pros: No second question file; numbers never shift when zn block archives a note; zero collision with c0667.
- Cons: Requires adding question to escapeKinds in internal/cmd/lessons/escapes.go.
- Ref: G2

## D3 | design | 2026-12-28 | Enforce item-step refusal in handleStepQuestions while keeping dispatch.Next Facts.Questions
- Trigger: choice
- Choice: Refuse non-capture item steps writing questions.md inside internal/cmd/dispatch/exchange.go handleStepQuestions (moving to questions-refused-N.md), keeping pure dispatch.Next Facts.Questions and c0256's capture exchange intact. Overrides c0256/dispatch_exchange_test.go to retarget its 4 z-design assertions to the capture/carry path.
- Alternatives: Delete Facts.Questions from internal/dispatch; leave item-step questions.md allowed.
- Pros: Satisfies c0321 (item steps can stop only via zn block) without deleting c0256's exchange mechanism or breaking pure dispatch.Next tests.
- Cons: Overrides c0256/dispatch_exchange_test.go (4 z-design assertions) and updates two editable cmd/dispatch tests (run_test.go, exchange_test.go) during execution.
- Ref: G3
