package trackerstate

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/projects"
)

var roots = []string{"tracker", ".trackers/z-nile"}

// change is one line of a raw diff: the status, the path, then optionally the new mode and the blob.
func change(status, path string, more ...string) Entry {
	e := Entry{OldMode: "100644", NewMode: "100644", OldBlob: "a1", NewBlob: "a1e", Status: status, Path: path}
	if len(more) > 0 && more[0] != "" {
		e.NewMode = more[0]
	}
	if len(more) > 1 {
		e.OldBlob, e.NewBlob = more[1], more[1]
	}
	switch status {
	case "A":
		e.OldMode, e.OldBlob = noMode, "0"
	case "D":
		e.NewMode, e.NewBlob = noMode, "0"
	}
	return e
}

func TestParse(t *testing.T) {
	t.Parallel()
	entries, err := ParseRaw(":100644 000000 abc 000 D\tsrc/guard.lua\n:000000 100644 000 abc A\ttracker/guard.lua\n")
	if err != nil || len(entries) != 2 || entries[0] != (Entry{"100644", "000000", "abc", "000", "D", "src/guard.lua"}) || entries[1].NewMode != "100644" {
		t.Errorf("ParseRaw = %+v, %v", entries, err)
	}
	if _, err := ParseRaw(":bad\n"); err == nil {
		t.Error("a line that is no raw diff line is an error")
	}
	if tree := ParseTree("100644 blob abc\ta/b c\nnoise\n"); len(tree) != 1 || tree["a/b c"] != "abc" {
		t.Errorf("ParseTree = %v", tree)
	}
}

