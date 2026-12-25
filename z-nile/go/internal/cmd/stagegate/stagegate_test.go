package stagegate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sgGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
	}
	return strings.TrimSpace(string(out))
}

func sgWrite(t *testing.T, repo, rel, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func sgCommit(t *testing.T, repo, msg string) string {
	t.Helper()
	sgGit(t, repo, "add", "-A")
	sgGit(t, repo, "commit", "-q", "-m", msg)
	return sgGit(t, repo, "rev-parse", "HEAD")
}

func sgSeed(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()
	sgGit(t, repo, "init", "-q", "-b", "main")
	sgWrite(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	sgWrite(t, repo, ".trackers/next", "issue 100 clear-sky\nraft 100 clear-sky\n")
	sgWrite(t, repo, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: base\nstatus: new\n---\n")
	return repo, sgCommit(t, repo, "seed")
}

func TestAuditBlobReadFailureFailsClosed(t *testing.T) {
	t.Parallel()
	repo, mainSHA := sgSeed(t)
	sgWrite(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: added\nstatus: new\n---\n")
	mergedSHA := sgCommit(t, repo, "add c0011")

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	shimDir := t.TempDir()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	// Fail cat-file --batch with exit 128 to verify Audit fails closed.
	script := "#!/usr/bin/env bash\n" +
		"if [ \"$1\" = \"cat-file\" ] && [ \"$2\" = \"--batch\" ]; then\n" +
		"  echo 'simulated cat-file failure' >&2\n" +
		"  exit 128\n" +
		"fi\n" +
		"exec " + quote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write shim: %v", err)
	}
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	why, err := Audit(context.Background(), repo, env, t.TempDir(), mainSHA, mergedSHA, []string{".trackers/z-nile"}, nil, "")
	if err != nil {
		t.Fatalf("Audit err=%v", err)
	}
	if !strings.HasPrefix(why, "the main tree could not be read for the audit: ") {
		t.Fatalf("Audit why = %q, want prefix %q", why, "the main tree could not be read for the audit: ")
	}
}

func TestAuditDetectsRetiredRootAndMisplacedSpecAndFailsClosed(t *testing.T) {
	t.Parallel()
	repo, mainSHA := sgSeed(t)
	sgWrite(t, repo, "z-nile/projects.toml", "retired = [\"tracker\"]\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	sgWrite(t, repo, ".trackers/z-nile/issues/done/c0012/c0012.md", "---\nid: c0012\ntype: chore\nslug: done\nstatus: done\n---\n")
	baseSHA := sgCommit(t, repo, "add retired and demo")

	sgWrite(t, repo, "tracker/stale.txt", "stale\n")
	retiredSHA := sgCommit(t, repo, "add retired file")
	why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), baseSHA, retiredSHA, []string{".trackers/z-nile", ".trackers/demo"}, nil, "")
	if err != nil {
		t.Fatalf("Audit(retired) err=%v", err)
	}
	if !strings.Contains(why, "old-root") {
		t.Fatalf("expected old-root refusal, got %q", why)
	}

	sgGit(t, repo, "reset", "-q", "--hard", baseSHA)
	sgWrite(t, repo, "demo/tests/acceptance/c0012/a.spec.luau", "--!strict\n")
	misplacedSHA := sgCommit(t, repo, "add misplaced spec")
	why, err = Audit(context.Background(), repo, os.Environ(), t.TempDir(), baseSHA, misplacedSHA, []string{".trackers/z-nile", ".trackers/demo"}, nil, "")
	if err != nil {
		t.Fatalf("Audit(misplaced) err=%v", err)
	}
	if !strings.Contains(why, "misplaced-spec") {
		t.Fatalf("expected misplaced-spec refusal, got %q", why)
	}

	bad := strings.Repeat("d", 40)
	why, err = Audit(context.Background(), repo, os.Environ(), t.TempDir(), bad, mainSHA, []string{".trackers/z-nile"}, nil, "")
	if err != nil || !strings.Contains(why, "the main tree could not be read for the audit:") {
		t.Fatalf("unreadable main: why=%q err=%v", why, err)
	}
	why, err = Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, bad, []string{".trackers/z-nile"}, nil, "")
	if err != nil || !strings.Contains(why, "the merged tree could not be read for the audit:") {
		t.Fatalf("unreadable merged: why=%q err=%v", why, err)
	}
}

func TestAuditEmptyMainAndDeletedProjectsTOML(t *testing.T) {
	t.Parallel()
	t.Run("empty_main_fails_closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		sgGit(t, repo, "init", "-q", "-b", "main")
		sgWrite(t, repo, "README.md", "empty\n")
		emptyMain := sgCommit(t, repo, "empty main")
		why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), emptyMain, emptyMain, []string{".trackers/z-nile"}, nil, "")
		if err != nil {
			t.Fatalf("Audit returned err: %v", err)
		}
		if !strings.Contains(why, "the main tree could not be prepared for the audit") {
			t.Fatalf("empty main why = %q, want %q", why, "the main tree could not be prepared for the audit")
		}
	})
	t.Run("deleted_projects_toml_refused", func(t *testing.T) {
		t.Parallel()
		repo, mainSHA := sgSeed(t)
		if err := os.Remove(filepath.Join(repo, "z-nile", "projects.toml")); err != nil {
			t.Fatal(err)
		}
		mergedSHA := sgCommit(t, repo, "delete projects.toml")
		why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, mergedSHA, []string{".trackers/z-nile"}, nil, "")
		if err != nil {
			t.Fatalf("Audit returned err: %v", err)
		}
		if !strings.Contains(why, "its merge would add an audit error: ") || !strings.Contains(why, "registry") {
			t.Fatalf("deleted projects.toml why = %q, want registry audit error", why)
		}
	})
}

