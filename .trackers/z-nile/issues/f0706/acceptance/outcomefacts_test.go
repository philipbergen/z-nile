package outcomefacts

// f0706 AC2 (sequestered): internal/cmd/outcomefacts collects qualifying merged changes from first-parent git history
// (excluding tracker-only, docs-only, watch-net, and tracker: compact commits), resolves risk tier, approval path
// (reading origin/main pre_code_approval via host.ReadOriginSettings), and item-qualified review findings (including
// member review-NNN.md files and multi-member rafts without ID collisions) via shared trackerfmt readers, parses commit
// bodies (%B), and loads/appends <root>/outcomes.md returning repo-relative path.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/outcomes"
	"znile/internal/store"
)

func f0706FactsPut(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestF0706AC2_OutcomeFacts(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "--bare", "-q", "-b", "main", origin)
	gittest.Run(t, tmp, env, "init", "-q", "-b", "main", repo)
	gittest.Run(t, repo, env, "remote", "add", "origin", origin)

	f0706FactsPut(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f0706FactsPut(t, repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "init")

	// Commit 1: tracker-only change (excluded).
	f0706FactsPut(t, repo, ".trackers/pickman/issues/f0101/f0101.md", "---\nid: f0101\ntype: feature\ntitle: Maze\nslug: maze\nraft: R0101\nrisk: risky\nstatus: new-a-b-c\n---\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "tracker: new f0101 Maze")
	trackerSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	// Commit 2: automated watch-net extend commit (excluded even though under tests/).
	f0706FactsPut(t, repo, "z-nile/tests/tooling/sample.watch.txt", "z-nile/go/internal/foo/foo.go\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "watch-net: extend the map for a missed failure")
	watchNetSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	// Commit 3: docs-only change (excluded).
	f0706FactsPut(t, repo, "pickman/architecture.md", "# Arch\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "docs: arch")

	// Commit 4: multi-member bind commit touching pickman/src/ with colliding F1 findings + member review-001.md.
	h64 := strings.Repeat("a", 64)
	f0706FactsPut(t, repo, "pickman/src/server/Maze.luau", "return 1\n")
	f0706FactsPut(t, repo, ".trackers/pickman/issues/done/f0101/f0101.md", "---\nid: f0101\ntype: feature\ntitle: Maze\nslug: maze\nraft: R0101\nrisk: risky\nstatus: done-a-b-c\n---\n")
	f0706FactsPut(t, repo, ".trackers/pickman/issues/done/f0101/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-01T10:00:00Z\tAnn\t"+h64+"\tdesign="+h64+"\n")
	f0706FactsPut(t, repo, ".trackers/pickman/issues/done/f0101/design-review-001.md", "# Design review 001\n\n### F1 [medium] Boundary\n")
	f0706FactsPut(t, repo, ".trackers/pickman/issues/done/f0101/review-001.md", "# Layer review 001\n\n### F1 [high] Layer bug\n")
	f0706FactsPut(t, repo, ".trackers/pickman/issues/done/f0102/f0102.md", "---\nid: f0102\ntype: feature\ntitle: Ghost\nslug: ghost\nraft: R0101\nrisk: normal\nstatus: done-a-b-c\n---\n")
	f0706FactsPut(t, repo, ".trackers/pickman/issues/done/f0102/design-review-001.md", "# Design review 001\n\n### F1 [low] Style\n")
	f0706FactsPut(t, repo, ".trackers/pickman/rafts/done/R0101/R0101.md", "---\nid: R0101\ntype: feature\ntitle: Maze raft\nslug: maze-raft\nissues: [f0101, f0102]\nstatus: done-a-b-c\n---\n")
	f0706FactsPut(t, repo, ".trackers/pickman/rafts/done/R0101/final-review-001.md", "# Review 001\n\n### F2 [high] Nil guard\n\nVerdict: approve\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "R0101: bind f0101, f0102")
	bindSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	// Commit 5: normal feature commit whose ID appears only in commit body (%B) — proves host.ReadOriginSettings feeds preCodeOff=true -> post-code.
	f0706FactsPut(t, repo, "z-nile/go/internal/feat/feat.go", "package feat\n")
	f0706FactsPut(t, repo, ".trackers/z-nile/issues/done/f0201/f0201.md", "---\nid: f0201\ntype: feature\ntitle: Normal feat\nslug: normal-feat\nrisk: normal\nstatus: done-a-b-c\n---\n")
	f0706FactsPut(t, repo, ".trackers/z-nile/issues/done/f0201/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-01T10:00:00Z\tAnn\t"+h64+"\tdesign="+h64+"\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "Merge pull request #100\n\nDelivers f0201 cleanly.")
	normalSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	// Commit 6: unlinked qualifying change touching z-nile/go/.
	f0706FactsPut(t, repo, "z-nile/go/internal/foo/foo.go", "package foo\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "fix: small helper (#99)")
	unlinkedSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	tr, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	changes, err := CollectChanges(ctx, repo, env, tr, "origin/main")
	if err != nil {
		t.Fatalf("CollectChanges: %v", err)
	}
	if len(changes) != 3 {
		t.Fatalf("got %d qualifying changes, want 3: %+v", len(changes), changes)
	}
	bySHA := map[string]outcomes.MergedChange{}
	for _, c := range changes {
		bySHA[c.SHA] = c
	}
	if _, ok := bySHA[trackerSHA]; ok {
		t.Error("tracker-only commit must be excluded")
	}
	if _, ok := bySHA[watchNetSHA]; ok {
		t.Error("watch-net commit must be excluded")
	}
	mc, ok := bySHA[bindSHA]
	if !ok || mc.Risk != "risky" || mc.Approval != "pre-code:approved" || !mc.HasTicket {
		t.Errorf("bind change mismatch: %+v (ok=%v)", mc, ok)
	}
	nc, ok := bySHA[normalSHA]
	if !ok || nc.Risk != "normal" || nc.Approval != "post-code:approved" || !nc.HasTicket {
		t.Errorf("normal feature with body-only ID and origin pre_code_approval=off mismatch: %+v (ok=%v)", nc, ok)
	}
	uc, ok := bySHA[unlinkedSHA]
	if !ok || uc.Risk != "unknown" || uc.Approval != "unknown:unapproved" || uc.HasTicket {
		t.Errorf("unlinked change mismatch: %+v (ok=%v)", uc, ok)
	}

	if _, _, _, err := ResolveChange(ctx, repo, env, tr, trackerSHA); err == nil {
		t.Error("ResolveChange must refuse tracker-only commit")
	}
	if _, _, _, err := ResolveChange(ctx, repo, env, tr, watchNetSHA); err == nil {
		t.Error("ResolveChange must refuse watch-net commit")
	}
	gotChange, findings, projRoot, err := ResolveChange(ctx, repo, env, tr, bindSHA)
	if err != nil {
		t.Fatalf("ResolveChange(bindSHA): %v", err)
	}
	if gotChange.SHA != bindSHA || projRoot != ".trackers/pickman" {
		t.Errorf("ResolveChange got (%+v, %q), want sha=%s proj=.trackers/pickman", gotChange, projRoot, bindSHA)
	}
	for _, want := range []string{
		"R0101/final-review-001:F2[high]",
		"f0101/design-review-001:F1[medium]",
		"f0101/review-001:F1[high]",
		"f0102/design-review-001:F1[low]",
	} {
		if !slices.Contains(findings, want) {
			t.Errorf("findings %v missing %q", findings, want)
		}
	}

	rec := outcomes.Record{
		Merged:   bindSHA,
		MergedAt: gotChange.MergedAt,
		FiledAt:  gotChange.MergedAt + int64(time.Hour/time.Second),
		Kind:     "revert",
		Ref:      "d0201",
		Risk:     gotChange.Risk,
		Approval: gotChange.Approval,
		Findings: findings,
		Flagged:  true,
		Summary:  "reverted maze",
	}
	relWritten, err := RecordToFile(repo, projRoot, rec)
	if err != nil {
		t.Fatalf("RecordToFile: %v", err)
	}
	if relWritten != ".trackers/pickman/outcomes.md" {
		t.Errorf("RecordToFile returned %q, want repo-relative .trackers/pickman/outcomes.md", relWritten)
	}
	loaded, files, err := LoadAll(repo, tr)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(loaded) != 1 || len(files) != 1 || files[0] != ".trackers/pickman" {
		t.Fatalf("LoadAll got (%+v, %v)", loaded, files)
	}
}