func TestItemOf(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]Item{
		"tracker/issues/c0010/c0010.md":                  {"c0010", "tracker/issues/c0010", "c0010.md"},
		".trackers/z-nile/rafts/active/R0010/a/check.sh": {"R0010", ".trackers/z-nile/rafts/active/R0010", "a/check.sh"},
		"tracker/issues/R0010/x":                         {},
		"tracker/rafts/c0010/x":                          {},
		"tracker/issues/later/c0010/x":                   {},
		"tracker/issues/c0010":                           {},
		"other/issues/c0010/x":                           {},
		"issues/c0010/x":                                 {},
	} {
		if got, ok := ItemOf(path, roots); got != want || ok != (want != Item{}) {
			t.Errorf("ItemOf(%s) = %+v", path, got)
		}
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()
	const check, spec = "tracker/issues/c0010/check.sh", "tracker/issues/c0010/acceptance/a.spec.luau"
	locked := Options{Sequestered: true}
	rows := []struct {
		name    string
		entries []Entry
		opts    Options
		why     string // a part of the refusal, "" for an accepted change
	}{
		{"a tracker edit", []Entry{change("M", "tracker/issues/c0010/c0010.md")}, locked, ""},
		{"the counter", []Entry{change("M", Counter)}, locked, ""},
		{"an executable", []Entry{change("A", "tracker/run.sh", "100755")}, locked, ""},
		{"code renamed into a root", []Entry{change("D", "src/guard.lua"), change("A", "tracker/guard.lua")}, locked, "src/guard.lua is not tracker state"},
		{"a root's look-alike", []Entry{change("M", "tracker-x/a.md")}, locked, "not under a project root"},
		{"the counter's look-alike", []Entry{change("A", ".trackers/nextgen/evil.luau")}, locked, "not under a project root"},
		{"a link", []Entry{change("A", "tracker/link", "120000")}, locked, "mode 120000"},
		{"a submodule", []Entry{change("A", "tracker/sub", "160000")}, locked, "mode 160000"},
		{"a file made a link", []Entry{change("M", "tracker/x.sh", "120000")}, locked, "mode 120000"},
		{"git's attributes", []Entry{change("A", "tracker/.GITATTRIBUTES")}, locked, "configuration"},
		{"git's modules", []Entry{change("A", "tracker/x/.GitModules")}, locked, "configuration"},
		{"a setting that grants authority", []Entry{change("A", "tracker/issues/c0106/.models.toml")}, locked, "grants authority"},
		{"a parent component", []Entry{change("A", "tracker/../x")}, locked, `component ".."`},
		{"a dot component", []Entry{change("A", "tracker/./x")}, locked, `component "."`},
		{"an empty component", []Entry{change("A", "tracker//x")}, locked, `component ""`},
		{"git's own folder", []Entry{change("A", "tracker/.Git/config")}, locked, `component ".Git"`},
		{"an escaped byte", []Entry{change("A", `tracker/caf\303.md`)}, locked, "outside ASCII letters"},
		{"another letter", []Entry{change("A", "tracker/café.md")}, locked, "outside ASCII letters"},
		{"two paths one case apart", []Entry{change("A", "tracker/Notes.md")}, Options{Result: Tree{"tracker/Notes.md": "a", "tracker/notes.md": "b"}}, "only in case"},
		{"the watch marker", []Entry{change("M", watchPassed)}, locked, "not under a project root"},
		{"the watch marker allowed", []Entry{change("M", watchPassed), change("A", oldWatchPassed)}, Options{Allow: IsWatchPassed}, ""},
		{"another path beside the allowed marker", []Entry{change("M", "src/x")}, Options{Allow: IsWatchPassed}, "not under a project root"},
		{"an edit of one of two paths one case apart", []Entry{change("M", "tracker/Notes.md")}, Options{Result: Tree{"tracker/Notes.md": "a", "tracker/notes.md": "b"}}, ""},
		{"an allowed marker made a link", []Entry{change("A", watchPassed, "120000")}, Options{Allow: IsWatchPassed}, "mode 120000"},
		{"a caller's own rule", []Entry{change("M", "tracker/x")}, Options{Only: func(p string) string { return "not " + p }}, "not tracker/x"},

		{"a check.sh edit", []Entry{change("M", check)}, locked, "never change it"},
		{"a check.sh edit nobody locks", []Entry{change("M", check)}, Options{}, ""},
		{"a check.sh edit of the gate's own item", []Entry{change("M", check)}, Options{Sequestered: true, Own: map[string]bool{"c0010": true}}, ""},
		{"a spec edit", []Entry{change("M", spec)}, locked, "never change it"},
		{"a spec removed", []Entry{change("D", spec)}, locked, "never remove it"},
		{"a new item's check.sh", []Entry{change("A", check)}, locked, ""},
		{"a check.sh added to an item that exists", []Entry{change("A", check)},
			Options{Sequestered: true, Base: Tree{"tracker/issues/c0010/c0010.md": "d"}, Result: Tree{"tracker/issues/c0010/c0010.md": "d", check: "f"}}, "may not add one"},
		{"a folder move", []Entry{change("D", check, "", "f00d"), change("A", "tracker/issues/active/c0010/check.sh", "", "f00d")}, locked, ""},
		{"a move that changes it", []Entry{change("D", check, "", "f00d"), change("A", "tracker/issues/active/c0010/check.sh", "", "beef")}, locked, "never change it"},
		{"a decoy move", []Entry{
			change("D", "tracker/issues/c0091/c0091.md", "", "d0c"), change("A", "tracker/issues/done/c0091/c0091.md", "", "d0c"),
			change("D", "tracker/issues/c0091/check.sh", "", "f00d"), change("A", "tracker/issues/c0099/check.sh", "", "f00d"),
			change("A", "tracker/issues/done/c0091/check.sh", "", "beef"),
		}, locked, "c0091/check.sh is sequestered"},
		{"a spec moved to another item", []Entry{
			change("D", "tracker/issues/c0091/acceptance/hard.spec.luau", "", "5bec"), change("A", "tracker/issues/c0099/acceptance/hard.spec.luau", "", "5bec"),
		}, locked, "never remove it"},
		{"an item in two folders", []Entry{change("A", "tracker/issues/active/c0010/check.sh", "", "f00d")},
			Options{Sequestered: true, Base: Tree{check: "f00d"}, Result: Tree{check: "f00d", "tracker/issues/active/c0010/check.sh": "f00d"}}, "two folders"},
		{"a document in a second folder, which locks nothing", []Entry{change("A", "tracker/issues/active/c0010/c0010.md")},
			Options{Sequestered: true, Base: Tree{"tracker/issues/c0010/c0010.md": "d"}, Result: Tree{"tracker/issues/c0010/c0010.md": "d", "tracker/issues/active/c0010/c0010.md": "d"}}, ""},
		{"a check.sh rewritten for an item that only got a second folder", []Entry{
			change("D", check, "", "aa"), change("A", "tracker/issues/active/c0010/check.sh", "", "bb"), change("A", "tracker/issues/active/c0020/c0020.md"),
		}, Options{Sequestered: true, Base: Tree{check: "aa", "tracker/issues/c0020/c0020.md": "d"},
			Result: Tree{"tracker/issues/active/c0010/check.sh": "bb", "tracker/issues/c0020/c0020.md": "d", "tracker/issues/active/c0020/c0020.md": "d"},
			Read: func(blob string) (string, bool) {
				return map[string]string{"aa": "run tracker/issues/c0020/x", "bb": "run tracker/issues/active/c0020/x"}[blob], true
			}}, "never change it"},
		{"CHECK.SH", []Entry{change("A", "tracker/issues/c0091/CHECK.SH")}, locked, "another case"},
		{"Acceptance/", []Entry{change("A", "tracker/issues/c0091/Acceptance/x.spec.luau")}, locked, "another case"},

		{"an old counter with no new one", []Entry{change("M", "z-nile/next")}, locked, ""},
		{"an old counter removed", []Entry{change("D", "z-nile/next")}, locked, "not under a project root"},
		{"an old counter beside the new one", []Entry{change("M", "z-nile/next")}, Options{Base: Tree{Counter: "c"}}, "not under a project root"},
		{"the mark of the counter's move", []Entry{change("M", "z-nile/next", "", "dead"), change("A", Counter)},
			Options{Read: func(string) (string, bool) { return Tombstone, true }}, ""},
		{"the mark with nothing to read it by", []Entry{change("M", "z-nile/next", "", "dead"), change("A", Counter)}, Options{}, "not under a project root"},
		{"the mark in a file that cannot be read", []Entry{change("M", "z-nile/next", "", "dead"), change("A", Counter)},
			Options{Read: func(string) (string, bool) { return Tombstone, false }}, "not under a project root"},
		// A run reads git.s output without its last newline: the mark is still the mark (c0524, go-migration.md item 5).
		{"the mark as a run reads it", []Entry{change("M", "z-nile/next", "", "dead"), change("A", Counter)},
			Options{Read: func(string) (string, bool) { return strings.TrimSpace(Tombstone), true }}, ""},
		{"the mark with more trimmed than its last newline", []Entry{change("M", "z-nile/next", "", "dead"), change("A", Counter)},
			Options{Read: func(string) (string, bool) { return strings.TrimSpace(Tombstone)[1:], true }}, "not under a project root"},
		{"a live old counter left by the move", []Entry{change("M", "z-nile/next", "", "dead"), change("A", Counter)},
			Options{Read: func(string) (string, bool) { return "issue 1 x\n", true }}, "not under a project root"},
	}
	for _, row := range rows {
		why := Judge(row.entries, roots, row.opts)
		if !strings.Contains(why, row.why) || (row.why == "") != (why == "") {
			t.Errorf("%s: %q, want %q", row.name, why, row.why)
		}
	}
}