func TestGateRaftOrderValidation(t *testing.T) {
	t.Parallel()
	const checkSh = "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"RC1: ok\" true\nfinish\n"
	cases := []struct {
		name      string
		order     string
		waits     string
		deps10    string
		deps20    string
		wantParts []string
		wantPass  bool
	}{
		{
			name:      "non_member",
			order:     "c0010, then c0020. Before c0099.",
			deps20:    "c0010",
			wantParts: []string{"R0010's Order & dependencies:", "c0099 is in R0010's Order and is not a member", "## Cross-raft waits", "./zn stack <R-id>"},
		},
		{
			name:      "repeated_layer_branch",
			order:     "c0010 (`R0010/1/c0010`), then c0020.",
			deps20:    "c0010",
			wantParts: []string{"R0010's Order & dependencies:", "c0010 is listed twice in R0010's Order", "## Cross-raft waits"},
		},
		{
			name:      "dep_out_of_order",
			order:     "c0020, then c0010.",
			deps20:    "c0010",
			wantParts: []string{"R0010's Order & dependencies:", "c0020 is listed before c0010, which it depends on", "## Cross-raft waits"},
		},
		{
			name:      "unnamed_cycle",
			order:     "By id.",
			deps10:    "c0020",
			deps20:    "c0010",
			wantParts: []string{"R0010's Order & dependencies:", "dependency cycle among: c0010, c0020", "depends_on must not form a cycle (z-design)"},
		},
		{
			name:     "valid_with_cross_raft_waits",
			order:    "c0010, then c0020.",
			waits:    "Merges before c0099.",
			deps20:   "c0010",
			wantPass: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			sgGit(t, repo, "init", "-q", "-b", "main")
			sgWrite(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
			sgWrite(t, repo, "z-nile/templates/raft/check.sh", checkSh)
			sgWrite(t, repo, "z-nile/lib/ac.sh", "#!/usr/bin/env bash\n")
			sgWrite(t, repo, ".trackers/next", "issue 100 clear-sky\nraft 100 clear-sky\n")
			sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/R0010.md",
				"---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nsingle: false\nissues: [c0010, c0020]\ndesign: draft\nstatus: preparing-a-b-c\ngrouped: []\n---\n\n# R0010\n\n## Theme\nDemo theme.\n\n## Order & dependencies\nc0010, then c0020.\n")
			sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/check.sh", checkSh)
			sgWrite(t, repo, ".trackers/z-nile/issues/c0010/c0010.md",
				"---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: ["+tc.deps10+"]\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
			sgWrite(t, repo, ".trackers/z-nile/issues/c0010/check.sh", checkSh)
			sgWrite(t, repo, ".trackers/z-nile/issues/c0020/c0020.md",
				"---\nid: c0020\ntype: chore\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: ["+tc.deps20+"]\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
			sgWrite(t, repo, ".trackers/z-nile/issues/c0020/check.sh", checkSh)
			mainSHA := sgCommit(t, repo, "seed")

			waitsSec := ""
			if tc.waits != "" {
				waitsSec = "\n## Cross-raft waits\n" + tc.waits + "\n"
			}
			sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/R0010.md",
				"---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nsingle: false\nissues: [c0010, c0020]\ndesign: ready\nstatus: prepared-a-b-c\ngrouped: []\n---\n\n# R0010\n\n## Theme\nDemo theme.\n\n## Order & dependencies\n"+tc.order+"\n"+waitsSec)
			mergedSHA := sgCommit(t, repo, "stage R0010")

			g := Gate{
				Ctx:    context.Background(),
				Dir:    repo,
				Env:    os.Environ(),
				Home:   t.TempDir(),
				Main:   mainSHA,
				Merged: mergedSHA,
				ID:     "R0010",
			}
			why, err := g.Raft()
			if err != nil {
				t.Fatalf("Gate.Raft err = %v", err)
			}
			if tc.wantPass {
				if strings.Contains(why, "Order & dependencies:") || strings.Contains(why, "beyond its raft: line") || strings.Contains(why, "has no ") {
					t.Fatalf("expected valid Order to pass Order check, got %q", why)
				}
				return
			}
			for _, part := range tc.wantParts {
				if !strings.Contains(why, part) {
					t.Fatalf("Gate.Raft why = %q, missing %q", why, part)
				}
			}
		})
	}
}
