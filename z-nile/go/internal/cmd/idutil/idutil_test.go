package idutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
	"znile/internal/projects"
)

func TestRewrite(t *testing.T) {
	t.Parallel()
	idMap := map[string]string{"c0100": "c0010", "c0010": "c0001", "R0002": "R0001"}
	for text, want := range map[string]string{
		"c0100 c0010":                   "c0010 c0001",
		"c00100 xc0010 c0010x _c0010_":  "c00100 xc0010 c0010x _c0001_",
		"R0002/1/c0100":                 "R0001/1/c0010",
		"éc0010é c0010":                 "éc0001é c0001",
		"nothing":                       "nothing",
		"[c0010](../c0010/c0010.md), c": "[c0001](../c0001/c0001.md), c",
	} {
		if got := Rewrite(text, idMap); got != want {
			t.Errorf("Rewrite(%q) = %q, want %q", text, got, want)
		}
	}
}

// Issues and rafts are numbered apart, in the order of their numbers; of two kinds with one number, c goes before d and d before f.
func TestPlan(t *testing.T) {
	t.Parallel()
	got := FormatMap(Plan([]string{"f0002", "c0100", "R0009", "d0020", "c0020", "f0020", "R0004"}), "plan")
	if want := "# plan\nR0004 R0001\nR0009 R0002\nc0020 c0002\nc0100 c0005\nd0020 d0003\nf0002 f0001\nf0020 f0004\n"; got != want {
		t.Errorf("Plan = %q, want %q", got, want)
	}
}