// fakeGit answers from a table; a command it does not hold fails.
func fakeGit(answers map[string]string) Git {
	return func(args ...string) (string, bool) {
		out, ok := answers[strings.Join(args, " ")]
		return out, ok
	}
}

func TestCheckReadsTheMove(t *testing.T) {
	t.Parallel()
	const was, is = "tracker/issues/c0010/check.sh", "tracker/issues/active/c0010/check.sh"
	answers := map[string]string{
		"diff-tree -r --raw --no-renames --no-abbrev base tip": fmt.Sprintf(":100644 000000 aa 00 D\t%s\n:000000 100644 00 bb A\t%s", was, is),
		"ls-tree -r --full-tree base":                          "100644 blob aa\t" + was,
		"ls-tree -r --full-tree tip":                           "100644 blob bb\t" + is,
		"cat-file blob aa":                                     "run tracker/issues/c0010/acceptance/a",
		"cat-file blob bb":                                     "run tracker/issues/active/c0010/acceptance/a",
	}
	locked := Options{Sequestered: true}
	if why := Check(fakeGit(answers), "base", "tip", roots, locked); why != "" {
		t.Errorf("a move's own rewrite of check.sh is refused: %s", why)
	}
	answers["cat-file blob bb"] = "exit 0"
	if why := Check(fakeGit(answers), "base", "tip", roots, locked); !strings.Contains(why, "never change it") {
		t.Errorf("a move with one more change passes: %q", why)
	}
	for command, why := range map[string]string{
		"ls-tree -r --full-tree base":                          "could not read the trees of base..tip",
		"ls-tree -r --full-tree tip":                           "could not read the trees of base..tip",
		"diff-tree -r --raw --no-renames --no-abbrev base tip": "could not read the change base..tip",
	} {
		left := maps.Clone(answers)
		delete(left, command)
		if got := Check(fakeGit(left), "base", "tip", roots, locked); got != why {
			t.Errorf("git failing at %q: %q", command, got)
		}
	}
}

