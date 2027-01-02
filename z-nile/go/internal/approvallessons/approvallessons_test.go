package approvallessons

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"znile/internal/projects"
)

func TestHumanApprovalFilters(t *testing.T) {
	t.Parallel()
	cases := []struct {
		who  string
		want bool
	}{
		{"Phil Bergen", true},
		{"Owner Test (walkthrough 20261220T000000Z-abcd)", true},
		{"", false},
		{"   ", false},
		{"agent:claude", false},
		{"dispatch:worker", false},
	}
	for _, tc := range cases {
		if got := IsHumanApprovalWho(tc.who); got != tc.want {
			t.Errorf("IsHumanApprovalWho(%q) = %v, want %v", tc.who, got, tc.want)
		}
	}

	provCases := []struct {
		event, actor string
		want         bool
	}{
		{"approved", "human:Owner Test", true},
		{"approved", "agent:bot effort high", false},
		{"delivered", "human:Owner Test", false},
		{"approved", "unknown", false},
	}
	for _, tc := range provCases {
		if got := IsHumanProvenanceApproval(tc.event, tc.actor); got != tc.want {
			t.Errorf("IsHumanProvenanceApproval(%q, %q) = %v, want %v", tc.event, tc.actor, got, tc.want)
		}
	}
}

func TestRecordFromTextsAndParseWarnings(t *testing.T) {
	t.Parallel()
	doc := `---
id: f0200
type: feature
title: Sample feature
risk: normal
tributary: pipeline
---

# f0200: Sample feature

## Design
### Touched modules
- ` + "`z-nile/go/internal/cmd/lessons/lessons.go`" + `

## Acceptance criteria
`
	h := strings.Repeat("a", 64)
	appText := "# approval\nwhen\twho\thash\tparts\n2026-12-20T00:00:00Z\tOwner Test\t" + h + "\tdesign=" + h + "\n"
	provText := "# Provenance: f0200\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 00:00 | approved | human:Owner Test | design=" + h[:12] + " |\n"
	reworkText := "# rework\n\n## W1 (design, 2026-12-21T10:00:00Z)\n- guess: none\n- rejected: " + h + "\n- owner: keep format stable\n- lesson: Preserve output format\n- ask: Does golden test pass?\n"

	rec, warns := RecordFromTexts("f0200", doc, appText, provText, reworkText)
	if len(warns) != 0 {
		t.Fatalf("unexpected warnings: %v", warns)
	}
	if rec.ID != "f0200" || rec.Type != "feature" || rec.Risk != "normal" || rec.Tributary != "pipeline" {
		t.Fatalf("unexpected record metadata: %+v", rec)
	}
	if !rec.Approved {
		t.Errorf("expected Approved=true")
	}
	if len(rec.Rejections) != 1 || rec.Rejections[0].Lesson != "Preserve output format" {
		t.Fatalf("unexpected rejections: %+v", rec.Rejections)
	}
	if len(rec.TouchedPaths) != 1 || rec.TouchedPaths[0] != "z-nile/go/internal/cmd/lessons/lessons.go" {
		t.Fatalf("unexpected touched paths: %v", rec.TouchedPaths)
	}

	// Malformed files warn naming <id>/<file> and do not fail.
	_, badWarns := RecordFromTexts("f0201", doc, "bad approval", "bad prov", "bad rework")
	if len(badWarns) != 3 {
		t.Fatalf("expected 3 warnings, got %v", badWarns)
	}
	joined := strings.Join(badWarns, "\n")
	for _, want := range []string{"f0201/approval.md", "f0201/provenance.md", "f0201/rework.md"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected warning naming %q, got %v", want, badWarns)
		}
	}
}

