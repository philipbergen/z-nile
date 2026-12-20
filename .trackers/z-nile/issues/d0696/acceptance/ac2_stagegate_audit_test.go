// d0696 AC2: stagegate.Audit audits main and merged (commit OIDs and raw tree OIDs) directly from git objects with
// zero scratch directories or files written under home, zero git archive / init / add / tar invocations, preserves
// baseline-delta and raft-membership refusal rules, and fails closed on unreadable revisions.
// SEQUESTERED: check.sh runs it in a throwaway copy of z-nile/go under internal/cmd/stagegate.
package stagegate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0696SG(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+dir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func d0696SGRepo(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	d0696SG(t, dir, "init", "-q", "-b", "main")
	for rel, content := range files {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	d0696SG(t, dir, "add", "-A")
	d0696SG(t, dir, "commit", "-q", "-m", "seed")
	return dir, d0696SG(t, dir, "rev-parse", "HEAD")
}

func d0696SGBranchCommit(t *testing.T, dir, base, branch string, updates map[string]string) string {
	t.Helper()
	d0696SG(t, dir, "checkout", "-q", "-B", branch, base)
	for rel, content := range updates {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	d0696SG(t, dir, "add", "-A")
	d0696SG(t, dir, "commit", "-q", "--allow-empty", "-m", branch)
	sha := d0696SG(t, dir, "rev-parse", "HEAD")
	d0696SG(t, dir, "checkout", "-q", "main")
	return sha
}

func d0696RealGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	return g
}

func d0696SpyEnv(t *testing.T) ([]string, string) {
	t.Helper()
	realGit := d0696RealGit(t)
	bin := t.TempDir()
	logFile := filepath.Join(bin, "git.log")
	gitSpy := `#!/usr/bin/env bash
printf '%s\n' "$*" >> "` + logFile + `"
exec "` + realGit + `" "$@"
`
	tarStub := `#!/usr/bin/env bash
echo "tar stub must not be called: $*" >&2
exit 99
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(gitSpy), 0o755); err != nil {
		t.Fatalf("write git spy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tar"), []byte(tarStub), 0o755); err != nil {
		t.Fatalf("write tar stub: %v", err)
	}
	env := []string{
		"PATH=" + bin + string(os.PathListSeparator) + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1",
	}
	return env, logFile
}

func d0696GitSubcommand(fields []string) string {
	for i := 0; i < len(fields); i++ {
		arg := fields[i]
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
		if arg == "--" {
			return ""
		}
		switch arg {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env":
			i++
		}
	}
	return ""
}

func d0696AssertNoExport(t *testing.T, home, logFile string) {
	t.Helper()
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatalf("ReadDir(home): %v", err)
	}
	if len(entries) != 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("Audit wrote scratch entries under home: %v", names)
	}
	raw, err := os.ReadFile(logFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("ReadFile(logFile): %v", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		switch d0696GitSubcommand(fields) {
		case "archive", "init", "add":
			t.Fatalf("Audit ran forbidden git subcommand %q (full log:\n%s)", line, string(raw))
		}
	}
}

func TestD0696AC2_StagegateAuditNoExportAndParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	seed := map[string]string{
		"z-nile/projects.toml": `[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`,
		".trackers/next": "issue 100 clear-sky\nraft 100 clear-sky\n",
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: chore
slug: ok-item
status: new
---
# ok
`,
		".trackers/z-nile/issues/c0011/c0011.md": `---
id: c0011
type: chore
status: new
---
# pre-existing no-slug error
`,
		".trackers/z-nile/rafts/R0010/R0010.md": `---
id: R0010
type: chore
slug: ok-raft
issues: []
status: prepared-amber-sunny-heron
---
# raft
`,
	}
	dir, mainSHA := d0696SGRepo(t, seed)
	roots := []string{".trackers/z-nile"}

	cleanSHA := d0696SGBranchCommit(t, dir, mainSHA, "clean", map[string]string{
		".trackers/z-nile/issues/c0010/notes.md": "clean note\n",
	})
	cleanTree := d0696SG(t, dir, "rev-parse", cleanSHA+"^{tree}")
	newErrSHA := d0696SGBranchCommit(t, dir, mainSHA, "new-err", map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "no frontmatter\n",
	})
	badRaftSHA := d0696SGBranchCommit(t, dir, mainSHA, "bad-raft", map[string]string{
		".trackers/z-nile/rafts/R0010/R0010.md": `---
id: R0010
type: chore
slug: ok-raft
issues: [c0010]
status: prepared-amber-sunny-heron
---
# bad raft
`,
	})
	badDocRaftSHA := d0696SGBranchCommit(t, dir, mainSHA, "bad-doc-raft", map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: chore
slug: ok-item
raft: R0010
status: prepared-amber-sunny-heron
---
# claims R0010 without listing
`,
	})

	cases := []struct {
		name     string
		main     string
		merged   string
		rafts    []string
		issueDoc string
		wantSub  string
	}{
		{"clean commit ignores pre-existing main error", mainSHA, cleanSHA, []string{"R0010"}, "", ""},
		{"clean raw tree OID", mainSHA, cleanTree, []string{"R0010"}, "", ""},
		{"new audit error refused", mainSHA, newErrSHA, nil, "", "its merge would add an audit error: "},
		{"carried raft mismatch refused", mainSHA, badRaftSHA, []string{"R0010"}, "", "its merge would leave a carried raft inconsistent: "},
		{"issueDoc raft mismatch refused", mainSHA, badDocRaftSHA, nil, ".trackers/z-nile/issues/c0010/c0010.md", "its merge would leave a carried raft inconsistent: "},
		{"unreadable main fails closed", "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", cleanSHA, nil, "", "could not be read for the audit"},
		{"unreadable merged fails closed", mainSHA, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", nil, "", "could not be read for the audit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			env, logFile := d0696SpyEnv(t)
			why, err := Audit(ctx, dir, env, home, tc.main, tc.merged, roots, tc.rafts, tc.issueDoc)
			if err != nil {
				t.Fatalf("Audit returned error: %v", err)
			}
			d0696AssertNoExport(t, home, logFile)
			if tc.wantSub == "" && why != "" {
				t.Fatalf("expected empty why, got %q", why)
			}
			if tc.wantSub != "" && !strings.Contains(why, tc.wantSub) {
				t.Fatalf("expected why containing %q, got %q", tc.wantSub, why)
			}
		})
	}
}