// A check.sh git cannot read is no rewrite of one that reads as empty.
func TestCheckUnreadable(t *testing.T) {
	t.Parallel()
	const was, is = "tracker/issues/c0010/check.sh", "tracker/issues/active/c0010/check.sh"
	for _, readable := range []string{"aa", "bb"} {
		git := fakeGit(map[string]string{
			"diff-tree -r --raw --no-renames --no-abbrev base tip": fmt.Sprintf(":100644 000000 aa 00 D\t%s\n:000000 100644 00 bb A\t%s", was, is),
			"ls-tree -r --full-tree base":                          "100644 blob aa\t" + was,
			"ls-tree -r --full-tree tip":                           "100644 blob bb\t" + is,
			"cat-file blob " + readable:                            "",
		})
		if why := Check(git, "base", "tip", roots, Options{Sequestered: true}); !strings.Contains(why, "never change it") {
			t.Errorf("only %s can be read: %q", readable, why)
		}
	}
}

// A change that a later commit takes back is refused at the commit that made it, judged by the registry of that commit's parent.
func TestCheckEach(t *testing.T) {
	t.Parallel()
	diff := func(base, sha string) string {
		return "diff-tree -r --raw --no-renames --no-abbrev " + base + " " + sha
	}
	git := fakeGit(map[string]string{
		"rev-list --reverse --first-parent a..c": "b\nc",
		"rev-parse --verify -q b^1":              "a",
		"rev-parse --verify -q c^1":              "b",
		"ls-tree -r --full-tree a":               "", "ls-tree -r --full-tree b": "", "ls-tree -r --full-tree c": "",
		diff("a", "b"): ":000000 100644 00 bb A\tsrc/x",
		diff("b", "c"): ":100644 000000 bb 00 D\tsrc/x",
	})
	clean := fakeGit(map[string]string{
		"rev-list --reverse --first-parent a..b": "b", "rev-parse --verify -q b^1": "a",
		"ls-tree -r --full-tree a": "", "ls-tree -r --full-tree b": "", diff("a", "b"): ":000000 100644 00 bb A\ttracker/x",
	})
	if why := CheckEach(clean, "a", "b", func(string) ([]string, bool) { return roots, true }, Options{}, nil); why != "" {
		t.Errorf("tracker state alone: %q", why)
	}
	asked := []string{}
	rootsAt := func(ref string) ([]string, bool) { asked = append(asked, ref); return roots, true }
	if why := CheckEach(git, "a", "c", rootsAt, Options{}, nil); !strings.HasPrefix(why, "b: src/x is not tracker state") {
		t.Errorf("the first bad commit is named: %q", why)
	}
	if asked[0] != "a" {
		t.Errorf("the registry is the parent's: asked %v", asked)
	}
	passed := []string{}
	if why := CheckEach(git, "a", "c", rootsAt, Options{}, func(sha string) bool { passed = append(passed, sha); return true }); why != "" || strings.Join(passed, " ") != "b c" {
		t.Errorf("commits that pass accepts: %q after %v", why, passed)
	}
	if why := CheckEach(git, "a", "c", func(string) ([]string, bool) { return nil, false }, Options{}, nil); why != "b: the registry could not be read" {
		t.Errorf("no registry: %q", why)
	}
	if why := CheckEach(git, "x", "y", rootsAt, Options{}, nil); why != "could not list x..y" {
		t.Errorf("no history: %q", why)
	}
}

