package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"znile/internal/store"
)

func writeTrackerFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// serial: a subprocess helper that other tests start
func TestTrackerPureHelpers(t *testing.T) {
	for _, id := range []string{"f0001", "d0020", "c0520"} {
		if !store.IsIssueID(id) || store.IsRaftID(id) {
			t.Errorf("issue ID classification wrong for %q", id)
		}
		k, err := store.KindOf(id)
		if err != nil || k != store.KindIssue {
			t.Errorf("KindOf(%q) = (%q, %v)", id, k, err)
		}
	}
	if !store.IsRaftID("R0264") || store.IsIssueID("R0264") {
		t.Fatal("raft ID classification wrong")
	}
	if k, err := store.KindOf("R0264"); err != nil || k != store.KindRaft {
		t.Fatalf("KindOf(R0264) = (%q, %v)", k, err)
	}
	for _, bad := range []string{"", "x0001", "c001", "c00001", "r0001", "R001"} {
		if store.IsIssueID(bad) || store.IsRaftID(bad) {
			t.Errorf("invalid ID %q accepted", bad)
		}
		if _, err := store.KindOf(bad); err == nil || !strings.Contains(err.Error(), "not a tracker id") {
			t.Errorf("KindOf(%q) err = %v", bad, err)
		}
	}

	if typ, ok := store.TypeForPrefix("f"); !ok || typ != "feature" {
		t.Fatalf("TypeForPrefix(f) = (%q, %v)", typ, ok)
	}
	if typ, ok := store.TypeForPrefix("d"); !ok || typ != "defect" {
		t.Fatalf("TypeForPrefix(d) = (%q, %v)", typ, ok)
	}
	if typ, ok := store.TypeForPrefix("c"); !ok || typ != "chore" {
		t.Fatalf("TypeForPrefix(c) = (%q, %v)", typ, ok)
	}
	if _, ok := store.TypeForPrefix("x"); ok {
		t.Fatal("TypeForPrefix(x) = true")
	}
	if p, ok := store.PrefixForType("chore"); !ok || p != "c" {
		t.Fatalf("PrefixForType(chore) = (%q, %v)", p, ok)
	}
	if _, ok := store.PrefixForType("unknown"); ok {
		t.Fatal("PrefixForType(unknown) = true")
	}
	if got := store.FormatID("R", 42); got != "R0042" {
		t.Fatalf("FormatID = %q", got)
	}
	if got := store.KindDir(store.KindIssue, ".trackers/z-nile"); got != ".trackers/z-nile/issues" {
		t.Fatalf("KindDir issue = %q", got)
	}
	if got := store.KindDir(store.KindRaft, ".trackers/z-nile"); got != ".trackers/z-nile/rafts" {
		t.Fatalf("KindDir raft = %q", got)
	}
	if got := store.DirFor(store.KindIssue, store.StateBacklog, "c0010", ".trackers/z-nile"); got != ".trackers/z-nile/issues/c0010" {
		t.Fatalf("DirFor backlog = %q", got)
	}
	if got := store.DirFor(store.KindIssue, store.StateActive, "c0010", ".trackers/z-nile"); got != ".trackers/z-nile/issues/active/c0010" {
		t.Fatalf("DirFor active = %q", got)
	}
	if got := store.DirFor(store.KindRaft, store.StateDone, "R0010", ".trackers/z-nile"); got != ".trackers/z-nile/rafts/done/R0010" {
		t.Fatalf("DirFor done = %q", got)
	}
}

