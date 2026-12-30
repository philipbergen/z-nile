package questions

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeFixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T, projects []string) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	var b strings.Builder
	for _, p := range projects {
		b.WriteString("[[project]]\nname = \"" + p + "\"\nroot = \".trackers/" + p + "\"\n\n")
		writeFixture(t, filepath.Join(dir, ".trackers", p, "issues", ".gitkeep"), "")
		writeFixture(t, filepath.Join(dir, ".trackers", p, "rafts", ".gitkeep"), "")
	}
	writeFixture(t, filepath.Join(dir, "z-nile", "projects.toml"), b.String())
	gitCmd(t, dir, "add", "-A")
	gitCmd(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func runCmd(root string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		RepoRoot: root,
		Environ:  os.Environ(),
		Stdout:   &out,
		Stderr:   &errOut,
	}
	code := Run(context.Background(), env, args)
	return code, out.String(), errOut.String()
}

func TestRunFlagsAndUsage(t *testing.T) {
	t.Parallel()
	root := newRepo(t, []string{"alpha"})

	code, out, errOut := runCmd(root, "--help")
	if code != 0 || !strings.Contains(out, "usage: zn questions") || errOut != "" {
		t.Fatalf("--help: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCmd(root, "-h")
	if code != 0 || !strings.Contains(out, "usage: zn questions") || errOut != "" {
		t.Fatalf("-h: exit %d out=%q err=%q", code, out, errOut)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--unknown"}, "--unknown"},
		{[]string{"--project"}, "--project"},
		{[]string{"--project", "alpha", "--project", "alpha"}, "--project"},
		{[]string{"--project=alpha", "--project", "alpha"}, "--project"},
		{[]string{"--project", "missing"}, "missing"},
		{[]string{"positional"}, "positional"},
	} {
		c, o, e := runCmd(root, tc.args...)
		if c != 2 || !strings.Contains(e, tc.want) {
			t.Errorf("%v: exit %d out=%q err=%q (want exit 2 naming %q)", tc.args, c, o, e, tc.want)
		}
	}
}

func TestRunMissingDispatchDirAndUnknownDispatchID(t *testing.T) {
	t.Parallel()
	root := newRepo(t, []string{"alpha"})
	code, out, errOut := runCmd(root)
	if code != 0 || !strings.Contains(out, "Open: 0") || !strings.Contains(out, "No open questions.") || errOut != "" {
		t.Fatalf("missing dispatch dir: exit %d out=%q err=%q", code, out, errOut)
	}

	// Dispatch questions.md for an ID with no tracker folder is stale ("missing") by default and labeled under --all.
	writeFixture(t, filepath.Join(root, ".cache", "dispatch", "f9999", "questions.md"), "## Q1: Orphan question?\n")
	code, out, errOut = runCmd(root)
	if code != 0 || strings.Contains(out, "f9999") || !strings.Contains(out, "Open: 0") || !strings.Contains(out, "skipped stale: 1") {
		t.Fatalf("orphan dispatch item should be skipped as stale by default: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCmd(root, "--all")
	if code != 0 || !strings.Contains(out, "f9999") || !strings.Contains(out, "[stale: missing]") {
		t.Fatalf("orphan dispatch item should appear with [stale: missing] under --all: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runCmd(root, "--project", "alpha")
	if code != 0 || strings.Contains(out, "f9999") || !strings.Contains(out, "Open: 0") {
		t.Fatalf("--project alpha should exclude unknown-project dispatch item: exit %d out=%q", code, out)
	}
}

func TestRunStaleEmptyBacklogRaft(t *testing.T) {
	t.Parallel()
	root := newRepo(t, []string{"alpha"})
	writeFixture(t, filepath.Join(root, ".trackers/alpha/issues/c0010/c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Live\nslug: live\nstatus: preparing-a-b-c\n---\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/rafts/R0020/R0020.md"),
		"---\nid: R0020\ntype: feature\ntitle: Empty\nslug: empty\nissues: []\nstatus: new-a-b-c\n---\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/rafts/R0021/R0021.md"),
		"---\nid: R0021\ntype: feature\ntitle: Empty spaced\nslug: empty-spaced\nissues: [ ]\nstatus: new-a-b-c\n---\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/rafts/R0022/R0022.md"),
		"---\nid: R0022\ntype: feature\ntitle: Non-empty\nslug: non-empty\nissues: [c0010]\nstatus: new-a-b-c\n---\n")
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "commit", "-q", "-m", "rafts")

	writeFixture(t, filepath.Join(root, ".cache/dispatch/R0020/questions.md"), "## Q1: Empty q?\n")
	writeFixture(t, filepath.Join(root, ".cache/dispatch/R0021/questions.md"), "## Q1: Empty spaced q?\n")
	writeFixture(t, filepath.Join(root, ".cache/dispatch/R0022/questions.md"), "## Q1: Non-empty q?\n")

	code, out, errOut := runCmd(root)
	if code != 0 {
		t.Fatalf("default run: exit %d err=%q", code, errOut)
	}
	if !strings.Contains(out, "R0022") || !strings.Contains(out, "skipped stale: 2") {
		t.Errorf("unexpected default output:\n%s", out)
	}
	for _, stale := range []string{"R0020", "R0021"} {
		if strings.Contains(out, stale) {
			t.Errorf("default output leaked empty raft %s:\n%s", stale, out)
		}
	}

	code, allOut, errOut := runCmd(root, "--all")
	if code != 0 {
		t.Fatalf("--all run: exit %d err=%q", code, errOut)
	}
	for _, want := range []string{"R0020", "[stale: empty-raft]", "R0021", "R0022"} {
		if !strings.Contains(allOut, want) {
			t.Errorf("--all output missing %q:\n%s", want, allOut)
		}
	}
}

func TestRunStaleFilteringAndWorktreeMainRoot(t *testing.T) {
	t.Parallel()
	mainDir := newRepo(t, []string{"alpha", "beta"})
	writeFixture(t, filepath.Join(mainDir, ".trackers/alpha/issues/c0010/c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Live\nslug: live\nstatus: preparing-a-b-c\n---\n")
	writeFixture(t, filepath.Join(mainDir, ".trackers/alpha/issues/done/c0020/c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Done\nslug: done\nstatus: done-a-b-c\n---\n")
	writeFixture(t, filepath.Join(mainDir, ".trackers/alpha/rafts/retired/R0030/R0030.md"),
		"---\nid: R0030\ntype: feature\ntitle: Retired\nslug: retired\nstatus: retired-a-b-c\n---\n")
	writeFixture(t, filepath.Join(mainDir, ".trackers/alpha/issues/c0040/c0040.md"),
		"---\nid: c0040\ntype: chore\ntitle: Closed\nslug: closed\nstatus: closed-a-b-c\nwont_do: duplicate\n---\n")
	gitCmd(t, mainDir, "add", "-A")
	gitCmd(t, mainDir, "commit", "-q", "-m", "items")

	writeFixture(t, filepath.Join(mainDir, ".cache/dispatch/c0010/questions.md"), "## Q1: Live q?\n")
	writeFixture(t, filepath.Join(mainDir, ".cache/dispatch/c0020/questions.md"), "## Q1: Done q?\n")
	writeFixture(t, filepath.Join(mainDir, ".cache/dispatch/R0030/questions.md"), "## Q1: Retired q?\n")
	writeFixture(t, filepath.Join(mainDir, ".cache/dispatch/c0040/questions.md"), "## Q1: Closed q?\n")

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitCmd(t, mainDir, "worktree", "add", "-q", "-b", "topic", wtDir, "main")

	code, out, errOut := runCmd(wtDir)
	if code != 0 {
		t.Fatalf("worktree run: exit %d err=%q", code, errOut)
	}
	if !strings.Contains(out, "c0010") || !strings.Contains(out, "skipped stale: 3") {
		t.Errorf("unexpected default worktree output:\n%s", out)
	}
	for _, stale := range []string{"c0020", "R0030", "c0040"} {
		if strings.Contains(out, stale) {
			t.Errorf("default output leaked stale %s:\n%s", stale, out)
		}
	}

	code, allOut, errOut := runCmd(wtDir, "--all")
	if code != 0 {
		t.Fatalf("worktree --all: exit %d err=%q", code, errOut)
	}
	for _, want := range []string{"c0010", "c0020", "stale: done", "R0030", "stale: retired", "c0040", "stale: closed"} {
		if !strings.Contains(allOut, want) {
			t.Errorf("--all missing %q:\n%s", want, allOut)
		}
	}
}

func TestRunStaleOpenHumanFiltering(t *testing.T) {
	t.Parallel()
	root := newRepo(t, []string{"alpha"})
	writeFixture(t, filepath.Join(root, ".trackers/alpha/issues/f0010/f0010.md"),
		"---\nid: f0010\ntype: feature\ntitle: Live open\nslug: live-open\nstatus: preparing-a-b-c\n---\n\n## Open to the human\n- F1: Live bullet.\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/issues/done/c0020/c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Done open\nslug: done-open\nstatus: done-a-b-c\n---\n\n## Open to the human\n- F1: Stale done bullet.\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/issues/done/c0021/c0021.md"),
		"---\nid: c0021\ntype: chore\ntitle: Done empty\nslug: done-empty\nstatus: done-a-b-c\n---\n\n## Open to the human\nnone\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/rafts/retired/R0030/R0030.md"),
		"---\nid: R0030\ntype: feature\ntitle: Retired open\nslug: retired-open\nstatus: retired-a-b-c\n---\n\n## Open to the human\n- F1: Stale retired bullet.\n")
	writeFixture(t, filepath.Join(root, ".trackers/alpha/issues/c0040/c0040.md"),
		"---\nid: c0040\ntype: chore\ntitle: Closed open\nslug: closed-open\nstatus: closed-a-b-c\nwont_do: superseded\n---\n\n## Open to the human\n- F1: Stale closed bullet.\n")
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "commit", "-q", "-m", "stale open human")

	code, out, errOut := runCmd(root)
	if code != 0 {
		t.Fatalf("default run: exit %d err=%q", code, errOut)
	}
	if !strings.Contains(out, "Open: 1") || !strings.Contains(out, "skipped stale: 3") || !strings.Contains(out, "Live bullet") {
		t.Errorf("default output unexpected:\n%s", out)
	}
	for _, forbid := range []string{"Stale done bullet", "Stale retired bullet", "Stale closed bullet"} {
		if strings.Contains(out, forbid) {
			t.Errorf("default output leaked %q:\n%s", forbid, out)
		}
	}

	code, allOut, errOut := runCmd(root, "--all")
	if code != 0 {
		t.Fatalf("--all run: exit %d err=%q", code, errOut)
	}
	for _, want := range []string{
		"Open: 4",
		"f0010 (open-human: F1)",
		"c0020 (open-human: F1) [stale: done]",
		"R0030 (open-human: F1) [stale: retired]",
		"c0040 (open-human: F1) [stale: closed]",
	} {
		if !strings.Contains(allOut, want) {
			t.Errorf("--all output missing %q:\n%s", want, allOut)
		}
	}
}
