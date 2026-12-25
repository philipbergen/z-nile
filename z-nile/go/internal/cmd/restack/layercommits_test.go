package restack

import (
	"strings"
	"testing"
)

func TestChangeKeyIgnoresLineNumbersAndBlobIDs(t *testing.T) {
	t.Parallel()
	patchA := strings.Join([]string{
		"diff --git a/z-nile/a.txt b/z-nile/a.txt",
		"index 1111111111111111111111111111111111111111..2222222222222222222222222222222222222222 100644",
		"--- a/z-nile/a.txt",
		"+++ b/z-nile/a.txt",
		"@@ -10 +10 @@ func foo()",
		"-old",
		"+new",
		"",
	}, "\n")
	patchB := strings.Join([]string{
		"diff --git a/z-nile/a.txt b/z-nile/a.txt",
		"index 9999999999999999999999999999999999999999..aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa 100644",
		"--- a/z-nile/a.txt",
		"+++ b/z-nile/a.txt",
		"@@ -42 +45 @@ func bar()",
		"-old",
		"+new",
		"",
	}, "\n")
	if gotA, gotB := ChangeKey(patchA, "R0010", false), ChangeKey(patchB, "R0010", false); gotA != gotB {
		t.Fatalf("expected identical keys:\nA=%q\nB=%q", gotA, gotB)
	}
}

func TestChangeKeyIgnoresRenamePathsAndSectionOrder(t *testing.T) {
	t.Parallel()
	patchA := strings.Join([]string{
		"diff --git a/z-nile/z.txt b/z-nile/z.txt",
		"index 1111..2222 100644",
		"--- a/z-nile/z.txt",
		"+++ b/z-nile/z.txt",
		"@@ -1 +1 @@",
		"+zeta",
		"diff --git a/z-nile/a.txt b/z-nile/a.txt",
		"index 3333..4444 100644",
		"--- a/z-nile/a.txt",
		"+++ b/z-nile/a.txt",
		"@@ -1 +1 @@",
		"+alpha",
		"",
	}, "\n")
	patchB := strings.Join([]string{
		"diff --git a/z-nile/renamed-a.txt b/z-nile/renamed-a.txt",
		"index 5555..6666 100644",
		"--- a/z-nile/renamed-a.txt",
		"+++ b/z-nile/renamed-a.txt",
		"@@ -9 +9 @@",
		"+alpha",
		"diff --git a/z-nile/renamed-z.txt b/z-nile/renamed-z.txt",
		"index 7777..8888 100644",
		"--- a/z-nile/renamed-z.txt",
		"+++ b/z-nile/renamed-z.txt",
		"@@ -3 +3 @@",
		"+zeta",
		"",
	}, "\n")
	if gotA, gotB := ChangeKey(patchA, "R0010", false), ChangeKey(patchB, "R0010", false); gotA != gotB {
		t.Fatalf("expected identical keys across rename/reorder:\nA=%q\nB=%q", gotA, gotB)
	}
}

func TestChangeKeyKeepsContentDashesAndModeLines(t *testing.T) {
	t.Parallel()
	patchA := strings.Join([]string{
		"diff --git a/foo.luau b/foo.luau",
		"new file mode 100644",
		"index 0000..1111",
		"--- /dev/null",
		"+++ b/foo.luau",
		"@@ -0,0 +1,2 @@",
		"+--- comment",
		"++++ not header",
		"",
	}, "\n")
	key := ChangeKey(patchA, "R0010", false)
	for _, want := range []string{"new file mode 100644", "+--- comment", "++++ not header"} {
		if !strings.Contains(key, want) {
			t.Fatalf("expected %q in ChangeKey, got:\n%s", want, key)
		}
	}
	patchB := strings.Join([]string{
		"diff --git a/foo.luau b/foo.luau",
		"new file mode 100755",
		"index 0000..1111",
		"--- /dev/null",
		"+++ b/foo.luau",
		"@@ -0,0 +1,2 @@",
		"+--- comment",
		"++++ not header",
		"",
	}, "\n")
	if key == ChangeKey(patchB, "R0010", false) {
		t.Fatal("expected mode change to alter ChangeKey")
	}
}

func TestChangeKeyKeepsRemovedCommentTripleDashAndAddedTriplePlus(t *testing.T) {
	t.Parallel()
	patchRemoved := strings.Join([]string{
		"diff --git a/foo.luau b/foo.luau",
		"index 1111..2222 100644",
		"--- a/foo.luau",
		"+++ b/foo.luau",
		"@@ -1 +0,0 @@",
		"---- removed luau comment",
		"",
	}, "\n")
	if got := ChangeKey(patchRemoved, "R0010", false); !strings.Contains(got, "---- removed luau comment") {
		t.Fatalf("expected removed comment line to stay in key, got:\n%s", got)
	}
}

