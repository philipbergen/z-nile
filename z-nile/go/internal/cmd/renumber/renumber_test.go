package renumber

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

const tracker = ".trackers/z-nile/"

func issue(id string) string { return "---\nid: " + id + "\ntitle: one\nslug: one\n---\n" }

func repository(t *testing.T, more map[string]string) *gittest.Checkouts {
	t.Helper()
	files := map[string]string{
		"z-nile/projects.toml":                   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":                         "issue 30 amber-walrus-copper\nraft 40 brisk-otter-quiet\n",
		tracker + "issues/c0010/c0010.md":        issue("c0010"),
		tracker + "issues/done/c0005/c0005.md":   issue("c0005"),
		tracker + "issues/active/c0006/c0006.md": issue("c0006") + "after c0010\n",
		tracker + "rafts/R0007/R0007.md":         "---\nid: R0007\ntitle: raft\nslug: raft\nissues: []\n---\n",
	}
	for path, text := range more {
		files[path] = text
	}
	return gittest.NewCheckouts(t, files)
}

func renumberIn(c *gittest.Checkouts, args ...string) (code int, said string) {
	var out bytes.Buffer
	code = Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env, Stdout: &out, Stderr: &out}, args, Deps{})
	return code, out.String()
}

// Every refusal leaves the tree as it was. A number is taken wherever its item lies: one that is done has no folder in the backlog for the
// rename to run into.
func TestRefusals(t *testing.T) {
	t.Parallel()
	c := repository(t, map[string]string{tracker + "issues/c0011/notes.md": "a folder with no document\n", tracker + "issues/later/c0012/c0012.md": issue("c0012"),
		tracker + "issues/c0010x/c0010x.md": "", tracker + "c0013/c0013.md": issue("c0013"), "other/issues/c0014/c0014.md": issue("c0014")})
	const noItem = "is not an item directory"
	for _, row := range [][]string{ // the refusal, then the arguments
		{"c0005 already exists", "c0010", "c0005"},
		{"c0006 already exists", "c0010", "c0006"},
		{"c0011 has no c0011.md", "c0010", "c0011"},
		{usage, "c0010", ""},
		{usage, "c0010", "d0020"},
		{noItem, "other/issues/c0014"},
		{noItem, tracker + "c0013"},
		{noItem, tracker + "issues/later/c0012"},
		{noItem, tracker + "issues/c0010x"},
		{noItem, tracker + "rafts/c0010"},
		{noItem, tracker + "issues/R0007"},
		{noItem, tracker + "issues/c0011"},
		{noItem, tracker + "issues/c0010/c0010/c0010"},
		{"is done (its specs are promoted under its id)", tracker + "issues/done/c0005"},
	} {
		if code, said := renumberIn(c, row[1:]...); code != 1 || !strings.Contains(said, row[0]) || c.Git(c.Work, "status", "--porcelain") != "" {
			t.Errorf("renumber %v: exit %d, %q", row[1:], code, said)
		}
	}
}

func TestNoNumberLeft(t *testing.T) {
	t.Parallel()
	c := repository(t, map[string]string{".trackers/next": "issue 10000 amber-walrus-copper\nraft 40 brisk-otter-quiet\n"})
	if code, said := renumberIn(c, "c0010"); code != 1 || !strings.Contains(said, "no number above 9999 is free") {
		t.Errorf("exit %d, %q", code, said)
	}
}

// The next number is the counter's own for the kind. With no origin to reserve it on, it is still read against origin/main as last fetched,
// and with no origin/main at all renumber refuses rather than guess (c0052).
func TestNextNumber(t *testing.T) {
	t.Parallel()
	c := repository(t, nil)
	if code, said := renumberIn(c, "R0007"); code != 0 || !strings.Contains(said, "R0007 -> R0040") {
		t.Errorf("a raft: exit %d, %q", code, said)
	}
	offline := *c
	offline.Env = append(append([]string(nil), c.Env...), "PICKMAN_PUBLISH=0")
	if code, said := renumberIn(&offline, "c0010"); code != 0 || !strings.Contains(said, "c0010 -> c0030") {
		t.Errorf("offline: exit %d, %q", code, said)
	}
	c.Git(c.Work, "remote", "remove", "origin")
	if code, said := renumberIn(c, "c0030"); code != 1 || !strings.Contains(said, "cannot read origin/main") || !guardutil.IsDir(filepath.Join(c.Work, tracker, "issues/c0030")) {
		t.Errorf("with no origin: exit %d, %q", code, said)
	}
}

