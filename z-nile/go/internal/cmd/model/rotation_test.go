package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

func TestLineEntryAndGrokGuard(t *testing.T) {
	t.Parallel()
	sp := g.Spec{CLI: "claude", Model: "claude-opus-5-5", Effort: "high", Alias: "heavy", Entry: 2, Entries: 3}
	if got := Line("design", "normal", sp, nil); !strings.HasSuffix(got, " subagent=opus entry=2/3") {
		t.Errorf("Line with list = %q", got)
	}
	sp.Entry, sp.Entries = 1, 1
	if got := Line("design", "normal", sp, nil); strings.Contains(got, "entry=") {
		t.Errorf("Line with single model should omit entry=: %q", got)
	}
	off := GuardFacts{Command: "commit-build", ID: "f0013", CLI: "grok", Expected: "claude-opus-5-5", Session: "gemini-4-neon"}
	if got := CheckGuard(off); !strings.Contains(got, "this grok session runs gemini-4-neon") || !strings.Contains(got, "--cli grok") {
		t.Errorf("CheckGuard grok mismatch = %q", got)
	}
	on := off
	on.Session = "claude-opus-5-5"
	if got := CheckGuard(on); got != "" {
		t.Errorf("CheckGuard grok match = %q", got)
	}
}

func TestSessionModelGrok(t *testing.T) {
	t.Parallel()
	const tbl = `
[clis.grok]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["grok-4.7-high", "gemini-4-neon"]
heavy = ["claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
all = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`
	l, err := g.Parse(tbl, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".grok", "agent-host", "sessions", "s1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "grok-session-model"), []byte("gemini-4-neon\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, why, err := SessionModel(map[string]string{"HOME": home, "GROK_SESSION_ID": "s1"}, []g.ModelsLayer{l}, "grok")
	if err != nil || why != "" || got != "gemini-4-neon" {
		t.Errorf("SessionModel grok = %q %q %v", got, why, err)
	}
}