func TestMatchScoringBoundariesAndRules(t *testing.T) {
	t.Parallel()
	target := Target{
		ID:           "f0300",
		Type:         "feature",
		Risk:         "normal",
		Tributary:    "pipeline",
		TouchedPaths: []string{"z-nile/go/internal/cmd/approve/gather.go"},
	}

	longOwner := strings.Repeat("é", 120) // 240 bytes, valid UTF-8
	history := []TicketHistory{
		// Self-excluded (R1)
		{
			ID: "f0300", Type: "feature", Risk: "normal", Tributary: "pipeline",
			TouchedPaths: []string{"z-nile/go/internal/cmd/approve/gather.go"},
			Rejections:   []Rejection{{N: 1, Stage: "design", When: "2026-12-20T00:00:00Z", Owner: "self note"}},
		},
		// Score 3 (type +2, risk +1, different trib, non-boundary path prefix "app" vs "approve") -> must NOT match (< 4)
		{
			ID: "f0301", Type: "feature", Risk: "normal", Tributary: "ui",
			TouchedPaths: []string{"z-nile/go/internal/cmd/app"},
			Rejections:   []Rejection{{N: 1, Stage: "design", When: "2026-12-20T00:00:00Z", Owner: "below threshold"}},
		},
		// Score 4 (type +2, trib +2, different risk, unrelated path) -> MUST match
		{
			ID: "f0302", Type: "feature", Risk: "easy", Tributary: "pipeline",
			TouchedPaths: []string{"z-nile/go/internal/other.go"},
			Rejections:   []Rejection{{N: 1, Stage: "design", When: "2026-12-21T00:00:00Z", Owner: longOwner}},
		},
		// Segment-boundary path overlap (+3) + risk (+1) = 4 -> MUST match
		{
			ID: "f0303", Type: "chore", Risk: "normal", Tributary: "ui",
			TouchedPaths: []string{"z-nile/go/internal/cmd/approve"},
			Rejections:   []Rejection{{N: 1, Stage: "code", When: "2026-12-22T00:00:00Z", Owner: "boundary overlap"}},
		},
		// Two clean approvals in feature/pipeline -> approval baseline
		{
			ID: "f0304", Type: "feature", Risk: "normal", Tributary: "pipeline",
			Approved: true,
		},
		{
			ID: "f0305", Type: "feature", Risk: "normal", Tributary: "pipeline",
			Approved: true,
		},
		// Only 1 clean approval in chore/ui -> no approval baseline (< MinApprovalCohort)
		{
			ID: "f0306", Type: "chore", Risk: "normal", Tributary: "ui",
			TouchedPaths: []string{"z-nile/go/internal/cmd/approve/"},
			Approved:     true,
		},
		// Neither approved nor rejected -> ignored
		{
			ID: "f0307", Type: "feature", Risk: "normal", Tributary: "pipeline",
		},
	}

	patterns := Match(target, history, MatchOptions{})
	if len(patterns) != 3 {
		t.Fatalf("expected 3 patterns (2 rejection, 1 approval), got %d: %+v", len(patterns), patterns)
	}
	if patterns[0].Kind != KindRejection || patterns[1].Kind != KindRejection || patterns[2].Kind != KindApproval {
		t.Fatalf("expected rejections before approval, got kinds: %s, %s, %s", patterns[0].Kind, patterns[1].Kind, patterns[2].Kind)
	}
	for _, p := range patterns {
		for _, ex := range p.Examples {
			if ex.ID == "f0300" {
				t.Errorf("self-exclusion failed: f0300 appeared")
			}
			if ex.ID == "f0301" {
				t.Errorf("score-3 boundary failed: f0301 appeared")
			}
			if len(ex.Text) > MaxExampleBytes {
				t.Errorf("example text exceeded %d bytes: %d", MaxExampleBytes, len(ex.Text))
			}
			if !utf8.ValidString(ex.Text) {
				t.Errorf("clipped example text is invalid UTF-8: %q", ex.Text)
			}
		}
	}

	// Empty target matches nothing.
	if got := Match(Target{}, history, MatchOptions{}); len(got) != 0 {
		t.Errorf("empty target should match nothing, got %+v", got)
	}
	if got := FormatText(nil); got != "(none)\n" {
		t.Errorf("FormatText(nil) = %q, want %q", got, "(none)\n")
	}
	if got := BriefLines(nil); len(got) != 0 {
		t.Errorf("BriefLines(nil) = %v, want empty", got)
	}
}

