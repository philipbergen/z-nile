package d0805acc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func realGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(seg), "/z-nile/bin") || filepath.ToSlash(seg) == "z-nile/bin" {
			continue
		}
		p := filepath.Join(seg, "git")
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	for _, p := range []string{"/opt/homebrew/bin/git", "/usr/local/bin/git", "/usr/bin/git"} {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	t.Fatal("cannot find real git binary outside z-nile/bin")
	return ""
}

func cleanEnv(t *testing.T, home, tmp string) []string {
	t.Helper()
	gitBin := realGit(t)
	var pathParts []string
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(seg), "/z-nile/bin") || filepath.ToSlash(seg) == "z-nile/bin" {
			continue
		}
		pathParts = append(pathParts, seg)
	}
	if len(pathParts) == 0 {
		pathParts = []string{"/usr/bin", "/bin", "/usr/local/bin", "/opt/homebrew/bin"}
	}
	return []string{
		"PATH=" + strings.Join(pathParts, string(os.PathListSeparator)),
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_OPTIONAL_LOCKS=0",
		"ZN_LIVE=off",
		"ZN_ACTOR=agent:test effort high",
		"ZN_REAL_GIT=" + gitBin,
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_FENCE_SPECS=1",
	}
}

func seedSyncMergeRepo(t *testing.T, editOwnCheck bool) (string, []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	home := filepath.Join(base, "home")
	tmp := filepath.Join(base, "tmp")
	for _, d := range []string{home, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := cleanEnv(t, home, tmp)
	gitBin := realGit(t)

	mustGit := func(dir string, args ...string) string {
		t.Helper()
		out, err := runCmd(t, dir, env, gitBin, args...)
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, content string, mode os.FileMode) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}

	mustGit(base, "init", "-q", "--bare", "-b", "main", origin)
	mustGit(base, "init", "-q", "-b", "main", root)
	mustGit(root, "config", "user.name", "Test")
	mustGit(root, "config", "user.email", "test@example.invalid")
	mustGit(root, "remote", "add", "origin", origin)

	const (
		raftDir  = ".trackers/z-nile/rafts/active/R0010"
		issueDir = ".trackers/z-nile/issues/active/c0010"
		otherDir = ".trackers/z-nile/issues/c0099"
	)
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n", 0o644)
	write(".trackers/next", "issue 100 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n", 0o644)
	write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n", 0o755)
	write("z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck() { echo \"PASS  $1\"; }\nfinish() { exit 0; }\n", 0o755)
	write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\ntitle: One\nslug: one\nissues: [c0010]\ndesign: ready\nrisk: normal\nstatus: active-a-b-c\n---\n\n# R0010: One\n", 0o644)
	write(raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(issueDir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-06\nidea: challenged\nstatus: active-a-b-c\n---\n\n# c0010: One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n- D.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- acceptance/a_test.go :: runs -> AC1\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n", 0o644)
	write(issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(issueDir+"/acceptance/a_test.go", "package a\n// orig\n", 0o644)
	write(otherDir+"/c0099.md", "---\nid: c0099\ntype: chore\ntitle: Other\nslug: other\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-12-06\nidea: challenged\nstatus: new-x-y-z\n---\n\n# c0099: Other\n", 0o644)
	write(otherDir+"/check.sh", "#!/usr/bin/env bash\n# v1\nexit 0\n", 0o755)
	write(otherDir+"/acceptance/other_test.go", "package other\n// v1\n", 0o644)
	write("z-nile/a.txt", "base\n", 0o644)
	mustGit(root, "add", "-A")
	mustGit(root, "commit", "-q", "-m", "tracker: ready R0010 c0010")
	mustGit(root, "push", "-q", "-u", "origin", "main")
	mustGit(root, "remote", "set-head", "origin", "main")

	// Start the raft branch at M0.
	mustGit(root, "checkout", "-q", "-b", "R0010/1/c0010")
	write("z-nile/a.txt", "change\n", 0o644)
	if editOwnCheck {
		write(issueDir+"/check.sh", "#!/usr/bin/env bash\n# tampered\nexit 0\n", 0o755)
	}
	mustGit(root, "add", "-A")
	mustGit(root, "commit", "-q", "-m", "c0010: One")
	finishSHA := mustGit(root, "rev-parse", "HEAD")

	// Advance origin/main to M1 with unrelated sequestered edits to c0099.
	mustGit(root, "checkout", "-q", "main")
	write(otherDir+"/check.sh", "#!/usr/bin/env bash\n# v2 from origin/main\nexit 0\n", 0o755)
	write(otherDir+"/acceptance/other_test.go", "package other\n// v2 from origin/main\n", 0o644)
	mustGit(root, "add", "-A")
	mustGit(root, "commit", "-q", "-m", "tracker: prep c0099 Other")
	mustGit(root, "push", "-q", "origin", "main")

	// Sync-merge origin/main into the raft branch (MainFork remains M0, merge-base becomes M1).
	mustGit(root, "checkout", "-q", "R0010/1/c0010")
	mustGit(root, "merge", "-q", "--no-edit", "origin/main")

	traceText := "# Trace: R0010\n\nCommit: " + finishSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: P. | " + issueDir + "/c0010.md:17 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n| c0010:S1: S. | " + issueDir + "/c0010.md:20 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n| c0010:AC1: ok | " + issueDir + "/c0010.md:34 | " + issueDir + "/check.sh:2 | z-nile/a.txt:1 |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/a.txt | c0010:P1, c0010:S1, c0010:AC1 |\n"
	write(raftDir+"/trace.md", traceText, 0o644)
	write(raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\nVerdict: approve\n", 0o644)
	mustGit(root, "add", "-A")
	mustGit(root, "commit", "-q", "-m", "R0010: trace and review")
	mustGit(root, "push", "-q", "-u", "origin", "R0010/1/c0010")
	return root, env
}

func TestD0805AC1_SyncMergeUsesMergeBase(t *testing.T) {
	t.Parallel()
	znBin := os.Getenv("D0805_ZN_BIN")
	if znBin == "" {
		t.Fatal("D0805_ZN_BIN must be set to the zn binary path")
	}
	if _, err := os.Stat(znBin); err != nil {
		t.Fatalf("cannot find zn binary at %s: %v", znBin, err)
	}

	t.Run("clean sync merge of origin/main ignores unrelated sequestered edits", func(t *testing.T) {
		t.Parallel()
		root, env := seedSyncMergeRepo(t, false)
		out, err := runCmd(t, root, env, znBin, "done", "R0010", "--stage")
		if err != nil {
			t.Fatalf("expected zn done R0010 --stage to pass after clean sync merge of origin/main, got err=%v:\n%s", err, out)
		}
	})

	t.Run("raft editing its own check.sh across sync merge is still refused", func(t *testing.T) {
		t.Parallel()
		root, env := seedSyncMergeRepo(t, true)
		out, err := runCmd(t, root, env, znBin, "done", "R0010", "--stage")
		if err == nil {
			t.Fatalf("expected zn done R0010 --stage to refuse raft's own check.sh edit, got exit 0:\n%s", out)
		}
		if !strings.Contains(out, "acceptance adaptation refused") || !strings.Contains(out, "c0010: check.sh") {
			t.Fatalf("expected refusal mentioning c0010: check.sh, got:\n%s", out)
		}
		if strings.Contains(out, "c0099") {
			t.Fatalf("expected unrelated origin/main c0099 edits not to be blamed, got:\n%s", out)
		}
	})
}
