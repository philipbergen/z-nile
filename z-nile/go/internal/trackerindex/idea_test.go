package trackerindex_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/statebus"
	"znile/internal/trackerindex"
)

func TestIdeaFieldsUnitsAndItemView(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "config", "user.name", "Idx Tester")
	gitRun(t, repo, "config", "user.email", "idx@example.invalid")

	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")

	queuedDoc := "---\nid: f0001\ntype: feature\ntitle: Queued\nslug: queued\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: queued\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0001: Queued\n\n## Problem\n- p\n"
	unchDoc := "---\nid: f0002\ntype: feature\ntitle: Unchallenged\nslug: unchallenged\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: unchallenged\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0002: Unchallenged\n"
	needsRulingDoc := "---\nid: f0003\ntype: feature\ntitle: Needs ruling\nslug: needs-ruling\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0003: Needs ruling\n\n## Open to the human\n- F1: unanswered\n"
	chalDoc := "---\nid: f0004\ntype: feature\ntitle: Challenged\nslug: challenged\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0004: Challenged\n"
	inDesignDoc := "---\nid: f0005\ntype: feature\ntitle: In design\nslug: in-design\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: ready\nstatus: prepared-a-b-c\n---\n\n# f0005: In design\n"
	legacyDoc := "---\nid: f0006\ntype: feature\ntitle: Legacy\nslug: legacy\ndepends_on: []\ntributary: ui\nrisk: normal\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0006: Legacy\n"
	closedDoc := "---\nid: f0007\ntype: feature\ntitle: Closed\nslug: closed\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: queued\ndesign: draft\nstatus: closed-a-b-c\nwont_do: no\n---\n\n# f0007: Closed\n"
	activeDoc := "---\nid: f0008\ntype: feature\ntitle: Active\nslug: active\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: ready\nstatus: active-a-b-c\n---\n\n# f0008: Active\n"
	doneDoc := "---\nid: f0009\ntype: feature\ntitle: Done\nslug: done\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: challenged\ndesign: ready\nstatus: done-a-b-c\n---\n\n# f0009: Done\n"

	write(".trackers/z-nile/issues/f0001/f0001.md", queuedDoc)
	write(".trackers/z-nile/issues/f0002/f0002.md", unchDoc)
	write(".trackers/z-nile/issues/f0003/f0003.md", needsRulingDoc)
	// Multi-round idea-review-002.md / idea-refute-002.md without round 001.
	write(".trackers/z-nile/issues/f0003/idea-review-002.md", "# Idea review 002\n\n## Findings\n- F1: unanswered\n\n## Verdict\nrevise\n")
	write(".trackers/z-nile/issues/f0003/idea-refute-002.md", "# Idea refute 002\n- F1: disputed: clear\n")
	write(".trackers/z-nile/issues/f0004/f0004.md", chalDoc)
	write(".trackers/z-nile/issues/f0005/f0005.md", inDesignDoc)
	write(".trackers/z-nile/issues/f0006/f0006.md", legacyDoc)
	write(".trackers/z-nile/issues/f0007/f0007.md", closedDoc)
	write(".trackers/z-nile/issues/active/f0008/f0008.md", activeDoc)
	write(".trackers/z-nile/issues/done/f0009/f0009.md", doneDoc)

	// Re-queued ticket carrying only idea-review-002.md (no 001) must still report Captured=true.
	write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Requeued\nslug: requeued\ndepends_on: []\ntributary: ui\nrisk: normal\nidea: queued\ndesign: draft\nstatus: new-a-b-c\n---\n\n# f0010: Requeued\n")
	write(".trackers/z-nile/issues/f0010/idea-review-002.md", "# Idea review 002\n\n## Verdict\napprove\n")

	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "seed idea fixtures")

	idx := trackerindex.New(trackerindex.Config{
		RepoRoot:     repo,
		GitCommonDir: filepath.Join(repo, ".git"),
		Bus:          &statebus.Bus{RepoRoot: repo},
	})
	snap, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("idx.Get: %v", err)
	}

	sum := sha256.Sum256([]byte(queuedDoc))
	wantHash := hex.EncodeToString(sum[:])
	if got := snap.Items["f0001"].DocHash; got != wantHash {
		t.Fatalf("f0001.DocHash = %q, want %q", got, wantHash)
	}
	if snap.Items["f0001"].Captured {
		t.Fatal("fresh queued f0001 without review must not be Captured")
	}
	if !snap.Items["f0006"].Captured {
		t.Fatal("legacy empty-idea f0006 must be Captured")
	}
	if !snap.Items["f0010"].Captured {
		t.Fatal("queued f0010 with idea-review-002.md (no 001) must be Captured")
	}

	wantStages := map[string]string{
		"f0001": "queued",
		"f0002": "unchallenged",
		"f0003": "needs-ruling",
		"f0004": "challenged",
		"f0005": "in-design",
		"f0006": "",
		"f0007": "",
		"f0008": "",
		"f0009": "",
		"f0010": "queued",
	}
	for id, want := range wantStages {
		if got := snap.Items[id].IdeaStage; got != want {
			t.Errorf("snap.Items[%s].IdeaStage = %q, want %q", id, got, want)
		}
	}

	// Verify /api/units emits idea/idea_stage only for open backlog issues and omits them on closed/active/done.
	ub, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned !ok")
	}
	var unitsEnv struct {
		Facts struct {
			Units []map[string]any `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(ub, &unitsEnv); err != nil {
		t.Fatalf("unmarshal UnitsJSON: %v", err)
	}
	byID := map[string]map[string]any{}
	for _, u := range unitsEnv.Facts.Units {
		byID[u["id"].(string)] = u
	}
	if byID["f0001"]["idea"] != "queued" || byID["f0001"]["idea_stage"] != "queued" {
		t.Fatalf("f0001 unit missing idea/idea_stage: %+v", byID["f0001"])
	}
	for _, id := range []string{"f0007", "f0008", "f0009"} {
		u, exists := byID[id]
		if !exists {
			continue
		}
		if _, has := u["idea"]; has {
			t.Errorf("non-backlog unit %s must omit idea, got %+v", id, u)
		}
		if _, has := u["idea_stage"]; has {
			t.Errorf("non-backlog unit %s must omit idea_stage, got %+v", id, u)
		}
	}

	// Verify /api/item/f0003 exposes idea, idea_stage, captured, doc_hash, and multi-round idea-{review,refute}-002.md.
	ib, _, iok := idx.ItemJSON(ctx, "f0003")
	if !iok {
		t.Fatal("ItemJSON(f0003) returned !ok")
	}
	var itemEnv struct {
		Item struct {
			Idea      string `json:"idea"`
			IdeaStage string `json:"idea_stage"`
			Captured  bool   `json:"captured"`
			DocHash   string `json:"doc_hash"`
			Reviews   []struct {
				Name string `json:"name"`
			} `json:"reviews"`
			Refutes []struct {
				Name string `json:"name"`
			} `json:"refutes"`
		} `json:"item"`
	}
	if err := json.Unmarshal(ib, &itemEnv); err != nil {
		t.Fatalf("unmarshal ItemJSON: %v", err)
	}
	it := itemEnv.Item
	if it.Idea != "challenged" || it.IdeaStage != "needs-ruling" || !it.Captured || len(it.DocHash) != 64 {
		t.Fatalf("unexpected f0003 item fields: %+v", it)
	}
	hasRev002, hasRef002 := false, false
	for _, r := range it.Reviews {
		if r.Name == "idea-review-002.md" {
			hasRev002 = true
		}
	}
	for _, r := range it.Refutes {
		if r.Name == "idea-refute-002.md" {
			hasRef002 = true
		}
	}
	if !hasRev002 || !hasRef002 {
		t.Fatalf("expected idea-review-002.md and idea-refute-002.md in /api/item/f0003: reviews=%+v refutes=%+v", it.Reviews, it.Refutes)
	}
}