func TestIsValidStagedPrepEdgeCases(t *testing.T) {
	t.Parallel()
	r := d719UnitRepo(t)
	baseRoots := []string{".trackers/z-nile"}
	doc := func(id, design, status, body string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Item " + id + "\nslug: item-" + id +
			"\nraft: \ndepends_on: []\nemergent: false\ndesign: " + design +
			"\ncreated: 2026-12-20\nidea: challenged\nrisk: normal\nstatus: " + status +
			"\n---\n\n# " + id + "\n\n" + body + "\n"
	}
	base := r.commit("", "seed", map[string]string{
		".trackers/z-nile/issues/c0200/c0200.md":        doc("c0200", "ready", "prepared-a-b-c", "v1"),
		".trackers/z-nile/issues/c0200/check.sh":        "#!/usr/bin/env bash\nfinish\n",
		".trackers/z-nile/issues/c0200/notes.md":        "notes\n",
		".trackers/z-nile/issues/c0201/c0201.md":        doc("c0201", "draft", "new-a-b-c", "draft"),
		".trackers/z-nile/issues/c0201/notes.md":        "notes\n",
		".trackers/z-nile/issues/c0202/c0202.md":        doc("c0202", "ready", "closed", "closed"),
		".trackers/z-nile/issues/active/c0203/c0203.md": doc("c0203", "ready", "active-a-b-c", "active"),
		".trackers/z-nile/issues/c0204/c0204.md":        doc("c0204", "draft", "closed-amber-walrus-copper", "closed draft"),
	}, map[string]int{".trackers/z-nile/issues/c0200/check.sh": 0o755})

	// Symbolic parent (sha+"^") works.
	reprep := r.commit(base, "tracker: prep c0200", map[string]string{
		".trackers/z-nile/issues/c0200/c0200.md":  doc("c0200", "ready", "prepared-a-b-c", "v2"),
		".trackers/z-nile/issues/c0200/helper.sh": "#!/usr/bin/env bash\necho ok\n",
	}, map[string]int{".trackers/z-nile/issues/c0200/helper.sh": 0o755})
	if id, ok := IsValidStagedPrep(r.git, reprep+"^", reprep, baseRoots); !ok || id != "c0200" {
		t.Fatalf("symbolic parent = (%q, %v), want (c0200, true)", id, ok)
	}

	// Unrelated parent SHA is rejected.
	other := r.commit(base, "other branch", map[string]string{
		".trackers/z-nile/issues/c0201/notes.md": "other\n",
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, other, reprep, baseRoots); ok {
		t.Fatalf("unrelated parent accepted as %q", id)
	}

	// Case collision on added path is rejected.
	caseCollide := r.commitCaseCollision(base, "tracker: prep c0200", ".trackers/z-nile/issues/c0200/Notes.md", "collision\n", map[string]string{
		".trackers/z-nile/issues/c0200/c0200.md": doc("c0200", "ready", "prepared-a-b-c", "v3"),
	})
	if id, ok := IsValidStagedPrep(r.git, base, caseCollide, baseRoots); ok {
		t.Fatalf("case collision accepted as %q", id)
	}

	// Sequestered name in another case is rejected.
	seqCase := r.commitCaseCollision(base, "tracker: prep c0200", ".trackers/z-nile/issues/c0200/CHECK.SH", "#!/usr/bin/env bash\nfinish\n", map[string]string{
		".trackers/z-nile/issues/c0200/c0200.md": doc("c0200", "ready", "prepared-a-b-c", "v4"),
	})
	if id, ok := IsValidStagedPrep(r.git, base, seqCase, baseRoots); ok {
		t.Fatalf("sequestered case trick accepted as %q", id)
	}

	// Status literally "closed" on parent is rejected.
	closedParent := r.commit(base, "tracker: prep c0202", map[string]string{
		".trackers/z-nile/issues/c0202/c0202.md": doc("c0202", "ready", "prepared-a-b-c", "reopen"),
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, closedParent, baseRoots); ok {
		t.Fatalf("closed parent accepted as %q", id)
	}

	// Active (non-backlog) issue is rejected.
	activeEdit := r.commit(base, "tracker: prep c0203", map[string]string{
		".trackers/z-nile/issues/active/c0203/c0203.md": doc("c0203", "ready", "prepared-a-b-c", "bad"),
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, activeEdit, baseRoots); ok {
		t.Fatalf("active issue accepted as %q", id)
	}

	// Deleting document is rejected.
	delDoc := r.commit(base, "tracker: prep c0200", nil, nil, ".trackers/z-nile/issues/c0200/c0200.md")
	if id, ok := IsValidStagedPrep(r.git, base, delDoc, baseRoots); ok {
		t.Fatalf("deleted doc accepted as %q", id)
	}

	// F1 regression: design: draft parents must still pass every structural and non-closed guard.
	validDraft := r.commit(base, "arbitrary draft subject", map[string]string{
		".trackers/z-nile/issues/c0201/c0201.md": doc("c0201", "ready", "prepared-a-b-c", "ready"),
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, validDraft, baseRoots); !ok || id != "c0201" {
		t.Fatalf("valid draft->ready with arbitrary subject = (%q, %v), want (c0201, true)", id, ok)
	}
	closedDraft := r.commit(base, "tracker: prep c0204", map[string]string{
		".trackers/z-nile/issues/c0204/c0204.md": doc("c0204", "ready", "prepared-a-b-c", "reopen"),
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, closedDraft, baseRoots); ok {
		t.Fatalf("draft+closed-* parent accepted as %q", id)
	}
	sideDraft := r.commit(base, "side draft", map[string]string{
		".trackers/z-nile/issues/c0201/notes.md": "side\n",
	}, nil)
	r.must("checkout", "-q", "--detach", base)
	r.must("merge", "-q", "--no-ff", "--no-commit", sideDraft)
	if err := os.WriteFile(filepath.Join(r.dir, ".trackers/z-nile/issues/c0201/c0201.md"), []byte(doc("c0201", "ready", "prepared-a-b-c", "merge")), 0o644); err != nil {
		t.Fatal(err)
	}
	r.must("add", "-A")
	r.must("commit", "-q", "-m", "tracker: prep c0201")
	if id, ok := IsValidStagedPrep(r.git, base, r.must("rev-parse", "HEAD"), baseRoots); ok {
		t.Fatalf("2-parent merge on draft->ready accepted as %q", id)
	}
	if id, ok := IsValidStagedPrep(r.git, other, validDraft, baseRoots); ok {
		t.Fatalf("unrelated parent on draft->ready accepted as %q", id)
	}
	execDraft := r.commit(base, "tracker: prep c0201", map[string]string{
		".trackers/z-nile/issues/c0201/c0201.md":          doc("c0201", "ready", "prepared-a-b-c", "exec"),
		".trackers/z-nile/issues/c0201/acceptance/x.luau": "--!strict\n",
	}, map[string]int{".trackers/z-nile/issues/c0201/acceptance/x.luau": 0o755})
	if id, ok := IsValidStagedPrep(r.git, base, execDraft, baseRoots); ok {
		t.Fatalf("100755 non-.sh on draft->ready accepted as %q", id)
	}
	caseDraft := r.commitCaseCollision(base, "tracker: prep c0201", ".trackers/z-nile/issues/c0201/Notes.md", "collide\n", map[string]string{
		".trackers/z-nile/issues/c0201/c0201.md": doc("c0201", "ready", "prepared-a-b-c", "case"),
	})
	if id, ok := IsValidStagedPrep(r.git, base, caseDraft, baseRoots); ok {
		t.Fatalf("case collision on draft->ready accepted as %q", id)
	}
	seqDraft := r.commitCaseCollision(base, "tracker: prep c0201", ".trackers/z-nile/issues/c0201/CHECK.SH", "#!/usr/bin/env bash\nfinish\n", map[string]string{
		".trackers/z-nile/issues/c0201/c0201.md": doc("c0201", "ready", "prepared-a-b-c", "seqcase"),
	})
	if id, ok := IsValidStagedPrep(r.git, base, seqDraft, baseRoots); ok {
		t.Fatalf("sequestered case trick on draft->ready accepted as %q", id)
	}
}

func TestApprovalRulesProtectedAndVet(t *testing.T) {
	t.Parallel()
	if !IsConfig(".trackers/z-nile/approval-rules.toml") || !IsConfig("approval-rules.toml") {
		t.Fatalf("approval-rules.toml must be treated as config")
	}
	r := d719UnitRepo(t)
	base := r.commit("", "base", map[string]string{
		"z-nile/projects.toml": "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
	}, nil)
	regAt := func(ref string) (projects.Registry, bool) {
		raw, ok := r.git("show", ref+":z-nile/projects.toml")
		if !ok {
			return projects.Registry{}, false
		}
		reg, err := projects.Parse(raw)
		return reg, err == nil
	}
	validTOML := "version = 1\n\n[[rule]]\nid = \"chore-easy\"\nstatus = \"approved\"\ntype = [\"chore\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	good := r.commit(base, "tracker: approve-rule chore-easy approve", map[string]string{
		".trackers/z-nile/approval-rules.toml": validTOML,
	}, nil)
	if ok, why := VetApprovalRulesCommit(r.git, good, regAt); !ok {
		t.Fatalf("expected valid approval-rules commit accepted, got: %s", why)
	}

	// Bad subject.
	badSubj := r.commit(base, "tracker: edit rules", map[string]string{
		".trackers/z-nile/approval-rules.toml": validTOML,
	}, nil)
	if ok, _ := VetApprovalRulesCommit(r.git, badSubj, regAt); ok {
		t.Fatalf("bad subject must be rejected")
	}

	// Multi-file commit.
	multi := r.commit(base, "tracker: approve-rule chore-easy approve", map[string]string{
		".trackers/z-nile/approval-rules.toml": validTOML,
		".trackers/z-nile/extra.txt":           "nope\n",
	}, nil)
	if ok, _ := VetApprovalRulesCommit(r.git, multi, regAt); ok {
		t.Fatalf("multi-file commit must be rejected")
	}

	// Non-human approver.
	nonHuman := r.commit(base, "tracker: approve-rule chore-easy approve", map[string]string{
		".trackers/z-nile/approval-rules.toml": strings.Replace(validTOML, "human:alice", "agent:bot", 1),
	}, nil)
	if ok, _ := VetApprovalRulesCommit(r.git, nonHuman, regAt); ok {
		t.Fatalf("non-human approved_by must be rejected")
	}

	// Invalid TOML.
	badTOML := r.commit(base, "tracker: approve-rule chore-easy approve", map[string]string{
		".trackers/z-nile/approval-rules.toml": "version = 9\n",
	}, nil)
	if ok, _ := VetApprovalRulesCommit(r.git, badTOML, regAt); ok {
		t.Fatalf("invalid TOML must be rejected")
	}

	// Delete commit.
	del := r.commit(good, "tracker: approve-rule chore-easy revoke", nil, nil, ".trackers/z-nile/approval-rules.toml")
	if ok, _ := VetApprovalRulesCommit(r.git, del, regAt); ok {
		t.Fatalf("delete commit must be rejected")
	}

	// Subject rule-id / action mismatch (e.g. claims dummy revoke while approving other-rule).
	mismatch := r.commit(good, "tracker: approve-rule dummy revoke", map[string]string{
		".trackers/z-nile/approval-rules.toml": validTOML + "\n[[rule]]\nid = \"other-rule\"\nstatus = \"approved\"\ntype = [\"defect\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n",
	}, nil)
	if ok, _ := VetApprovalRulesCommit(r.git, mismatch, regAt); ok {
		t.Fatalf("subject rule-id/action mismatch must be rejected")
	}

	// Unrelated rule mutated while updating target rule.
	secondTOML := validTOML + "\n[[rule]]\nid = \"second-rule\"\nstatus = \"approved\"\ntype = [\"defect\"]\nrisk = [\"easy\"]\napproved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"
	withTwo := r.commit(good, "tracker: approve-rule second-rule approve", map[string]string{
		".trackers/z-nile/approval-rules.toml": secondTOML,
	}, nil)
	if ok, why := VetApprovalRulesCommit(r.git, withTwo, regAt); !ok {
		t.Fatalf("adding second-rule with matching subject failed: %s", why)
	}
	mutatedOther := strings.Replace(strings.Replace(secondTOML, `status = "approved"`, `status = "revoked"`, 1), `type = ["defect"]`, `type = ["chore"]`, 1)
	mutatedOther = strings.Replace(mutatedOther, "approved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"", "decided_by = \"human:alice\"\ndecided_at = \"2026-12-24T21:00:00Z\"", 1)
	if ok, _ := VetApprovalRulesCommit(r.git, r.commit(withTwo, "tracker: approve-rule chore-easy revoke", map[string]string{
		".trackers/z-nile/approval-rules.toml": mutatedOther,
	}, nil), regAt); ok {
		t.Fatalf("mutating unrelated rule must be rejected")
	}
	// Deleting unrelated rule while revoking target rule.
	revokedOnlyFirst := strings.Replace(validTOML, `status = "approved"`, `status = "revoked"`, 1)
	revokedOnlyFirst = strings.Replace(revokedOnlyFirst, "approved_by = \"human:alice\"\napproved_at = \"2026-12-24T20:00:00Z\"", "decided_by = \"human:alice\"\ndecided_at = \"2026-12-24T21:00:00Z\"", 1)
	if ok, _ := VetApprovalRulesCommit(r.git, r.commit(withTwo, "tracker: approve-rule chore-easy revoke", map[string]string{
		".trackers/z-nile/approval-rules.toml": revokedOnlyFirst,
	}, nil), regAt); ok {
		t.Fatalf("deleting unrelated rule must be rejected")
	}
}
