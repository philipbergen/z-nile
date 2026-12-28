package query_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/projects"
)

// serial: a subprocess helper that other tests start
func TestParseTributariesAndHelpers(t *testing.T) {
	trs, err := query.ParseTributaries("# comment\n[[tributary]]\nname = \"omarchy\"\npurpose = \"Go port\"\n\n[[tributary]]\nname = 'gate'\n")
	if err != nil || len(trs) != 2 || trs[0].Name != "omarchy" || trs[0].Purpose != "Go port" || trs[1].Name != "gate" || trs[1].Purpose != "" {
		t.Fatalf("ParseTributaries valid = (%v, %v)", trs, err)
	}
	if trsEmpty, err := query.ParseTributaries("# empty\n"); err != nil || len(trsEmpty) != 0 {
		t.Fatalf("ParseTributaries empty = (%v, %v)", trsEmpty, err)
	}
	if _, err := query.ParseTributaries("other = 1\n"); err == nil || !strings.Contains(err.Error(), "unknown key other") {
		t.Fatalf("unknown top-level key err = %v", err)
	}
	if _, err := query.ParseTributaries("tributary = \"bad\"\n"); err == nil || !strings.Contains(err.Error(), "must be a list of [[tributary]] tables") {
		t.Fatalf("non-array tributary err = %v", err)
	}
	if _, err := query.ParseTributaries("[[tributary]]\nname = \"a\"\nunits = [\"c0010\"]\n"); err == nil || !strings.Contains(err.Error(), "units key") {
		t.Fatalf("units key err = %v", err)
	}
	if _, err := query.ParseTributaries("[[tributary]]\nname = \"a\"\nfoo = \"bar\"\n"); err == nil || !strings.Contains(err.Error(), "unknown key foo") {
		t.Fatalf("unknown entry key err = %v", err)
	}
	if _, err := query.ParseTributaries("[[tributary]]\npurpose = \"no name\"\n"); err == nil || !strings.Contains(err.Error(), "needs a name") {
		t.Fatalf("missing name err = %v", err)
	}
	if _, err := query.ParseTributaries("[[tributary]]\nname = \"a\"\npurpose = 123\n"); err == nil || !strings.Contains(err.Error(), "purpose that is not a string") {
		t.Fatalf("non-string purpose err = %v", err)
	}
	own, err := query.ParseTributaries("[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\ndeadline = \"2027-01-15\"\npoc = \" philip \"\nassignees = [\"alice\", \" bob \"]\n")
	if err != nil || len(own) != 1 || own[0].Deadline != "2027-01-15" || own[0].POC != "philip" || !slices.Equal(own[0].Assignees, []string{"alice", "bob"}) {
		t.Fatalf("ParseTributaries ownership = (%+v, %v)", own, err)
	}
	for _, tc := range []struct {
		toml string
		want string
	}{
		{"[[tributary]]\nname = \"ui\"\ndeadline = 20270115\n", "deadline that is not a string"},
		{"[[tributary]]\nname = \"ui\"\ndeadline = \"2026-02-30\"\n", "invalid deadline"},
		{"[[tributary]]\nname = \"ui\"\npoc = 99\n", "poc that is not a string"},
		{"[[tributary]]\nname = \"ui\"\npoc = \"   \"\n", "invalid poc"},
		{"[[tributary]]\nname = \"ui\"\nassignees = \"alice\"\n", "assignees that is not a list"},
		{"[[tributary]]\nname = \"ui\"\nassignees = [\"alice\", 1]\n", "non-string entry"},
		{"[[tributary]]\nname = \"ui\"\nassignees = [\"alice\", \"\"]\n", "empty assignee"},
		{"[[tributary]]\nname = \"ui\"\nassignees = [\"alice\", \"alice\"]\n", "duplicate assignee"},
	} {
		if _, err := query.ParseTributaries(tc.toml); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ParseTributaries(%q) err = %v, want %q", tc.toml, err, tc.want)
		}
	}

	if got := query.TributaryNameOf("", false); got != "unsorted" {
		t.Fatalf("TributaryNameOf open = %q", got)
	}
	if got := query.TributaryNameOf("", true); got != "earlier-work" {
		t.Fatalf("TributaryNameOf done = %q", got)
	}
	if got := query.TributaryNameOf("omarchy", true); got != "omarchy" {
		t.Fatalf("TributaryNameOf explicit = %q", got)
	}
	if got := query.TributaryThemesOf("unsorted", []string{"alpha", "unsorted", "beta", "alpha", "earlier-work"}); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("TributaryThemesOf = %v", got)
	}
	if got := query.TributaryThemesOf("earlier-work", []string{"", "unsorted"}); !slices.Equal(got, []string{"earlier-work"}) {
		t.Fatalf("TributaryThemesOf fallback = %v", got)
	}
}