func TestTrackerLookupListAndMutations(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeTrackerFile(t, base, "z-nile/projects.toml", `
[[project]]
name = "pickman"
root = ".trackers/pickman"

[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`)
	writeTrackerFile(t, base, ".trackers/pickman/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\nslug: maze\nraft: R0010\n---\n\n# f0010\n")
	writeTrackerFile(t, base, ".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\nslug: core\nraft: R0010\n---\n\n# c0020\n")
	writeTrackerFile(t, base, ".trackers/z-nile/issues/done/d0005/d0005.md", "---\nid: d0005\ntype: defect\nslug: fix\nraft: \n---\n\n# d0005\n")
	writeTrackerFile(t, base, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: bundle\n---\n\n# R0010\n")
	writeTrackerFile(t, base, ".trackers/z-nile/rafts/R0002/R0002.md", "---\nid: R0002\nslug: untyped\n---\n\n# R0002\n")
	// Retired folder should be ignored by All(KindRaft)
	writeTrackerFile(t, base, ".trackers/z-nile/rafts/retired/R0099/R0099.md", "---\nid: R0099\nslug: old\n---\n")

	tr, err := store.OpenTracker(base)
	if err != nil {
		t.Fatalf("OpenTracker: %v", err)
	}
	if !reflect.DeepEqual(tr.Roots(), []string{".trackers/pickman", ".trackers/z-nile"}) {
		t.Fatalf("Roots = %v", tr.Roots())
	}

	item, err := tr.Get("c0020")
	if err != nil {
		t.Fatalf("Get(c0020): %v", err)
	}
	if item.State != store.StateActive || item.Slug != "core" || item.Root != ".trackers/z-nile" {
		t.Fatalf("Get(c0020) = %+v", item)
	}
	if missing, err := tr.Find("c9999"); err != nil || missing != nil {
		t.Fatalf("Find(c9999) = (%+v, %v)", missing, err)
	}
	if _, err := tr.Get("c9999"); err == nil || !strings.Contains(err.Error(), "no such tracker item: c9999") {
		t.Fatalf("Get(c9999) err = %v", err)
	}

	issues, err := tr.All(store.KindIssue)
	if err != nil {
		t.Fatalf("All(issue): %v", err)
	}
	var ids []string
	for _, it := range issues {
		ids = append(ids, it.ID)
	}
	if !reflect.DeepEqual(ids, []string{"c0020", "d0005", "f0010"}) {
		t.Fatalf("All(issue) = %v", ids)
	}

	members, err := tr.Members("R0010")
	if err != nil || len(members) != 2 || members[0].ID != "c0020" || members[1].ID != "f0010" {
		t.Fatalf("Members(R0010) = %+v, %v", members, err)
	}

	r10, _ := tr.Get("R0010")
	if typ, err := tr.TypeOf(*r10); err != nil || typ != "chore" {
		t.Fatalf("TypeOf(R0010) = (%q, %v)", typ, err)
	}
	r02, _ := tr.Get("R0002")
	if typ, err := tr.TypeOf(*r02); err != nil || typ != "?" {
		t.Fatalf("TypeOf(R0002) = (%q, %v)", typ, err)
	}
	if typ, err := tr.TypeOf(*item); err != nil || typ != "chore" {
		t.Fatalf("TypeOf(c0020) = (%q, %v)", typ, err)
	}

	if n, err := tr.NextNumber(store.KindIssue, []string{"c0025"}); err != nil || n != 30 {
		t.Fatalf("NextNumber = %d, %v", n, err)
	}
	if n, err := tr.NextAbove(store.KindIssue, []string{"c0025", "R0099"}); err != nil || n != 26 {
		t.Fatalf("NextAbove = %d, %v", n, err)
	}

	// SetFront atomic write + ReadFront confinement
	if err := tr.SetFront(item.Doc, "status", "active-a-b-c"); err != nil {
		t.Fatalf("SetFront: %v", err)
	}
	fm, err := tr.ReadFront(item.Doc)
	if err != nil {
		t.Fatalf("ReadFront: %v", err)
	}
	if v, ok := fm.Get("status"); !ok || v != "active-a-b-c" {
		t.Fatalf("status = (%q, %v)", v, ok)
	}
	for _, escape := range []string{"../x.md", "/etc/passwd", ".trackers/../../x.md", ""} {
		if _, err := tr.ReadFront(escape); err == nil {
			t.Errorf("ReadFront(%q) succeeded", escape)
		}
		if err := tr.SetFront(escape, "status", "x"); err == nil {
			t.Errorf("SetFront(%q) succeeded", escape)
		}
	}

	// Error cases: missing slug, missing doc, legacy doc, duplicate ID
	writeTrackerFile(t, base, ".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\n---\n")
	if _, err := tr.Find("c0030"); err == nil || !strings.Contains(err.Error(), "has no slug:") {
		t.Fatalf("missing slug err = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(base, ".trackers/z-nile/issues/c0031"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Find("c0031"); err == nil || !strings.Contains(err.Error(), "has no c0031.md") {
		t.Fatalf("missing doc err = %v", err)
	}
	writeTrackerFile(t, base, ".trackers/z-nile/issues/c0032/c0032-old.md", "---\nid: c0032\nslug: old\n---\n")
	if _, err := tr.Find("c0032"); err == nil || !strings.Contains(err.Error(), "legacy document name") {
		t.Fatalf("legacy doc err = %v", err)
	}
	writeTrackerFile(t, base, ".trackers/pickman/issues/c0020/c0020.md", "---\nid: c0020\nslug: dup\n---\n")
	if _, err := tr.Find("c0020"); err == nil || !strings.Contains(err.Error(), "duplicate id c0020") {
		t.Fatalf("duplicate id err = %v", err)
	}
}

func TestSnapshotSinglePassAndWithSnapshot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeTrackerFile(t, base, "z-nile/projects.toml", `
retired = []

[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`)
	writeTrackerFile(t, base, ".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\nslug: main\n---\n")
	writeTrackerFile(t, base, ".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\nslug: two\nraft: R0010\n---\n")
	writeTrackerFile(t, base, ".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\nslug: one\nraft: R0010\n---\n")
	writeTrackerFile(t, base, ".trackers/z-nile/issues/done/c0005/c0005.md", "---\nid: c0005\ntype: chore\nslug: old\n---\n")

	tr, err := store.OpenTracker(base)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := tr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Issues) != 3 || len(snap.Rafts) != 1 {
		t.Fatalf("snap counts = %d issues, %d rafts", len(snap.Issues), len(snap.Rafts))
	}
	if snap.Front["c0020"]["raft"] != "R0010" || snap.Docs[".trackers/z-nile/issues/active/c0020/c0020.md"] == "" {
		t.Fatalf("snap Front/Docs missing c0020: %+v", snap.Front["c0020"])
	}
	// Context round-trip
	if got := store.SnapshotFrom(store.WithSnapshot(t.Context(), snap)); got != snap {
		t.Fatal("SnapshotFrom did not return attached snapshot")
	}
	// Delete backing file to prove WithSnapshot serves from memory without disk reads.
	if err := os.Remove(filepath.Join(base, ".trackers/z-nile/issues/active/c0020/c0020.md")); err != nil {
		t.Fatal(err)
	}
	cached := tr.WithSnapshot(snap)
	if it, err := cached.Find("c0020"); err != nil || it == nil || it.Slug != "two" {
		t.Fatalf("cached Find(c0020) = %+v, %v", it, err)
	}
	members, err := cached.Members("R0010")
	if err != nil || len(members) != 2 || members[0].ID != "c0020" || members[1].ID != "f0010" {
		t.Fatalf("cached Members(R0010) = %+v, %v", members, err)
	}
	fm, err := cached.ReadFront(".trackers/z-nile/issues/active/c0020/c0020.md")
	if err != nil {
		t.Fatalf("cached ReadFront: %v", err)
	}
	if slug, ok := fm.Get("slug"); !ok || slug != "two" {
		t.Fatalf("cached ReadFront slug = %q, %v", slug, ok)
	}
}
