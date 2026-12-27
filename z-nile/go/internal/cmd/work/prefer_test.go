package work

import (
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

const preferWorkModelsTOML = `
[catalog]
xlight = ["gemini-helium-low", "gemini-4-neon-low", "claude-haiku-5-5-low"]
light = ["gemini-helium-medium", "gemini-4-neon-medium", "claude-sonnet-5-6-medium"]
heavy = ["gemini-helium-high", "gemini-4-neon-high", "claude-opus-5-5-high"]
ultra = ["gemini-helium-xhigh", "gemini-4-carbon"]

[clis.claude]
offers = ["claude-"]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-", "gemini-4-carbon"]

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

func TestParsePrefer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		raw     []string
		environ []string
		want    string
		wantErr string
	}{
		{"unset", nil, nil, "", ""},
		{"flag valid", []string{"gemini-4-neon"}, nil, "gemini-4-neon", ""},
		{"env valid", nil, []string{"ZN_PREFER=gemini-4-neon-high"}, "gemini-4-neon-high", ""},
		{"flag overrides env", []string{"gemini-4-neon"}, []string{"ZN_PREFER=bad model"}, "gemini-4-neon", ""},
		{"flag empty", []string{""}, nil, "", "--prefer"},
		{"flag repeated", []string{"a", "b"}, nil, "", "--prefer"},
		{"flag invalid", []string{"bad model"}, nil, "", "--prefer"},
		{"env invalid", nil, []string{"ZN_PREFER=bad model"}, "", "ZN_PREFER"},
		{"env empty", nil, []string{"ZN_PREFER="}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parsePrefer(tc.raw, tc.environ)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("parsePrefer = (%q, %v), want error containing %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("parsePrefer = (%q, %v), want (%q, nil)", got, err, tc.want)
			}
		})
	}
}

func TestPreferNoticesAndCapability(t *testing.T) {
	t.Parallel()
	layer, err := guardutil.Parse(preferWorkModelsTOML, ".models.toml")
	if err != nil {
		t.Fatal(err)
	}
	layers := []guardutil.ModelsLayer{layer}
	if _, err := guardutil.Config(layers); err != nil {
		t.Fatalf("invalid test fixture: %v", err)
	}

	// Empty prefer emits nothing.
	if got := PreferUnmatchedNotice(layers, "agy", ""); got != "" {
		t.Fatalf("unexpected unmatched notice: %q", got)
	}
	if got := PreferMismatchPrompt(layers, "agy", "gemini-helium-low", ""); got != "" {
		t.Fatalf("unexpected mismatch prompt: %q", got)
	}

	// Matched prefer emits no unmatched notice.
	if got := PreferUnmatchedNotice(layers, "agy", "gemini-4-neon"); got != "" {
		t.Fatalf("matched prefer emitted notice: %q", got)
	}

	// Unmatched prefer emits notice naming cli and models.
	notice := PreferUnmatchedNotice(layers, "agy", "claude-opus-5-5")
	if !strings.Contains(notice, "claude-opus-5-5") || !strings.Contains(notice, "matches no model configured for agy") {
		t.Fatalf("unmatched notice = %q", notice)
	}

	// Mismatch on matched prefer names /model <resolved>.
	mismatch := PreferMismatchPrompt(layers, "agy", "gemini-helium-low", "gemini-4-neon")
	if !strings.Contains(mismatch, "session model mismatch") || !strings.Contains(mismatch, "/model gemini-4-neon-") {
		t.Fatalf("matched mismatch prompt = %q", mismatch)
	}

	// Mismatch on unmatched prefer tells user to remove --prefer or switch CLIs.
	unmatchedMismatch := PreferMismatchPrompt(layers, "agy", "gemini-helium-low", "claude-opus-5-5")
	if !strings.Contains(unmatchedMismatch, "session model mismatch") || !strings.Contains(unmatchedMismatch, "--prefer") {
		t.Fatalf("unmatched mismatch prompt = %q", unmatchedMismatch)
	}

	// Matching session emits no mismatch prompt.
	if got := PreferMismatchPrompt(layers, "agy", "gemini-4-neon-low", "gemini-4-neon"); got != "" {
		t.Fatalf("matching session emitted prompt: %q", got)
	}

	// Subagent CLI (claude) with matching/empty session emits no mismatch prompt.
	if got := PreferMismatchPrompt(layers, "claude", "", "claude-opus-5-5"); got != "" {
		t.Fatalf("empty session emitted prompt: %q", got)
	}

	// CapabilityOfPreferred gates non-delegated idea activity against reordered top entry.
	capPref := CapabilityOfPreferred(layers, "agy", "gemini-helium-low", "gemini-4-neon-low")
	lacks := capPref.Lacks("idea", "normal", 0)
	if !strings.Contains(lacks, "gemini-4-neon-low") {
		t.Fatalf("CapabilityOfPreferred Lacks = %q, want gemini-4-neon-low", lacks)
	}
	if capPref.Lacks("code", "normal", 0) != "" {
		t.Fatalf("delegated code activity should not be blocked by CapabilityOfPreferred")
	}

	// Same order preserved when prefer is unset.
	capBase := CapabilityOf(layers, "agy", "gemini-helium-low")
	capEmpty := CapabilityOfPreferred(layers, "agy", "gemini-helium-low", "")
	if capBase.Lacks("idea", "normal", 0) != capEmpty.Lacks("idea", "normal", 0) {
		t.Fatalf("empty prefer diverged from CapabilityOf")
	}
}