func TestListCommandAndItemCodes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	physDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFileQ(t, filepath.Join(physDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"omarchy\"\npurpose = \"Go port\"\n\n[[tributary]]\nname = \"gate\"\npurpose = \"Gate work\"\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Main raft\nslug: main-raft\nissues: [c0010]\ntributary: omarchy\ndesign: ready\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "rafts", "retired", "R0005", "R0005.md"),
		"---\nid: R0005\ntype: chore\ntitle: Old raft\nslug: old-raft\nissues: []\nretired: R0010\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\n\ntype: chore\ntitle: First task\nslug: first-task\nraft: R0010\ntributary: gate\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0040", "c0040.md"),
		"---\nid: c0040\ntype: chore\ntitle: Closed task\nslug: closed-task\nraft:\nstatus: closed-amber-otter-lynx\nwont_do: superseded\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "pickman", "issues", "done", "f0010", "f0010.md"),
		"---\nid: f0010\ntype: feature\ntitle: Done game\nslug: done-game\nraft:\n---\n")

	// Default list hides closed, shows retired, warns shared 0010
	c, o, e, _ := execQueryQ(physDir, nil, "list")
	if c != 0 {
		t.Fatalf("list exit %d: %q", c, e)
	}
	if strings.Contains(o, "c0040") || !strings.Contains(o, "R0005  retired") || !strings.Contains(o, "R0010  backlog") || !strings.Contains(o, "c0010  backlog") {
		t.Fatalf("default list:\n%s", o)
	}
	if !strings.Contains(e, "warning: number 0010 is used by c0010, f0010") {
		t.Fatalf("missing shared-number warning: %q", e)
	}

	// Both orders of state + tributary work; repeats or unknown words fail
	c, o, _, _ = execQueryQ(physDir, nil, "list", "backlog", "gate")
	if c != 0 || !strings.Contains(o, "R0010") || strings.Contains(o, "c0010") {
		t.Fatalf("list backlog gate = (%d, %q)", c, o)
	}
	c, o, _, _ = execQueryQ(physDir, nil, "list", "gate", "backlog")
	if c != 0 || !strings.Contains(o, "R0010") || strings.Contains(o, "c0010") {
		t.Fatalf("list gate backlog = (%d, %q)", c, o)
	}
	c, _, e, _ = execQueryQ(physDir, nil, "list", "backlog", "done")
	if c != 1 || !strings.Contains(e, "is not a state or a tributary here, or repeats one") {
		t.Fatalf("list repeated state = (%d, %q)", c, e)
	}

	// list closed
	c, o, _, _ = execQueryQ(physDir, nil, "list", "closed")
	if c != 0 || !strings.Contains(o, "c0040  closed") || !strings.Contains(o, "(won't do: superseded)") {
		t.Fatalf("list closed = (%d, %q)", c, o)
	}

	// ITEM_CODES: no-document, legacy-name, no-slug, duplicate (deterministic order)
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0070", "readme.txt"), "x\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0071", "c0071-old.md"), "x\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0072", "c0072.md"), "no front\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "active", "c0010", "c0010.md"),
		"---\nid: c0010\nslug: dup\n---\n")

	reg, err := projects.Load(physDir)
	if err != nil {
		t.Fatal(err)
	}
	found := query.ScanItems(physDir, reg)
	probs := query.CheckItemCodes(physDir, found)
	var codes []string
	for _, p := range probs {
		codes = append(codes, p.Code+":"+p.Path)
	}
	joined := strings.Join(codes, "\n")
	for _, want := range []string{
		"no-document:.trackers/z-nile/issues/c0070",
		"legacy-name:.trackers/z-nile/issues/c0071",
		"no-slug:.trackers/z-nile/issues/c0072",
		"duplicate:.trackers/z-nile/issues/active/c0010",
		"duplicate:.trackers/z-nile/issues/c0010",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("CheckItemCodes missing %q in:\n%s", want, joined)
		}
	}

	// ZN_ABSOLUTE_PATHS=1 prefixes error paths in list
	c, _, e, _ = execQueryQ(physDir, []string{"ZN_ABSOLUTE_PATHS=1"}, "list")
	if c != 1 || !strings.Contains(e, "error no-slug "+physDir+"/.trackers/z-nile/issues/c0072: c0072.md has no slug:") {
		t.Fatalf("list abs error = (%d, %q)", c, e)
	}
}
