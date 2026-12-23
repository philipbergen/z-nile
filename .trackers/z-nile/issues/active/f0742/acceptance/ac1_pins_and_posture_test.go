// f0742 AC1: enduring structural invariants on parsed root .models.toml (via internal/tomlx)
// and ParsePostureRecord fail-closed validation. One-time exact model/cap pins live in check.sh.
// SEQUESTERED: check.sh overlays this into internal/modelstep.
package modelstep

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/tomlx"
)

func f0742RepoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func f0742SubMap(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

func f0742CollectStrings(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, x)
	case []any:
		for _, elem := range x {
			f0742CollectStrings(elem, out)
		}
	case map[string]any:
		for _, elem := range x {
			f0742CollectStrings(elem, out)
		}
	}
}

func f0742ModelField(t *testing.T, tbl map[string]any, key, label string) string {
	t.Helper()
	sub := f0742SubMap(tbl, key)
	if sub == nil {
		t.Fatalf("missing table %s", label)
	}
	s, ok := sub["model"].(string)
	if !ok || s == "" {
		t.Fatalf("missing model string in %s", label)
	}
	return s
}

func TestF0742AC1_PinsAndPosture(t *testing.T) {
	t.Parallel()
	root := f0742RepoRoot(t)

	// 1. Posture parser fails closed on invalid, missing, duplicate, unknown, or unevidenced records.
	badCases := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"missing key", "# Claude 5.6 Posture Record\n\nopus_56_posture: blocked\nopus_56_evidence: none\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\n"},
		{"duplicate key", "# Claude 5.6 Posture Record\n\nopus_56_posture: blocked\nopus_56_posture: zdr\nopus_56_evidence: real\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: undecided\n"},
		{"unknown key", "# Claude 5.6 Posture Record\n\nextra_key: foo\nopus_56_posture: blocked\nopus_56_evidence: none\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: undecided\n"},
		{"bad posture value", "# Claude 5.6 Posture Record\n\nopus_56_posture: maybe\nopus_56_evidence: none\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: undecided\n"},
		{"bad failover value", "# Claude 5.6 Posture Record\n\nopus_56_posture: blocked\nopus_56_evidence: none\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: random\n"},
	}
	for _, tc := range badCases {
		if _, err := ParsePostureRecord(tc.text, "posture.md"); err == nil {
			t.Fatalf("ParsePostureRecord(%s) succeeded, want error", tc.name)
		}
	}

	badNoEvidence := "# Claude 5.6 Posture Record\n\nopus_56_posture: 30-day\nopus_56_evidence: none\nopus_56_pins: claude-opus-5-5\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: undecided\n"
	rec, err := ParsePostureRecord(badNoEvidence, "posture.md")
	if err != nil {
		t.Fatalf("unexpected parse error for 30-day with none evidence: %v", err)
	}
	if rec.Opus56Allowed() {
		t.Fatal("Opus56Allowed must be false when evidence is none")
	}
	validZDR := "# Claude 5.6 Posture Record\n\nopus_56_posture: zdr\nopus_56_evidence: ticket-zdr-123\nopus_56_pins: claude-opus-5-6\nsonnet_56_pins: claude-sonnet-5-6\nrefusal_failover: neither\n"
	rec, err = ParsePostureRecord(validZDR, "posture.md")
	if err != nil {
		t.Fatalf("unexpected parse error for valid zdr record: %v", err)
	}
	if !rec.Opus56Allowed() {
		t.Fatal("Opus56Allowed must be true for zdr with real evidence")
	}

	// 2. Real posture record parses cleanly.
	postureRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(PostureFile)))
	if err != nil {
		t.Fatalf("read %s: %v", PostureFile, err)
	}
	realRec, err := ParsePostureRecord(string(postureRaw), PostureFile)
	if err != nil {
		t.Fatalf("parse %s: %v", PostureFile, err)
	}

	// 3. Parse real .models.toml structurally via tomlx.
	modelsRaw, err := os.ReadFile(filepath.Join(root, ".models.toml"))
	if err != nil {
		t.Fatalf("read .models.toml: %v", err)
	}
	cfg, err := tomlx.Parse(string(modelsRaw))
	if err != nil {
		t.Fatalf("tomlx.Parse(.models.toml): %v", err)
	}
	var allStrings []string
	f0742CollectStrings(cfg, &allStrings)
	for _, s := range allStrings {
		if s == "claude-sonnet-5-5" {
			t.Fatal(".models.toml still pins claude-sonnet-5-5")
		}
		if !realRec.Opus56Allowed() && s == "claude-opus-5-6" {
			t.Fatal(".models.toml moved Opus to claude-opus-5-6 without an acceptable posture record")
		}
	}

	clis := f0742SubMap(cfg, "clis")
	claude := f0742SubMap(clis, "claude")
	lightModel := f0742ModelField(t, claude, "light", "[clis.claude].light")
	if !strings.HasPrefix(lightModel, "claude-sonnet-") || lightModel == "claude-sonnet-5-5" {
		t.Fatalf("[clis.claude].light.model = %q, want non-5-5 claude-sonnet-*", lightModel)
	}
	if !realRec.Opus56Allowed() {
		if heavy := f0742ModelField(t, claude, "heavy", "[clis.claude].heavy"); heavy != "claude-opus-5-5" {
			t.Fatalf("[clis.claude].heavy.model = %q, want claude-opus-5-5 while blocked", heavy)
		}
		if fb := f0742SubMap(cfg, "fallback"); fb != nil && f0742SubMap(fb, "agent") != nil {
			if am := f0742ModelField(t, fb, "agent", "[fallback.agent]"); am != "claude-opus-5-5" {
				t.Fatalf("[fallback.agent].model = %q, want claude-opus-5-5 while blocked", am)
			}
		}
	}
	if roles := f0742SubMap(cfg, "roles"); roles != nil {
		if f0742SubMap(roles, "implementation") != nil {
			impl := f0742ModelField(t, roles, "implementation", "[roles.implementation]")
			if !strings.HasPrefix(impl, "claude-sonnet-") || impl == "claude-sonnet-5-5" {
				t.Fatalf("[roles.implementation].model = %q, want non-5-5 claude-sonnet-*", impl)
			}
		}
		if !realRec.Opus56Allowed() {
			for _, role := range []string{"idea-challenge", "design", "design-challenge", "raft", "approve"} {
				if f0742SubMap(roles, role) != nil {
					if rm := f0742ModelField(t, roles, role, "[roles."+role+"]"); rm != "claude-opus-5-5" {
						t.Fatalf("[roles.%s].model = %q, want claude-opus-5-5 while blocked", role, rm)
					}
				}
			}
		}
	}

	// Every [activities.*].max_tokens stays above the 128000 API output cap (different metric).
	acts := f0742SubMap(cfg, "activities")
	if len(acts) == 0 {
		t.Fatal("missing [activities] table in .models.toml")
	}
	for name, rawAct := range acts {
		am, _ := rawAct.(map[string]any)
		mt, ok := am["max_tokens"].(int64)
		if !ok || mt <= 128000 {
			t.Fatalf("[activities.%s].max_tokens = %v, want int64 > 128000", name, am["max_tokens"])
		}
	}

	// Non-Claude CLIs remain valid non-empty lineups.
	for _, cliName := range []string{"grok", "kimi", "agy", "agent"} {
		if len(f0742SubMap(clis, cliName)) == 0 {
			t.Fatalf("[clis.%s] is missing or empty", cliName)
		}
	}
}