func TestLoadFromOriginMissingAndLocalIsolation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
		for _, p := range filepath.SplitList(os.Getenv("PATH")) {
			sl := filepath.ToSlash(p)
			if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
				continue
			}
			cand := filepath.Join(p, "git")
			if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				realGit = cand
				break
			}
		}
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	reg := projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile"}}}

	// Missing origin/main -> empty, nil warnings, nil error.
	recs, warns, err := LoadFromOrigin(context.Background(), dir, nil, reg)
	if err != nil || len(warns) != 0 || len(recs) != 0 {
		t.Fatalf("missing origin/main: recs=%v warns=%v err=%v", recs, warns, err)
	}

	// Add a local uncommitted rework.md after seeding origin/main: LoadFromOrigin must ignore local edits.
	origin := filepath.Join(t.TempDir(), "origin.git")
	cmd := exec.Command(realGit, "init", "-q", "--bare", "-b", "main", origin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init bare: %v\n%s", err, out)
	}
	runGit("remote", "add", "origin", origin)
	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h1 := strings.Repeat("a", 64)
	h2 := strings.Repeat("c", 64)
	// Seed all three lifecycle folders: backlog (rework.md), active (approval.md), done (provenance.md),
	// plus ignored files (outcomes.md, guesses.md, design-review-001.md) and a historyless done item.
	writeFile(".trackers/z-nile/issues/done/f0400/f0400.md", "---\nid: f0400\ntype: feature\nrisk: normal\ntributary: pipeline\n---\n")
	writeFile(".trackers/z-nile/issues/f0401/f0401.md", "---\nid: f0401\ntitle: \"Backlog item\"\ntype: feature\nrisk: normal\ntributary: pipeline\n---\n")
	writeFile(".trackers/z-nile/issues/f0401/rework.md", "# rework\n\n## W1 (design, 2026-12-20T00:00:00Z)\n- guess: none\n- rejected: "+h1+"\n- owner: backlog-rejection\n")
	writeFile(".trackers/z-nile/issues/f0401/guesses.md", "# guesses\n- G1 (design, 2026-12-20): must be ignored\n")
	writeFile(".trackers/z-nile/issues/f0401/design-review-001.md", "# Review 001\nmust be ignored\n")
	writeFile(".trackers/z-nile/issues/active/f0402/f0402.md", "---\nid: f0402\ntitle: Active item\ntype: feature\nrisk: normal\ntributary: pipeline\n---\n")
	writeFile(".trackers/z-nile/issues/active/f0402/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-21T00:00:00Z\tPhil Bergen\t"+h1+"\tdesign="+h1+"\n")
	writeFile(".trackers/z-nile/issues/done/f0403/f0403.md", "---\nid: f0403\ntitle: Done item\ntype: chore\nrisk: easy\ntributary: pipeline\n---\n")
	writeFile(".trackers/z-nile/issues/done/f0403/provenance.md", "# Provenance: f0403\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-22 00:00 | approved | human:phil | design="+h2[:12]+" |\n")
	writeFile(".trackers/z-nile/outcomes.md", "malformed outcomes must never be read\n")
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "seed")
	runGit("push", "-q", "-u", "origin", "main")

	// Uncommitted local rework.md must not be seen.
	h := strings.Repeat("b", 64)
	writeFile(".trackers/z-nile/issues/done/f0400/rework.md", "# rework\n\n## W1 (design, 2026-12-20T00:00:00Z)\n- guess: none\n- rejected: "+h+"\n- owner: local-only\n")
	recs, warns, err = LoadFromOrigin(context.Background(), dir, nil, reg)
	if err != nil || len(warns) != 0 {
		t.Fatalf("LoadFromOrigin error: warns=%v err=%v", warns, err)
	}
	byID := make(map[string]TicketHistory, len(recs))
	for _, r := range recs {
		byID[r.ID] = r
		if r.ID == "f0400" && len(r.Rejections) > 0 {
			t.Fatalf("local uncommitted rework leaked into origin/main history: %+v", r)
		}
	}
	if len(byID) != 3 {
		t.Fatalf("expected 3 lifecycle records (f0401, f0402, f0403), got %d: %+v", len(byID), recs)
	}
	if r, ok := byID["f0401"]; !ok || len(r.Rejections) != 1 || r.Rejections[0].Owner != "backlog-rejection" || r.Title != "Backlog item" {
		t.Fatalf("backlog f0401 mismatch: %+v", r)
	}
	if r, ok := byID["f0402"]; !ok || !r.Approved || len(r.Rejections) != 0 {
		t.Fatalf("active f0402 mismatch: %+v", r)
	}
	if r, ok := byID["f0403"]; !ok || !r.Approved || len(r.Rejections) != 0 {
		t.Fatalf("done f0403 mismatch: %+v", r)
	}
}

func TestTargetAndRecordFrontmatterEdgeCases(t *testing.T) {
	t.Parallel()
	// Standalone \r line endings and quoted title.
	crDoc := "---\rid: f0500\rtitle: \"CR Title\"\rtype: feature\rrisk: normal\rtributary: pipeline\r---\r### Touched modules\r- `z-nile/go/internal/approvallessons/match.go`\r"
	tgt := TargetFromDoc("f0500", crDoc)
	if tgt.Type != "feature" || tgt.Risk != "normal" || tgt.Tributary != "pipeline" {
		t.Fatalf("TargetFromDoc CR mismatch: %+v", tgt)
	}
	rec, warns := RecordFromTexts("f0500", crDoc, "", "", "")
	if len(warns) != 0 || rec.Title != "CR Title" || rec.Type != "feature" || rec.Risk != "normal" || rec.Tributary != "pipeline" {
		t.Fatalf("RecordFromTexts CR mismatch: rec=%+v warns=%v", rec, warns)
	}
	// Empty frontmatter should not panic or misparse.
	emptyDoc := "---\n---\n## Design\n### Touched modules\n- `z-nile/go/internal/approvallessons/load.go`\n\n## Acceptance criteria\n"
	emptyTgt := TargetFromDoc("f0501", emptyDoc)
	if emptyTgt.Type != "" || emptyTgt.Risk != "" || len(emptyTgt.TouchedPaths) != 1 {
		t.Fatalf("TargetFromDoc empty frontmatter mismatch: %+v", emptyTgt)
	}
}
