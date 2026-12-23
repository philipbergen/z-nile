# Claude 5.6 Posture Record

opus_56_posture: blocked
opus_56_evidence: none
opus_56_pins: claude-opus-5-5
sonnet_56_pins: claude-sonnet-5-6
refusal_failover: undecided

## Opus 5.6 retention posture
Status: blocked — no owner record of 30-day retention or ZDR eligibility exists yet. Opus pins stay on `claude-opus-5-5` until the owner sets `opus_56_posture: 30-day` or `opus_56_posture: zdr` with non-empty `opus_56_evidence`.

## Max tokens kill caps vs Anthropic API guidance
| Key | `.models.toml` kill cap (in+cache_write+out) | Anthropic output cap | Compaction advice | Gap / note |
|---|---:|---:|---:|---|
| `activities.idea.max_tokens` | 500000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.idea-challenge.max_tokens` | 500000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.design.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.design-review.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.raft.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.raft-review.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.code.max_tokens` | 12000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.final-review.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `activities.approve.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Different metric: step-wide kill cap; CLI exposes `--autocompact` (min 100k) |
| `roles.idea.max_tokens` | 300000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.idea-challenge.max_tokens` | 300000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.design.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.design-challenge.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.raft.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.implementation.max_tokens` | 12000000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.final-review.max_tokens` | 2000000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |
| `roles.approve.max_tokens` | 3000000 | 128000 | 16000 / 64000 | Legacy role kill cap (unchanged) |

## Refusal-failover decision (open to owner)
- Option 1 (`older-claude`): retry refused Opus 5.6 requests on `claude-opus-5-5`, `claude-opus-5`, or `claude-opus-4-8`. Pros: stays within Anthropic's vendor boundary and permitted fallback list. Cons: uses extra Claude quota and may still refuse across versions.
- Option 2 (`cross-cli`): fall back across CLIs (`agy`, `grok`, `kimi`, `agent`). Pros: highest completion rate. Cons: violates `f0612`'s non-goal and risks routing refused cyber/crypto tasks to another vendor.
- Option 3 (`both`): try older Claude models first, then cross-CLI. Pros: broadest coverage. Cons: carries Option 2's cross-vendor refusal risk.
- Option 4 (`neither`): stop and record `refusal` without fallback. Pros: safest default, matches Anthropic guidance and `f0612`/`f0505` quota-only scope. Cons: refused steps halt until a human acts.
- Recommendation: Option 4 (`neither`) until the owner explicitly rules otherwise; this choice does not block `f0742`'s recording, Sonnet pin swap, or wrapper changes.
