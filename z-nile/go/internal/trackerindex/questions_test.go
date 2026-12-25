package trackerindex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/gittest"
	"znile/internal/statebus"
)

func TestQuestionsUnansweredAndApprovalsProjects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\ntitle = \"UI\"\n")
	write(".trackers/z-nile/issues/c0060/c0060.md", "---\nid: c0060\ntype: chore\ntitle: Unanswered Q\nslug: unanswered-q\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# c0060\n\n## Problem\nWait.\n")
	write(".trackers/z-nile/issues/c0060/questions.md", "## Q1: Pick one\n- **A** (cost: low): Option A\n")
	write(".trackers/z-nile/issues/c0061/c0061.md", "---\nid: c0061\ntype: chore\ntitle: Answered Q\nslug: answered-q\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# c0061\n\n## Problem\nDone.\n")
	write(".trackers/z-nile/issues/c0061/questions.md", "## Q1: Pick one\n- **A** (cost: low): Option A\n**Answer:** A\n")
	write(".trackers/z-nile/issues/c0062/c0062.md", "---\nid: c0062\ntype: chore\ntitle: Empty Q\nslug: empty-q\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# c0062\n\n## Problem\nEmpty.\n")
	write(".trackers/z-nile/issues/c0062/questions.md", "")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed answered, unanswered, and empty questions")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	// Seed a live dispatch question on disk (outside git) to prove ApprovalsJSON merges it on demand.
	write(".cache/dispatch/c0060/questions.md", "## Q1: Dispatch question\n- **X** (cost: low): Do X\n")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})

	ub, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned ok=false")
	}
	var uv struct {
		Facts struct {
			Units []struct {
				ID           string `json:"id"`
				HasQuestions bool   `json:"has_questions"`
			} `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(ub, &uv); err != nil {
		t.Fatal(err)
	}
	hasQ := map[string]bool{}
	for _, u := range uv.Facts.Units {
		hasQ[u.ID] = u.HasQuestions
	}
	if !hasQ["c0060"] {
		t.Fatalf("expected unanswered c0060 to have has_questions=true")
	}
	if hasQ["c0061"] {
		t.Fatalf("expected answered c0061 to have has_questions=false")
	}
	if !hasQ["c0062"] {
		t.Fatalf("expected 0-byte c0062 questions.md to have has_questions=true")
	}

	tb, _, ok := idx.ThemesJSON(ctx)
	if !ok {
		t.Fatal("ThemesJSON returned ok=false")
	}
	var tv struct {
		Facts struct {
			Themes []struct {
				Units []struct {
					ID    string `json:"id"`
					Phase string `json:"phase"`
				} `json:"units"`
			} `json:"themes"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(tb, &tv); err != nil {
		t.Fatal(err)
	}
	phase := map[string]string{}
	for _, th := range tv.Facts.Themes {
		for _, u := range th.Units {
			phase[u.ID] = u.Phase
		}
	}
	if phase["c0060"] != "owner" {
		t.Fatalf("expected unanswered c0060 phase=owner, got %q", phase["c0060"])
	}
	if phase["c0061"] == "owner" {
		t.Fatalf("expected answered c0061 to clear phase=owner, got %q", phase["c0061"])
	}
	if phase["c0062"] != "owner" {
		t.Fatalf("expected 0-byte c0062 phase=owner, got %q", phase["c0062"])
	}

	ab, etag, ok := idx.ApprovalsJSON(ctx)
	if !ok {
		t.Fatal("ApprovalsJSON returned ok=false")
	}
	var av struct {
		Facts struct {
			Projects  []string `json:"projects"`
			Questions []struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				Answered bool   `json:"answered"`
				Source   string `json:"source"`
			} `json:"questions"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(ab, &av); err != nil {
		t.Fatal(err)
	}
	if len(av.Facts.Projects) != 2 || av.Facts.Projects[0] != "z-nile" || av.Facts.Projects[1] != "pickman" {
		t.Fatalf("ApprovalsJSON projects = %#v, want [z-nile pickman]", av.Facts.Projects)
	}
	if len(av.Facts.Questions) != 4 {
		t.Fatalf("ApprovalsJSON questions = %#v, want 4 entries (dispatch c0060, tracker c0060, c0061, c0062)", av.Facts.Questions)
	}
	if av.Facts.Questions[0].ID != "c0060" || av.Facts.Questions[0].Source != "dispatch" || av.Facts.Questions[0].Answered || av.Facts.Questions[0].Title != "Unanswered Q" {
		t.Fatalf("dispatch c0060 question = %#v", av.Facts.Questions[0])
	}
	if av.Facts.Questions[1].ID != "c0060" || av.Facts.Questions[1].Answered || av.Facts.Questions[1].Source != "tracker" {
		t.Fatalf("tracker c0060 question = %#v", av.Facts.Questions[1])
	}
	if av.Facts.Questions[2].ID != "c0061" || !av.Facts.Questions[2].Answered {
		t.Fatalf("c0061 question = %#v", av.Facts.Questions[2])
	}
	if av.Facts.Questions[3].ID != "c0062" || av.Facts.Questions[3].Answered || av.Facts.Questions[3].Source != "tracker" {
		t.Fatalf("0-byte c0062 question = %#v", av.Facts.Questions[3])
	}

	// Removing the live dispatch question must change both payload and ETag.
	if err := os.Remove(filepath.Join(repo, ".cache/dispatch/c0060/questions.md")); err != nil {
		t.Fatal(err)
	}
	ab2, etag2, ok := idx.ApprovalsJSON(ctx)
	if !ok {
		t.Fatal("ApprovalsJSON after dispatch removal returned ok=false")
	}
	if etag2 == etag {
		t.Fatalf("expected ETag to change after dispatch question removal, both=%q", etag)
	}
	if err := json.Unmarshal(ab2, &av); err != nil {
		t.Fatal(err)
	}
	if len(av.Facts.Questions) != 3 {
		t.Fatalf("ApprovalsJSON questions after removal = %#v, want 3 entries", av.Facts.Questions)
	}
}
