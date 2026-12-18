package model_test

// f0661 (sequestered): `./zn model`'s line, grok's session model and the lifecycle model guard, in
// z-nile/go/internal/cmd/model. check.sh runs this file overlaid into that package (`go test -overlay`), so it uses only
// exported API. Each test's name starts with the criterion it proves.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
)

const grokTable = `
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
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestF0661AC7Line(t *testing.T) {
	one := g.Spec{CLI: "claude", Model: "claude-opus-5-5", Effort: "high", Alias: "heavy", Entry: 1, Entries: 1}
	want := "activity=design level=normal cli=claude alias=heavy model=claude-opus-5-5 effort=high context=- subagent=opus"
	if got := model.Line("design", "normal", one, nil); got != want {
		t.Errorf("one model:\n got %s\nwant %s", got, want)
	}
	zero := one
	zero.Entry, zero.Entries = 0, 0
	if got := model.Line("design", "normal", zero, nil); got != want {
		t.Errorf("no list:\n got %s\nwant %s", got, want)
	}
	listed := one
	listed.Entry, listed.Entries = 2, 3
	if got := model.Line("design", "normal", listed, nil); got != want+" entry=2/3" {
		t.Errorf("a list:\n got %s\nwant %s entry=2/3", got, want)
	}
	no := false
	if got := model.Line("design-review", "normal", listed, &no); !strings.HasSuffix(got, " subagent=opus same-model=no entry=2/3") {
		t.Errorf("a review on a list: %s", got)
	}
	alias := listed
	alias.Entry = 1
	if got := model.Line("", "", alias, nil); !strings.HasSuffix(got, " subagent=opus entry=1/3") || !strings.HasPrefix(got, "activity=- level=- ") {
		t.Errorf("an alias on a list: %s", got)
	}
}

func grokSession(t *testing.T, m string) map[string]string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".grok", "agent-host", "sessions", "f0661-s")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "grok-session-model"), []byte(m+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"HOME": home, "GROK_SESSION_ID": "f0661-s"}
}

func TestF0661AC6GrokSession(t *testing.T) {
	l, err := g.Parse(grokTable, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	layers := []g.ModelsLayer{l}
	for _, m := range []string{"grok-4.7", "gemini-4-hydrogen", "gemini-4-neon", "claude-opus-5-5", "claude-fable-5-2", "gemini-4-carbon"} {
		named, why, err := model.SessionModel(grokSession(t, m), layers, "grok")
		if err != nil || why != "" || named != m {
			t.Errorf("a grok session on %s: %q %q %v", m, named, why, err)
		}
	}
	named, why, err := model.SessionModel(grokSession(t, "gpt-6.2-sol"), layers, "grok")
	if err != nil || named != "" || !strings.Contains(why, "gpt-6.2-sol is not a model of grok") {
		t.Errorf("a grok session on a model the table lacks: %q %q %v", named, why, err)
	}
	named, why, _ = model.SessionModel(map[string]string{"HOME": t.TempDir()}, layers, "grok")
	if named != "" || !strings.Contains(why, "GROK_SESSION_ID") {
		t.Errorf("a grok session with no id: %q %q", named, why)
	}
}

func TestF0661AC6GuardWatchesGrok(t *testing.T) {
	base := model.GuardFacts{Command: "commit-build", ID: "f0013", CLI: "grok", Expected: "claude-opus-5-5"}
	on := base
	on.Session = "claude-opus-5-5"
	if got := model.CheckGuard(on); got != "" {
		t.Errorf("grok on the expected model refused: %s", got)
	}
	off := base
	off.Session = "gemini-4-neon"
	got := model.CheckGuard(off)
	if !strings.Contains(got, "this grok session runs gemini-4-neon") || !strings.Contains(got, "--cli grok") {
		t.Errorf("grok on another model: %q", got)
	}
	unread := base
	unread.SessionWhy = "GROK_SESSION_ID is not set"
	if got := model.CheckGuard(unread); !strings.Contains(got, "GROK_SESSION_ID is not set") {
		t.Errorf("grok with an unread session: %q", got)
	}
}
