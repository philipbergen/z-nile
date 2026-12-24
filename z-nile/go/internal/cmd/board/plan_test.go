package board

import (
	"context"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func TestTributaryFlowBandsAndEligibility(t *testing.T) {
	t.Parallel()
	issue := func(id, status, design, raft, trib string, deps []string) string {
		d := "[]"
		if len(deps) > 0 {
			d = "[" + strings.Join(deps, ", ") + "]"
		}
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\nraft: " + raft + "\ndepends_on: " + d + "\ntributary: " + trib + "\nidea: challenged\ndesign: " + design + "\ncreated: 2026-12-20\nstatus: " + status + "\n---\n"
	}
	raft := func(id, status, design, trib string, issues []string) string {
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\nissues: [" + strings.Join(issues, ", ") + "]\ntributary: " + trib + "\ndesign: " + design + "\ncreated: 2026-12-20\nstatus: " + status + "\n---\n"
	}
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":                             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/templates/board.html":                      "<html><script type=\"application/json\" id=\"board-data\">{{DATA}}</script></html>",
		".trackers/z-nile/tributaries.toml":                "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n\n[[tributary]]\nname = \"beta\"\npurpose = \"Beta.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":           issue("f0010", "prepared-a-b-c", "ready", "", "alpha", nil),
		".trackers/z-nile/issues/f0021/f0021.md":           issue("f0021", "prepared-a-b-c", "ready", "R0020", "alpha", nil),
		".trackers/z-nile/rafts/R0020/R0020.md":            raft("R0020", "prepared-a-b-c", "ready", "alpha", []string{"f0021"}),
		".trackers/z-nile/issues/f0030/f0030.md":           issue("f0030", "new-a-b-c", "draft", "", "alpha", []string{"f0010"}),
		".trackers/z-nile/issues/f0030/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/issues/f0040/f0040.md":           issue("f0040", "new-a-b-c", "draft", "", "alpha", nil), // unchallenged idea -> ineligible
		".trackers/z-nile/issues/f0050/f0050.md":           issue("f0050", "preparing-a-b-c", "draft", "", "alpha", nil),
		".trackers/z-nile/issues/f0050/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		".trackers/z-nile/issues/f0060/f0060.md":           issue("f0060", "new-a-b-c", "draft", "", "alpha", nil),
		".trackers/z-nile/issues/f0060/idea-review-001.md": "# Idea review\n## Verdict\napprove\n",
		// Cross-tributary prerequisite: beta unit f0070 waits on alpha unit f0010.
		".trackers/z-nile/issues/f0070/f0070.md":        issue("f0070", "prepared-a-b-c", "ready", "", "beta", []string{"f0010"}),
		".trackers/z-nile/issues/active/f0081/f0081.md": issue("f0081", "active-a-b-c", "ready", "R0080", "alpha", nil),
		".trackers/z-nile/rafts/active/R0080/R0080.md":  raft("R0080", "active-a-b-c", "ready", "alpha", []string{"f0081"}),
		".trackers/z-nile/plans/alpha.toml":             "order = [\"f0030\", \"f0040\", \"f0050\", \"f0060\"]\n",
		".trackers/z-nile/plans/beta.toml":              "order = [\"bad\n",
	})
	m, _, err := collect(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env})
	if err != nil {
		t.Fatalf("collect failed: %v", err)
	}
	gotAlpha := m.Flow.TributaryEligible["z-nile"]["alpha"]
	wantAlpha := []string{"f0060", "f0010", "R0020"}
	if !slices.Equal(gotAlpha, wantAlpha) {
		t.Fatalf("TributaryEligible[alpha] = %v, want %v", gotAlpha, wantAlpha)
	}
	// Cross-tributary DepClosure: beta includes f0010 even though f0010 is in alpha.
	gotBeta := m.Flow.TributaryEligible["z-nile"]["beta"]
	if !slices.Equal(gotBeta, []string{"f0010"}) {
		t.Fatalf("TributaryEligible[beta] = %v, want [f0010]", gotBeta)
	}
	// Malformed beta.toml records a board problem.
	foundProb := false
	for _, p := range m.Problems {
		if strings.Contains(p, "beta.toml") {
			foundProb = true
		}
	}
	if !foundProb {
		t.Fatalf("expected board problem for malformed beta.toml, got %v", m.Problems)
	}
	// Band 0 puts eligible units first in ranked order, then ineligible band-0 units.
	bands := m.Flow.TributaryBands["z-nile"]["alpha"]
	if len(bands) < 2 || bands[0].N != 0 || bands[1].N != 1 {
		t.Fatalf("unexpected alpha TributaryBands: %+v", bands)
	}
	if !slices.Equal(bands[0].IDs[:3], wantAlpha) {
		t.Fatalf("alpha band 0 eligible prefix = %v, want %v", bands[0].IDs[:3], wantAlpha)
	}
}

