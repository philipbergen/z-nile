package tributarydesc

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestValidateName(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"alpha", "stewardship-2", "proj_1.0"} {
		if err := ValidateName(ok); err != nil {
			t.Errorf("ValidateName(%q) unexpected error: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "../etc", "a/b", `a\b`, "a..b", "has space", "bad:name"} {
		if err := ValidateName(bad); err == nil {
			t.Errorf("ValidateName(%q) expected error", bad)
		}
	}
}

func TestNormalizeStatusAndInputHashStability(t *testing.T) {
	t.Parallel()
	cases := []struct{ in, want string }{
		{"new-brisk-sunny-badger", "new"},
		{"active-plucky-amber-fox", "active"},
		{"preparing-a-b-c", "preparing"},
		{"prepared-a-b-c", "prepared"},
		{"done-a-b-c", "done"},
		{"closed", "closed"},
		{"custom-label", "custom-label"},
		{"", ""},
	}
	for _, c := range cases {
		if got := NormalizeStatus(c.in); got != c.want {
			t.Errorf("NormalizeStatus(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	in1 := TributaryInput{
		Project: "demo",
		Root:    ".trackers/demo",
		Name:    "alpha",
		Purpose: "Routing.",
		Counts:  Counts{Backlog: 2},
		Backlog: []TicketSummary{
			{ID: "f0002", Status: "new-a-b-c", DependsOn: []string{"f0003", "f0001", "f0001"}, Choices: []string{"G2", "G1"}},
			{ID: "f0001", Status: "new-x-y-z", Summary: " First "},
		},
	}
	in2 := TributaryInput{
		Project: "demo",
		Root:    ".trackers/demo",
		Name:    "alpha",
		Purpose: "Routing.",
		Counts:  Counts{Backlog: 2},
		Backlog: []TicketSummary{
			{ID: "f0001", Status: "new-other-words", Summary: "First"},
			{ID: "f0002", Status: "new-different", DependsOn: []string{"f0001", "f0003"}, Choices: []string{"G1", "G2", "G1"}},
		},
	}
	h1, err := InputHash(in1)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := InputHash(in2)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("expected equal hash for equivalent canonical inputs:\n%s\n%s", h1, h2)
	}
}

func TestShouldRegenerate(t *testing.T) {
	t.Parallel()
	valid := &CacheEntry{SchemaVersion: SchemaVersion, InputHash: "abc", Description: "ok"}
	if ShouldRegenerate(valid, "abc", false) {
		t.Error("matching valid entry should not regenerate")
	}
	if !ShouldRegenerate(valid, "abc", true) {
		t.Error("force must regenerate")
	}
	if !ShouldRegenerate(nil, "abc", false) {
		t.Error("nil entry must regenerate")
	}
	if !ShouldRegenerate(valid, "def", false) {
		t.Error("changed hash must regenerate")
	}
	badVer := *valid
	badVer.SchemaVersion = SchemaVersion + 1
	if !ShouldRegenerate(&badVer, "abc", false) {
		t.Error("schema mismatch must regenerate")
	}
	empty := *valid
	empty.Description = "   "
	if !ShouldRegenerate(&empty, "abc", false) {
		t.Error("empty description must regenerate")
	}
}

func TestParseCacheEntry(t *testing.T) {
	t.Parallel()
	good := `{"schema_version":1,"project":"demo","tributary":"alpha","purpose":"p","input_hash":"h1","generated_at":"2026-12-22T00:00:00Z","model":"m","counts":{"done":1,"active":0,"backlog":2,"closed":0},"description":"desc"}`
	e, err := ParseCacheEntry([]byte(good))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if e.Project != "demo" || e.Tributary != "alpha" || e.Description != "desc" {
		t.Fatalf("unexpected entry: %+v", e)
	}
	for _, bad := range []string{
		`{bad`,
		`{"schema_version":1,"extra":true}`,
		`{"schema_version":2,"project":"demo","tributary":"alpha","input_hash":"h","description":"d"}`,
		`{"schema_version":1,"project":"../x","tributary":"alpha","input_hash":"h","description":"d"}`,
		`{"schema_version":1,"project":"demo","tributary":"alpha","input_hash":"","description":"d"}`,
		`{"schema_version":1,"project":"demo","tributary":"alpha","input_hash":"h","description":""}`,
		good + " {}",
	} {
		if _, err := ParseCacheEntry([]byte(bad)); err == nil {
			t.Errorf("ParseCacheEntry(%q) expected error", bad)
		}
	}
}

func TestBuildPromptRespectsMaxBytesAndUTF8(t *testing.T) {
	t.Parallel()
	in := TributaryInput{
		Project: "demo",
		Name:    "alpha",
		Purpose: "Testing truncation.",
	}
	long := strings.Repeat("é", 400)
	for i := 0; i < 120; i++ {
		in.Backlog = append(in.Backlog, TicketSummary{
			ID:      fmt.Sprintf("f%04d", i),
			Kind:    "issue",
			Title:   "Ticket",
			Status:  "new",
			Summary: long,
		})
	}
	in.Counts.Backlog = len(in.Backlog)
	prompt := BuildPrompt(in)
	if len(prompt) > PromptMaxBytes {
		t.Fatalf("prompt length %d exceeds PromptMaxBytes %d", len(prompt), PromptMaxBytes)
	}
	if !utf8.ValidString(prompt) {
		t.Fatalf("prompt is not valid UTF-8")
	}
	if !strings.Contains(prompt, "omitted") {
		t.Errorf("expected truncation notice in prompt")
	}
	for _, h := range []string{
		"## What this tributary is building",
		"## How done, active, and backlog fit together",
		"## Key choices made",
		"## What remains",
	} {
		if !strings.Contains(prompt, h) {
			t.Errorf("prompt missing required heading %q", h)
		}
	}
}

func TestFormatTextAndAffectedTargets(t *testing.T) {
	t.Parallel()
	out := FormatText(CacheEntry{
		Project:     "demo",
		Tributary:   "alpha",
		Purpose:     "Routing",
		InputHash:   "0123456789abcdef",
		Counts:      Counts{Done: 1, Active: 2, Backlog: 3, Closed: 0},
		Description: "## What this tributary is building\nBody.\n",
	}, true)
	if !strings.Contains(out, "# demo/alpha") || !strings.Contains(out, "0123456789ab") || !strings.Contains(out, "cached") {
		t.Errorf("unexpected FormatText output:\n%s", out)
	}

	got := AffectedTargets([]Target{
		{Project: "demo", Tributary: "beta"},
		{Project: "demo", Tributary: "unsorted"},
		{Project: "demo", Tributary: "earlier-work"},
		{Project: "demo", Tributary: ""},
		{Project: "", Tributary: "alpha"},
		{Project: "demo", Tributary: "alpha"},
		{Project: "demo", Tributary: "beta"},
	})
	if len(got) != 2 || got[0] != (Target{Project: "demo", Tributary: "alpha"}) || got[1] != (Target{Project: "demo", Tributary: "beta"}) {
		t.Fatalf("unexpected AffectedTargets: %+v", got)
	}
}