// With nothing to publish to and no counter, the next number is one above the highest of its kind in the local tree and on origin/main as
// last fetched (never fetched now, and never a local main): rafts in their own space, f, d and c in one. With no origin/main it refuses.
func TestNextAboveOriginMain(t *testing.T) {
	t.Parallel()
	c := repository(t, nil)
	c.Commit(c.Main, "ahead", map[string]string{tracker + "issues/done/d0150/d0150.md": issue("d0150"),
		tracker + "rafts/active/R0090/R0090.md": "---\nid: R0090\ntitle: raft\nslug: raft\nissues: []\n---\n"})
	c.Git(c.Main, "rm", "-q", ".trackers/next")
	c.Commit(c.Main, "no counter", nil)
	c.Git(c.Main, "push", "-q", "origin", "main")
	c.Git(c.Work, "fetch", "-q", "origin")
	c.Commit(c.Main, "a local main ahead of origin", map[string]string{tracker + "issues/c0900/c0900.md": issue("c0900")})
	if err := os.Remove(filepath.Join(c.Work, ".trackers/next")); err != nil {
		t.Fatal(err)
	}
	offline := *c
	offline.Env = append(append([]string(nil), c.Env...), "PICKMAN_PUBLISH=0")
	if code, said := renumberIn(&offline, "c0010"); code != 0 || said != "c0010 -> c0151\n" {
		t.Errorf("an issue: exit %d, %q", code, said)
	}
	if code, said := renumberIn(&offline, "R0007"); code != 0 || said != "R0007 -> R0091\n" {
		t.Errorf("a raft: exit %d, %q", code, said)
	}
	c.Git(c.Work, "update-ref", "-d", "refs/remotes/origin/main")
	if code, said := renumberIn(&offline, "c0151"); code != 1 || !strings.Contains(said, "cannot read origin/main") ||
		!guardutil.IsFile(filepath.Join(c.Work, tracker, "issues/c0151/c0151.md")) {
		t.Errorf("no origin/main: exit %d, %q", code, said)
	}
}

// Of an id two folders carry, a copy is named by its folder, and only what lies in it takes the new id: every other mention is the other copy's.
func TestACopy(t *testing.T) {
	t.Parallel()
	c := repository(t, map[string]string{tracker + "issues/active/c0010/c0010.md": issue("c0010")})
	if code, said := renumberIn(c, "c0010"); code != 1 || !strings.Contains(said, "renumber one copy by its directory") {
		t.Errorf("by its id: exit %d, %q", code, said)
	}
	if code, said := renumberIn(c, tracker+"issues/c0010/", "c0020"); code != 0 || said != "c0010 -> c0020\n" {
		t.Errorf("by its folder: exit %d, %q", code, said)
	}
	raw, err := os.ReadFile(filepath.Join(c.Work, tracker, "issues/active/c0006/c0006.md"))
	if err != nil || !strings.Contains(string(raw), "after c0010") {
		t.Errorf("another item's mention: %q, %v", raw, err)
	}
}

// A raft is named by its folder as an issue is, a document in the other kind's folder is no item, and neither the main checkout nor a tree
// older than a compaction is renumbered.
func TestWhereItRenumbers(t *testing.T) {
	t.Parallel()
	c := repository(t, map[string]string{tracker + "rafts/c0015/c0015.md": issue("c0015")})
	if code, said := renumberIn(c, tracker+"rafts/c0015"); code != 1 || !strings.Contains(said, "is not an item directory") {
		t.Errorf("an issue among the rafts: exit %d, %q", code, said)
	}
	if code, said := renumberIn(c, tracker+"rafts/R0007", "R0009"); code != 0 || said != "R0007 -> R0009\n" {
		t.Errorf("a raft by its folder: exit %d, %q", code, said)
	}
	inMain := *c
	inMain.Work = c.Main
	if code, said := renumberIn(&inMain, "c0010", "c0020"); code != 1 || !strings.Contains(said, "renumber must run inside a worktree") {
		t.Errorf("in the main checkout: exit %d, %q", code, said)
	}
	c.Commit(c.Main, "compaction", map[string]string{guardutil.MapFile: "c0011 c0001\n"})
	c.Git(c.Main, "push", "-q", "origin", "main")
	c.Git(c.Work, "fetch", "-q", "origin")
	if code, said := renumberIn(c, "c0010"); code != 1 || !strings.Contains(said, "this tree predates the compaction on origin/main") {
		t.Errorf("a tree older than the compaction: exit %d, %q", code, said)
	}
}