func TestTributaryFlowMultiThemeAndBudgetBlock(t *testing.T) {
	t.Parallel()
	issue := func(id, status, design, raft, trib string) string {
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\nraft: " + raft + "\ndepends_on: []\ntributary: " + trib + "\nidea: challenged\ndesign: " + design + "\ncreated: 2026-12-20\nstatus: " + status + "\n---\n"
	}
	raft := func(id, status, design, trib string, issues []string) string {
		return "---\nid: " + id + "\ntype: feature\ntitle: " + id + "\nslug: " + id + "\nissues: [" + strings.Join(issues, ", ") + "]\ntributary: " + trib + "\ndesign: " + design + "\ncreated: 2026-12-20\nstatus: " + status + "\n---\n"
	}
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/templates/board.html":            "<html><script type=\"application/json\" id=\"board-data\">{{DATA}}</script></html>",
		".trackers/z-nile/tributaries.toml":      "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n\n[[tributary]]\nname = \"beta\"\npurpose = \"Beta.\"\n",
		".trackers/z-nile/issues/f0011/f0011.md": issue("f0011", "prepared-a-b-c", "ready", "R0010", "alpha"),
		".trackers/z-nile/issues/f0012/f0012.md": issue("f0012", "prepared-a-b-c", "ready", "R0010", "beta"),
		".trackers/z-nile/rafts/R0010/R0010.md":  raft("R0010", "prepared-a-b-c", "ready", "alpha", []string{"f0011", "f0012"}),
		".trackers/z-nile/issues/f0020/f0020.md": issue("f0020", "prepared-a-b-c", "ready", "", "alpha"),
		".trackers/z-nile/plans/alpha.toml":      "order = [\"R0010\", \"f0020\"]\n",
		".trackers/z-nile/plans/beta.toml":       "order = [\"R0010\"]\n",
	})
	m, _, err := collect(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env})
	if err != nil {
		t.Fatalf("collect failed: %v", err)
	}
	if !slices.Equal(m.Flow.TributaryEligible["z-nile"]["alpha"], []string{"R0010", "f0020"}) {
		t.Fatalf("multi-theme alpha eligible = %v, want [R0010 f0020]", m.Flow.TributaryEligible["z-nile"]["alpha"])
	}
	if !slices.Equal(m.Flow.TributaryEligible["z-nile"]["beta"], []string{"R0010"}) {
		t.Fatalf("multi-theme beta eligible = %v, want [R0010]", m.Flow.TributaryEligible["z-nile"]["beta"])
	}

	// Malformed z-nile/budgets.toml sets budgetBroken -> backlog units become ineligible.
	c.Commit(c.Main, "broken budgets", map[string]string{"z-nile/budgets.toml": "[tributaries.alpha\nbad"})
	c.Git(c.Main, "push", "origin", "main")
	c.Git(c.Work, "fetch", "origin", "main")
	m2, _, err := collect(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env})
	if err != nil {
		t.Fatalf("collect (broken budgets) failed: %v", err)
	}
	if len(m2.Flow.TributaryEligible["z-nile"]["alpha"]) != 0 {
		t.Fatalf("budget-blocked alpha eligible = %v, want []", m2.Flow.TributaryEligible["z-nile"]["alpha"])
	}
}
