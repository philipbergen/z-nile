package modelstep

import (
	"encoding/json"
	"fmt"
	"strings"
)

// OutcomeRefusal is the step outcome for Anthropic stop_reason "refusal".
const OutcomeRefusal = "refusal"

// OutcomeSchemaEnforcementFailed is the step outcome for schema_enforcement_failed and Bedrock 400 equivalents.
const OutcomeSchemaEnforcementFailed = "schema_enforcement_failed"

// ClaudeSchemaRetryLimit is the maximum retries after schema_enforcement_failed (at most 2 total attempts).
const ClaudeSchemaRetryLimit = 1

// PostureFile is the canonical repo-relative path to the Claude 5.6 posture record.
const PostureFile = "z-nile/claude-56-posture.md"

// PostureRecord holds the machine-readable header fields of PostureFile.
type PostureRecord struct {
	OpusPosture     string
	OpusEvidence    string
	OpusPins        string
	SonnetPins      string
	RefusalFailover string
}

// ParsePostureRecord parses the header of a Claude 5.6 posture record, failing closed on missing, duplicate, unknown, or out-of-set fields.
func ParsePostureRecord(text, path string) (PostureRecord, error) {
	seen := map[string]string{}
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "# ") {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			return PostureRecord{}, fmt.Errorf("%s:%d: expected key: value header line", path, i+1)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "opus_56_posture", "opus_56_evidence", "opus_56_pins", "sonnet_56_pins", "refusal_failover":
		default:
			return PostureRecord{}, fmt.Errorf("%s:%d: unknown header key %q", path, i+1, key)
		}
		if _, dup := seen[key]; dup {
			return PostureRecord{}, fmt.Errorf("%s:%d: duplicate header key %q", path, i+1, key)
		}
		if val == "" {
			return PostureRecord{}, fmt.Errorf("%s:%d: empty value for header key %q", path, i+1, key)
		}
		seen[key] = val
	}
	required := []string{"opus_56_posture", "opus_56_evidence", "opus_56_pins", "sonnet_56_pins", "refusal_failover"}
	for _, k := range required {
		if _, ok := seen[k]; !ok {
			return PostureRecord{}, fmt.Errorf("%s: missing required header key %q", path, k)
		}
	}
	switch seen["opus_56_posture"] {
	case "30-day", "zdr", "blocked", "unrecorded":
	default:
		return PostureRecord{}, fmt.Errorf("%s: invalid opus_56_posture %q", path, seen["opus_56_posture"])
	}
	switch seen["refusal_failover"] {
	case "older-claude", "cross-cli", "both", "neither", "undecided":
	default:
		return PostureRecord{}, fmt.Errorf("%s: invalid refusal_failover %q", path, seen["refusal_failover"])
	}
	return PostureRecord{
		OpusPosture:     seen["opus_56_posture"],
		OpusEvidence:    seen["opus_56_evidence"],
		OpusPins:        seen["opus_56_pins"],
		SonnetPins:      seen["sonnet_56_pins"],
		RefusalFailover: seen["refusal_failover"],
	}, nil
}

// Opus56Allowed reports whether Opus pins may move to claude-opus-5-6 under this posture record.
func (r PostureRecord) Opus56Allowed() bool {
	if r.OpusPosture != "30-day" && r.OpusPosture != "zdr" {
		return false
	}
	ev := strings.TrimSpace(r.OpusEvidence)
	return ev != "" && !strings.EqualFold(ev, "none")
}

// SanitizeClaudeExtraBody strips deprecated thinking.type values ("between_tools", "disabled") from a JSON object body.
func SanitizeClaudeExtraBody(raw string) (cleaned string, changed bool) {
	var body map[string]any
	if err := json.Unmarshal([]byte(raw), &body); err != nil || body == nil {
		return raw, false
	}
	thinking, ok := body["thinking"].(map[string]any)
	if !ok {
		return raw, false
	}
	kind, _ := thinking["type"].(string)
	if kind != "between_tools" && kind != "disabled" {
		return raw, false
	}
	delete(body, "thinking")
	if len(body) == 0 {
		return "", true
	}
	out, err := json.Marshal(body)
	if err != nil {
		return raw, false
	}
	return string(out), true
}

// SanitizeClaudeEnv returns a copy of env with deprecated thinking.type stripped from every CLAUDE_CODE_EXTRA_BODY entry.
func SanitizeClaudeEnv(env []string) ([]string, bool) {
	out := make([]string, 0, len(env))
	changed := false
	for _, kv := range env {
		val, ok := strings.CutPrefix(kv, "CLAUDE_CODE_EXTRA_BODY=")
		if !ok {
			out = append(out, kv)
			continue
		}
		cleaned, did := SanitizeClaudeExtraBody(val)
		if !did {
			out = append(out, kv)
			continue
		}
		changed = true
		if cleaned != "" {
			out = append(out, "CLAUDE_CODE_EXTRA_BODY="+cleaned)
		}
	}
	return out, changed
}

// IsSchemaEnforcementFailure reports whether stopReason or CLI error text represents schema_enforcement_failed or a Bedrock 400 schema failure.
func IsSchemaEnforcementFailure(stopReason, cliText string) bool {
	if stopReason == OutcomeSchemaEnforcementFailed {
		return true
	}
	lower := strings.ToLower(cliText)
	if strings.Contains(lower, OutcomeSchemaEnforcementFailed) || strings.Contains(lower, "schema enforcement failed") {
		return true
	}
	has400 := strings.Contains(lower, "400") || strings.Contains(lower, "validationexception")
	hasSchema := strings.Contains(lower, "output schema") || strings.Contains(lower, "structured output") || strings.Contains(lower, "json schema")
	return has400 && hasSchema
}