func TestRewritePaths(t *testing.T) {
	t.Parallel()
	idMap := map[string]string{"c0010": "c0001"}
	for text, want := range map[string]string{
		"tests/acceptance/c0010 c0010":             "tests/acceptance/c0001 c0010",
		"home/tests/acceptance/c0010":              "home/tests/acceptance/c0001",
		"other/tests/acceptance/c0010":             "other/tests/acceptance/c0010",
		"x/home/tests/acceptance/c0010":            "x/home/tests/acceptance/c0010",
		"$PWD/tests/acceptance/c0010":              "$PWD/tests/acceptance/c0010",
		"tests/acceptance/c00100":                  "tests/acceptance/c00100",
		"\"tests/acceptance/c0010/a\" tests/accep": "\"tests/acceptance/c0001/a\" tests/accep",
		"tests/acceptance/c001":                    "tests/acceptance/c001",
	} {
		if got := RewritePaths(text, idMap, []string{"home"}); got != want {
			t.Errorf("RewritePaths(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestFormatMap(t *testing.T) {
	t.Parallel()
	if got := FormatMap(map[string]string{"f0002": "f0003", "c0001": "c0001"}, "why"); got != "# why\nc0001 c0001\nf0002 f0003\n" {
		t.Errorf("map = %q", got)
	}
}

// repo makes a repository of one project whose files are all committed but those named in loose.
func repo(t *testing.T, files map[string]string, loose ...string) (root string, env []string) {
	t.Helper()
	root, env = t.TempDir(), gittest.Env(t)
	files["z-nile/projects.toml"] = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	for rel, text := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, env, "init", "-q", "-b", "main")
	git(t, root, env, "add", "-A")
	for _, rel := range loose {
		git(t, root, env, "rm", "-q", "--cached", rel)
	}
	git(t, root, env, "commit", "-q", "-m", "seed")
	return root, env
}

func git(t *testing.T, root string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir, cmd.Env = root, env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const tracker = ".trackers/z-nile/"

func apply(t *testing.T, root string, env []string, idMap map[string]string) {
	t.Helper()
	reg, err := projects.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	found := query.ScanItems(root, reg)
	err = KeepRecords(context.Background(), root, env, idMap, func() error { return Apply(context.Background(), root, env, idMap, found) })
	if err != nil {
		t.Fatal(err)
	}
}

// TestApplyMoves pins the moves of a chain, where one item's new name is another's old one, and which files keep the ids they name.
func TestApplyMoves(t *testing.T) {
	t.Parallel()
	root, env := repo(t, map[string]string{
		tracker + "issues/c0002/c0002.md":                  "c0002 c0003",
		tracker + "issues/done/c0003/c0003.md":             "c0003",
		tracker + "rafts/R0001/R0001.md":                   "R0001 c0003",
		tracker + "rafts/R0001/stream-review-c0003-001.md": "c0003",
		tracker + "rafts/R0001/stream-refute-c0002-001.md": "loose",
		"z-nile/tests/acceptance/c0003/a.spec.luau":        "c0003",
		"z-nile/templates/doc.md":                          "c0003",
		".trackers/compaction.txt":                         "c0003 c0003\n",
		"src/a.luau":                                       "-- c0003: z-nile/tests/acceptance/c0003/a",
		"src/b.bin":                                        "tests/acceptance/c0003\x00",
		"z-nile/architecture.md":                           "c0003",
	}, tracker+"rafts/R0001/stream-refute-c0002-001.md")
	if err := os.Symlink("a.luau", filepath.Join(root, "src/link")); err != nil {
		t.Fatal(err)
	}
	git(t, root, env, "add", "src/link")
	apply(t, root, env, map[string]string{"c0002": "c0001", "c0003": "c0002", "R0001": "R0001"})
	for rel, want := range map[string]string{
		tracker + "issues/c0001/c0001.md":                  "c0001 c0002",
		tracker + "issues/done/c0002/c0002.md":             "c0002",
		tracker + "rafts/R0001/R0001.md":                   "R0001 c0002",
		tracker + "rafts/R0001/stream-review-c0002-001.md": "c0002",
		tracker + "rafts/R0001/stream-refute-c0001-001.md": "loose",
		"z-nile/tests/acceptance/c0002/a.spec.luau":        "c0003",
		"z-nile/templates/doc.md":                          "c0003",
		".trackers/compaction.txt":                         "c0003 c0003\n",
		"src/a.luau":                                       "-- c0003: z-nile/tests/acceptance/c0002/a",
		"src/b.bin":                                        "tests/acceptance/c0003\x00",
		"z-nile/architecture.md":                           "c0002",
	} {
		if got := read(t, root, rel); got != want {
			t.Errorf("%s = %q, want %q", rel, got, want)
		}
	}
	if to, err := os.Readlink(filepath.Join(root, "src/link")); err != nil || to != "a.luau" {
		t.Errorf("a link was replaced: %q, %v", to, err)
	}
}

// TestKeepRecords pins that each record that matched still does under the new ids, and one that did not still does not.
func TestKeepRecords(t *testing.T) {
	t.Parallel()
	doc := func(id, text string) string {
		return "---\nid: " + id + "\n---\n\n## Problem\n\n" + id + " " + text + "\n"
	}
	parts := func(id, text, guesses string) map[string]string {
		files := map[string]string{id + ".md": doc(id, text)}
		if guesses != "" {
			files["guesses.md"] = guesses
		}
		got, err := query.PartsOf(id, files, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	designParts := func(id, text string) map[string]string {
		got, err := query.BuildDesignReworkContract(doc(id, text), "", nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	approval := func(parts map[string]string) string {
		text, err := query.RenderApproval([]query.ApprovalRow{{When: "2026-12-01T00:00:00Z", Who: "seed", Hash: query.HashContract(parts), Parts: query.PartHashes(parts)}})
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	rework := func(stage, hash string) string {
		text, _, err := stateutil.AppendRework("", stateutil.NewReworkEntry{Stage: stage, When: "2026-12-01T00:00:00Z", Guess: "none", Rejected: hash, Owner: "no"})
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	guess, _, err := query.AppendGuess("", "design", "2026-12-01", "c0011?", "yes", "so")
	if err != nil {
		t.Fatal(err)
	}
	member := stateutil.RecordHash("c0010", map[string]string{"c0010.md": doc("c0010", "held")})
	root, env := repo(t, map[string]string{
		tracker + "issues/c0010/c0010.md":          doc("c0010", "held"),
		tracker + "issues/c0010/approval.md":       approval(parts("c0010", "held", "")),
		tracker + "issues/c0010/rework.md":         rework("design", query.HashContract(designParts("c0010", "held"))),
		tracker + "issues/c0011/c0011.md":          doc("c0011", "guessed"),
		tracker + "issues/c0011/guesses.md":        guess,
		tracker + "issues/c0011/approval.md":       approval(parts("c0011", "guessed", "")),
		tracker + "issues/c0012/c0012.md":          doc("c0012", "changed"),
		tracker + "issues/c0012/approval.md":       approval(parts("c0012", "was", "")),
		tracker + "rafts/R0005/R0005.md":           "---\nid: R0005\ngrouped: [c0010@" + member + ", c0012@000000000000]\n---\n",
		tracker + "rafts/R0005/design-review-1.md": "Grouped: [c0010@" + member + "]\n",
		tracker + "rafts/R0005/review-001.md":      "c0010@" + member,
	})
	apply(t, root, env, map[string]string{"c0010": "c0001", "c0011": "c0002", "c0012": "c0003", "R0005": "R0001"})

	standing := func(id, text, guesses string) string {
		return query.ApprovalStanding(read(t, root, tracker+"issues/"+id+"/approval.md"), parts(id, text, guesses))
	}
	if got := standing("c0001", "held", ""); got != query.ApprovalHolds {
		t.Errorf("the approval that held is %s", got)
	}
	if got := standing("c0002", "guessed", read(t, root, tracker+"issues/c0002/guesses.md")); got != query.ApprovalGuesses {
		t.Errorf("the approval with a guess recorded since is %s", got)
	}
	if got := standing("c0003", "changed", ""); got != query.ApprovalStale {
		t.Errorf("the stale approval is %s", got)
	}
	if got := read(t, root, tracker+"issues/c0001/rework.md"); !strings.Contains(got, query.HashContract(designParts("c0001", "held"))) {
		t.Errorf("rework.md does not name the 5-section design contract it rejected: %s", got)
	}
	now := stateutil.RecordHash("c0001", map[string]string{"c0001.md": doc("c0001", "held")})
	if got := read(t, root, tracker+"rafts/R0001/R0001.md"); !strings.Contains(got, "grouped: [c0001@"+now+", c0003@000000000000]") {
		t.Errorf("the raft = %s", got)
	}
	if got := read(t, root, tracker+"rafts/R0001/design-review-1.md"); got != "Grouped: [c0001@"+now+"]\n" {
		t.Errorf("the coherence review = %s", got)
	}
	if got := read(t, root, tracker+"rafts/R0001/review-001.md"); got != "c0001@"+member {
		t.Errorf("another review's record changed: %s", got)
	}
}

func TestResealRework(t *testing.T) {
	t.Parallel()
	oldC := strings.Repeat("a", 64)
	newC := strings.Repeat("b", 64)
	oldD := strings.Repeat("e", 64)
	newD := strings.Repeat("f", 64)
	otherH := strings.Repeat("c", 64)
	patch := "patch " + strings.Repeat("d", 40)
	if _, ok := ResealRework("not a rework", oldC, newC, oldD, newD); ok {
		t.Error("a text that does not parse was resealed")
	}
	appendEntry := func(cur string, e stateutil.NewReworkEntry) string {
		t.Helper()
		next, _, err := stateutil.AppendRework(cur, e)
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	mixed := appendEntry("", stateutil.NewReworkEntry{Stage: "idea", When: "2026-12-01T00:00:00Z", Guess: "none", Rejected: oldC, Owner: "clarify"})
	mixed = appendEntry(mixed, stateutil.NewReworkEntry{Stage: "design", When: "2026-12-01T01:00:00Z", Guess: "G1", Rejected: oldD, Owner: "rethink"})
	mixed = appendEntry(mixed, stateutil.NewReworkEntry{Stage: "design", When: "2026-12-01T02:00:00Z", Guess: "none", Rejected: otherH, Owner: "older"})
	mixed = appendEntry(mixed, stateutil.NewReworkEntry{Stage: "code", When: "2026-12-01T03:00:00Z", Guess: "none", Rejected: patch, Owner: "fix"})
	got, ok := ResealRework(mixed, oldC, newC, oldD, newD)
	if !ok {
		t.Fatal("mixed rework was not resealed")
	}
	entries, err := stateutil.ParseRework(got)
	if err != nil {
		t.Fatalf("resealed rework failed ParseRework: %v\n%s", err, got)
	}
	if len(entries) != 4 || entries[0].Rejected != newC || entries[1].Rejected != newD || entries[2].Rejected != otherH || entries[3].Rejected != patch {
		t.Errorf("resealed entries = %+v", entries)
	}
	// Design-only rewrite: 3-section contract hash unchanged, 5-section design hash changed.
	designOnly, ok := ResealRework(mixed, oldC, oldC, oldD, newD)
	if !ok {
		t.Fatal("design-only rewrite was not resealed")
	}
	dEntries, err := stateutil.ParseRework(designOnly)
	if err != nil {
		t.Fatalf("design-only resealed rework failed ParseRework: %v\n%s", err, designOnly)
	}
	if dEntries[0].Rejected != oldC || dEntries[1].Rejected != newD || dEntries[2].Rejected != otherH || dEntries[3].Rejected != patch {
		t.Errorf("design-only resealed entries = %+v", dEntries)
	}
	codeOnly := appendEntry("", stateutil.NewReworkEntry{Stage: "code", When: "2026-12-01T03:00:00Z", Guess: "none", Rejected: patch, Owner: "fix"})
	for name, tc := range map[string]struct{ text, oldC, newC, oldD, newD string }{
		"uppercase newHash": {mixed, oldC, strings.Repeat("B", 64), oldD, strings.Repeat("F", 64)},
		"short newHash":     {mixed, oldC, strings.Repeat("b", 63), oldD, strings.Repeat("f", 63)},
		"non-hex newHash":   {mixed, oldC, strings.Repeat("g", 64), oldD, strings.Repeat("z", 64)},
		"empty oldHash":     {mixed, "", newC, "", newD},
		"empty newHash":     {mixed, oldC, "", oldD, ""},
		"equal hashes":      {mixed, oldC, oldC, oldD, oldD},
		"unmatched oldHash": {mixed, strings.Repeat("9", 64), newC, strings.Repeat("8", 64), newD},
		"code only":         {codeOnly, patch, newC, patch, newD},
	} {
		if res, ok := ResealRework(tc.text, tc.oldC, tc.newC, tc.oldD, tc.newD); ok || res != "" {
			t.Errorf("%s: ResealRework returned (%q, %v), want (\"\", false)", name, res, ok)
		}
	}
}

func TestCleanTree(t *testing.T) {
	t.Parallel()
	root, env := repo(t, map[string]string{"a": "a"})
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cache/x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RefuseDirty(ctx, root, env, "it"); err != nil {
		t.Errorf("the scratch folder counts as a change: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "b"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RefuseDirty(ctx, root, env, "it"); err == nil || err.Error() != "it: the working tree is not clean" {
		t.Errorf("an untracked file = %v", err)
	}
	if err := CommitAll(ctx, root, env, "all"); err != nil {
		t.Fatal(err)
	}
	if !Tracked(ctx, root, env, "b") || Tracked(ctx, root, env, ".cache/x") {
		t.Error("the commit took the wrong files")
	}
	if _, err := Git(ctx, root, env, "rev-parse", "gone"); err == nil || !strings.Contains(err.Error(), "unknown revision") {
		t.Errorf("git's own words are lost: %v", err)
	}
}

// The engine's scratch folder is no change of the tree, and a commit of everything leaves it out, whether git ignores it or not.
func TestCommitAllLeavesScratchOut(t *testing.T) {
	t.Parallel()
	for _, ignored := range []bool{false, true} {
		files := map[string]string{"a": "1"}
		if ignored {
			files[".gitignore"] = ".cache\n"
		}
		root, env := repo(t, files)
		if err := os.Mkdir(filepath.Join(root, ".cache"), 0o755); err != nil {
			t.Fatal(err)
		}
		for rel, text := range map[string]string{".cache/x": "scratch", "a": "2", "b": "new"} {
			if err := os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := CommitAll(context.Background(), root, env, "all"); err != nil {
			t.Errorf("ignored %v: %v", ignored, err)
			continue
		}
		if got := gittest.Run(t, root, env, "show", "--format=", "--name-only", "HEAD"); got != "a\nb" {
			t.Errorf("ignored %v: committed %q", ignored, got)
		}
		if err := RefuseDirty(context.Background(), root, env, "x"); err != nil {
			t.Errorf("ignored %v: %v", ignored, err)
		}
	}
}
