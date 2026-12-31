# decisions

## D1 | design | 2026-12-31 | Optional progress-report activity in .models.toml
- Trigger: choice
- Choice: Register progress-report in guardutil.OptionalActivities and oneSettingAct, and add [activities.progress-report] with all = heavy and max_tokens = 1500000 to root .models.toml
- Alternatives: Require progress-report in Activities (breaks existing fixture .models.toml files) or hardcode heavy alias in cmd/report without an activity
- Pros: Reuses single .models.toml reader, preserves backward compatibility for existing fixtures, and makes heavy-tier spend explicit and configurable
- Cons: Requires one extra entry in OptionalActivities and oneSettingAct
- Ref: G1

## D2 | design | 2026-12-31 | Prose grounding validation with prior-fallback and telemetry-only degradation
- Trigger: choice
- Choice: Reject model prose referencing any ticket/raft ID outside deterministic Deliveries U Blockers, falling back to prior valid prose or telemetry-only while always serving KPIs/series/deliveries from deterministic JSON
- Alternatives: Trust model prose unconditionally, or fail the entire report update when prose validation fails
- Pros: Eliminates hallucinated ticket IDs and numeric drift while keeping dashboards always available even when the LLM errors
- Cons: Adds a validation pass and prose_status field in the report schema
- Ref: none

## D3 | design | 2026-12-31 | Write-once quarter archiving under refs/zn/reports/* and .cache/live/reports/
- Trigger: choice
- Choice: Persist reports as orphan git commits under refs/zn/reports/<key> mirrored to .cache/live/reports/<key>.json, sealing finished UTC quarters with closed: true and refusing overwrites even with --force
- Alternatives: Commit reports onto main (pollutes history and triggers merge races) or store only in .cache (lost on cache wipe)
- Pros: Zero main branch churn, durable across cache wipes, and strict immutability for closed quarters
- Cons: Requires orphan-ref plumbing and local cache hydration on cold start
- Ref: none
