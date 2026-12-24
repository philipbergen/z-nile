package query_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func runGitQ(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0546",
		"GIT_AUTHOR_EMAIL=c0546@example.invalid",
		"GIT_COMMITTER_NAME=c0546",
		"GIT_COMMITTER_EMAIL=c0546@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFileQ(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func scrubbedQueryEnv(base []string) []string {
	out := make([]string, 0, len(base))
	for _, kv := range base {
		if strings.HasPrefix(kv, "ZN_BIND_MEMBERS=") || strings.HasPrefix(kv, "ZN_BIND_EARLY=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func execQueryQ(dir string, env []string, name string, args ...string) (int, string, string, bool) {
	if env == nil {
		env = scrubbedQueryEnv(os.Environ())
	}
	var out, errOut bytes.Buffer
	code, handled := query.Run(context.Background(), name, args, query.Options{
		Dir:    dir,
		Env:    env,
		Stdout: &out,
		Stderr: &errOut,
	})
	return code, out.String(), errOut.String(), handled
}

func TestHandlesAndSpecTraceAndGuard(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"find", "members", "list", "stamp", "guesses", "prompt", "raft-plan", "rounds", "workstreams"} {
		if !query.Handles(cmd) {
			t.Fatalf("Handles(%q) = false, want true", cmd)
		}
	}
	for _, cmd := range []string{"status", "audit", "new", "done", ""} {
		if query.Handles(cmd) {
			t.Fatalf("Handles(%q) = true, want false", cmd)
		}
	}
	if code, _, _, handled := execQueryQ(".", nil, "status"); handled || code != 0 {
		t.Fatalf("Run(status) = (%d, %v), want (0, false)", code, handled)
	}

	// Bad ZN_SPEC_TRACE exits 2 with zn: prefix
	dir := t.TempDir()
	code, _, errOut, handled := execQueryQ(dir, []string{"ZN_SPEC_TRACE=/not-a-cache/x"}, "stamp", "new")
	if !handled || code != 2 || !strings.Contains(errOut, "zn: ZN_SPEC_TRACE") {
		t.Fatalf("bad ZN_SPEC_TRACE = (%d, %q, %v)", code, errOut, handled)
	}

	// Non-READ_ONLY commands (prompt, raft-plan, rounds) enforce GuardRepoRoot
	parent := t.TempDir()
	physParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		t.Fatal(err)
	}
	runGitQ(t, physParent, "init", "-q", "-b", "main")
	sub := filepath.Join(physParent, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, guarded := range []string{"prompt", "raft-plan", "rounds"} {
		c, _, e, h := execQueryQ(sub, os.Environ(), guarded)
		if !h || c != 1 || !strings.Contains(e, "refusing to run") {
			t.Fatalf("guarded %s in subdir = (%d, %q, %v)", guarded, c, e, h)
		}
	}
}

func TestBasicQueryCommands(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	mainDir := filepath.Join(physBase, "main")
	wtDir := filepath.Join(physBase, "wt")
	runGitQ(t, physBase, "init", "-q", "-b", "main", mainDir)

	writeFileQ(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileQ(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Prepared solo\nslug: prepared-solo\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-07\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n")
	writeFileQ(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Active item\nslug: active-item\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-07\nstatus: active-jolly-falcon-lynx\n---\n\n# c0020\n")
	writeFileQ(t, filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Active raft\nslug: active-raft\nsingle: true\nissues: [c0020]\ndesign: ready\ncreated: 2026-12-07\nstatus: active-jolly-falcon-lynx\n---\n\n# R0010\n")
	runGitQ(t, mainDir, "add", "-A")
	runGitQ(t, mainDir, "commit", "-qm", "seed")
	runGitQ(t, physBase, "clone", "--bare", "-q", mainDir, bare)
	runGitQ(t, mainDir, "remote", "add", "origin", bare)
	runGitQ(t, mainDir, "fetch", "-q", "origin", "main")
	runGitQ(t, mainDir, "worktree", "add", "-q", "-b", "wt-branch", wtDir)

	// find
	c, o, e, _ := execQueryQ(mainDir, nil, "find", "c0010")
	if c != 0 || strings.TrimSpace(o) != ".trackers/z-nile/issues/c0010" || e != "" {
		t.Fatalf("find c0010 = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(mainDir, []string{"ZN_TOP=" + mainDir, "ZN_CWD=pickman"}, "find", "c0010")
	if c != 0 || strings.TrimSpace(o) != "../.trackers/z-nile/issues/c0010" {
		t.Fatalf("find subdir = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(mainDir, []string{"ZN_ABSOLUTE_PATHS=1"}, "find", "c0010")
	if c != 0 || strings.TrimSpace(o) != mainDir+"/.trackers/z-nile/issues/c0010" {
		t.Fatalf("find abs = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(mainDir, nil, "find")
	if c != 1 || strings.TrimSpace(e) != "usage: find <id>" {
		t.Fatalf("find no args = (%d, %q)", c, e)
	}
	c, _, e, _ = execQueryQ(mainDir, nil, "find", "bogus")
	if c != 1 || strings.TrimSpace(e) != "tracker find: not a tracker id: bogus (expected f0010, d0020, c0030 or R0010)" {
		t.Fatalf("find bogus = (%d, %q)", c, e)
	}
	c, _, e, _ = execQueryQ(mainDir, nil, "find", "c9999")
	if c != 1 || strings.TrimSpace(e) != "tracker find: no such tracker item: c9999" {
		t.Fatalf("find missing = (%d, %q)", c, e)
	}

	// members
	c, o, e, _ = execQueryQ(mainDir, nil, "members", "R0010")
	if c != 0 || strings.TrimSpace(o) != ".trackers/z-nile/issues/active/c0020" || e != "" {
		t.Fatalf("members R0010 = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(mainDir, nil, "members", "R9999")
	if c != 0 || o != "" || e != "" {
		t.Fatalf("members R9999 = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(mainDir, nil, "members")
	if c != 1 || strings.TrimSpace(e) != "usage: members <R-id>" {
		t.Fatalf("members no args = (%d, %q)", c, e)
	}

	// stamp
	c, o, e, _ = execQueryQ(mainDir, nil, "stamp", "closed")
	if c != 0 || !strings.HasPrefix(o, "closed-") || e != "" {
		t.Fatalf("stamp closed = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(mainDir, nil, "stamp", "new-amber-otter-lynx")
	if c != 0 || !strings.HasPrefix(o, "new-amber-otter-lynx-") || e != "" {
		t.Fatalf("stamp stamped = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(mainDir, nil, "stamp", "bogus")
	if c != 1 || strings.TrimSpace(e) != "usage: stamp <new|preparing|prepared|active|done>" {
		t.Fatalf("stamp bogus = (%d, %q)", c, e)
	}

	// raft-plan
	wantSkip := "skip c0010: standalone (no coupled siblings): ./zn ready c0010 readies it alone"
	c, o, e, _ = execQueryQ(wtDir, nil, "raft-plan")
	if c != 0 || strings.TrimSpace(o) != wantSkip || e != "" {
		t.Fatalf("raft-plan = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(mainDir, nil, "raft-plan", "--apply")
	if c != 1 || !strings.Contains(e, "raft-plan --apply must run inside a worktree") {
		t.Fatalf("raft-plan --apply in main = (%d, %q)", c, e)
	}
	c, o, e, _ = execQueryQ(wtDir, nil, "raft-plan", "--apply")
	if c != 0 || strings.TrimSpace(o) != wantSkip || e != "" {
		t.Fatalf("raft-plan --apply in wt = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(wtDir, nil, "raft-plan", "extra")
	if c != 1 || strings.TrimSpace(e) != "usage: raft-plan [--apply]" {
		t.Fatalf("raft-plan extra = (%d, %q)", c, e)
	}

	// prompt
	c, _, e, _ = execQueryQ(wtDir, nil, "prompt", "c0010")
	if c != 1 || strings.TrimSpace(e) != "prompt takes a raft id (an issue's raft: ./zn find <id>)" {
		t.Fatalf("prompt issue id = (%d, %q)", c, e)
	}
	c, _, e, _ = execQueryQ(wtDir, nil, "prompt", "R9999")
	if c != 1 || strings.TrimSpace(e) != "R9999 is not readied: run /z-ready R9999 (./zn ready R9999) in the main checkout" {
		t.Fatalf("prompt unreadied = (%d, %q)", c, e)
	}
	c, _, e, _ = execQueryQ(wtDir, nil, "prompt", "R0010")
	if c != 1 || strings.TrimSpace(e) != "no prompt for R0010: run ./zn ready R0010 in the main checkout to regenerate it" {
		t.Fatalf("prompt missing file = (%d, %q)", c, e)
	}
	promptFile := filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "prompt.md")
	writeFileQ(t, promptFile, "RAW PROMPT\nNO TRAILING LF")
	c, o, e, _ = execQueryQ(wtDir, nil, "prompt", "R0010")
	if c != 0 || o != "RAW PROMPT\nNO TRAILING LF" || e != "" {
		t.Fatalf("prompt body = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(wtDir, nil, "prompt", "R0010", "--path")
	if c != 0 || strings.TrimSpace(o) != promptFile || e != "" {
		t.Fatalf("prompt --path = (%d, %q, %q)", c, o, e)
	}
}

// serial: uses t.Setenv
func TestExecQueryQScrubsAmbientBindEnvAndKeepsExplicitOverride(t *testing.T) {
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	mainDir := filepath.Join(physBase, "main")
	runGitQ(t, physBase, "init", "-q", "-b", "main", mainDir)
	writeFileQ(t, filepath.Join(mainDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileQ(t, filepath.Join(mainDir, ".trackers", "z-nile", "issues", "active", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Active item\nslug: active-item\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-07\nstatus: active-jolly-falcon-lynx\n---\n\n# c0020\n")
	writeFileQ(t, filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Active raft\nslug: active-raft\nsingle: true\nissues: [c0020]\ndesign: ready\ncreated: 2026-12-07\nstatus: active-jolly-falcon-lynx\n---\n\n# R0010\n")
	runGitQ(t, mainDir, "add", "-A")
	runGitQ(t, mainDir, "commit", "-qm", "seed")

	t.Setenv("ZN_BIND_MEMBERS", "c0999")
	t.Setenv("ZN_BIND_EARLY", "1")

	c, o, e, _ := execQueryQ(mainDir, nil, "members", "R0010")
	if c != 0 || strings.TrimSpace(o) != ".trackers/z-nile/issues/active/c0020" || e != "" {
		t.Fatalf("execQueryQ(nil) leaked ambient bind env: (%d, %q, %q)", c, o, e)
	}

	c, o, e, _ = execQueryQ(mainDir, []string{"ZN_BIND_MEMBERS=c0999"}, "members", "R0010")
	if c != 1 || !strings.Contains(e, "ZN_BIND_MEMBERS: c0999 is not a member of R0010") {
		t.Fatalf("execQueryQ(explicit override) = (%d, %q, %q), want refusal naming c0999", c, o, e)
	}
}