func TestChangeKeySkipsOnlyOwnRaftSpendAndProvenanceWhenEnabled(t *testing.T) {
	t.Parallel()
	patch := strings.Join([]string{
		"diff --git a/.trackers/z-nile/rafts/active/R0010/spend.md b/.trackers/z-nile/rafts/active/R0010/spend.md",
		"index 1111..2222 100644",
		"--- a/.trackers/z-nile/rafts/active/R0010/spend.md",
		"+++ b/.trackers/z-nile/rafts/active/R0010/spend.md",
		"@@ -1 +1 @@",
		"+own spend",
		"diff --git a/.trackers/z-nile/rafts/active/R0099/spend.md b/.trackers/z-nile/rafts/active/R0099/spend.md",
		"index 1111..2222 100644",
		"--- a/.trackers/z-nile/rafts/active/R0099/spend.md",
		"+++ b/.trackers/z-nile/rafts/active/R0099/spend.md",
		"@@ -1 +1 @@",
		"+other spend",
		"diff --git a/.trackers/z-nile/issues/active/c0010/provenance.md b/.trackers/z-nile/issues/active/c0010/provenance.md",
		"index 1111..2222 100644",
		"--- a/.trackers/z-nile/issues/active/c0010/provenance.md",
		"+++ b/.trackers/z-nile/issues/active/c0010/provenance.md",
		"@@ -1 +1 @@",
		"+prov row",
		"diff --git a/z-nile/keep.txt b/z-nile/keep.txt",
		"index 1111..2222 100644",
		"--- a/z-nile/keep.txt",
		"+++ b/z-nile/keep.txt",
		"@@ -1 +1 @@",
		"+kept after skipped",
		"",
	}, "\n")

	withoutProv := ChangeKey(patch, "R0010", false)
	if strings.Contains(withoutProv, "+own spend") {
		t.Fatalf("expected own raft spend.md to be skipped:\n%s", withoutProv)
	}
	for _, want := range []string{"+other spend", "+prov row", "+kept after skipped"} {
		if !strings.Contains(withoutProv, want) {
			t.Fatalf("expected %q when skipProvenance=false:\n%s", want, withoutProv)
		}
	}

	withProv := ChangeKey(patch, "R0010", true)
	if strings.Contains(withProv, "+own spend") || strings.Contains(withProv, "+prov row") {
		t.Fatalf("expected own spend.md and provenance.md to be skipped when skipProvenance=true:\n%s", withProv)
	}
	for _, want := range []string{"+other spend", "+kept after skipped"} {
		if !strings.Contains(withProv, want) {
			t.Fatalf("expected %q when skipProvenance=true:\n%s", want, withProv)
		}
	}
}

func TestKeepsCommits(t *testing.T) {
	t.Parallel()
	base := []LayerCommit{
		{Subject: "c0010: one", Change: "k1"},
		{Subject: "c0010: two", Change: "k2"},
	}
	if got := KeepsCommits(base, []LayerCommit{{Subject: "c0010: one", Change: "k1"}, {Subject: "c0010: two", Change: "k2"}}); got != "" {
		t.Fatalf("expected match, got %q", got)
	}
	if got := KeepsCommits(base, []LayerCommit{{Subject: "c0010: one", Change: "k1"}}); !strings.Contains(got, `"c0010: two" is missing`) {
		t.Fatalf("unexpected missing reason: %q", got)
	}
	if got := KeepsCommits(base, append(append([]LayerCommit{}, base...), LayerCommit{Subject: "c0010: three", Change: "k3"})); !strings.Contains(got, "made 3 commits from 2") {
		t.Fatalf("unexpected extra reason: %q", got)
	}
	if got := KeepsCommits(base, []LayerCommit{base[1], base[0]}); !strings.Contains(got, `commit 1 was "c0010: one" and is "c0010: two"`) {
		t.Fatalf("unexpected swapped reason: %q", got)
	}
	if got := KeepsCommits(base, []LayerCommit{{Subject: "c0010: renamed", Change: "k1"}, base[1]}); !strings.Contains(got, `commit 1 was "c0010: one" and is "c0010: renamed"`) {
		t.Fatalf("unexpected reworded reason: %q", got)
	}
	if got := KeepsCommits(base, []LayerCommit{base[0], {Subject: "c0010: two", Change: ""}}); !strings.Contains(got, `"c0010: two" is empty on the new base`) {
		t.Fatalf("unexpected emptied reason: %q", got)
	}
	if got := KeepsCommits(base, []LayerCommit{base[0], {Subject: "c0010: two", Change: "k2-altered"}}); !strings.Contains(got, `"c0010: two" changes something else`) {
		t.Fatalf("unexpected altered reason: %q", got)
	}
}
