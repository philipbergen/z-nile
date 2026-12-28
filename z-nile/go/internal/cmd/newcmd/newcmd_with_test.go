package newcmd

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

func TestNewRaft_AllowsMixedTypeBoundParentAndRejectsUnrelated(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/templates/raft/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\nslug: {{SLUG}}\nissues: [{{ISSUES}}]\nsingle: {{SINGLE}}\n---\n\n# {{ID}}\n")
	write("z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n")
	write(".trackers/z-nile/issues/d0020/d0020.md", "---\nid: d0020\ntype: defect\nslug: parent\ndesign: ready\nstatus: prepared-a-b-c\n---\n\n# d0020\n")
	write(".trackers/z-nile/issues/f0100/f0100.md", "---\nid: f0100\ntype: feature\nslug: child\nwith: d0020\ndesign: ready\nstatus: prepared-a-b-c\n---\n\n# f0100\n")
	write(".trackers/z-nile/issues/d0030/d0030.md", "---\nid: d0030\ntype: defect\nslug: unrelated\ndesign: ready\nstatus: prepared-a-b-c\n---\n\n# d0030\n")

	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.invalid"},
		{"add", "-A"},
		{"commit", "-qm", "seed"},
	} {
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	cleanPath := "/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin"
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		cleanPath = filepath.Dir(rg) + ":" + cleanPath
	}
	env := func() guardutil.Env {
		return guardutil.Env{
			RepoRoot: dir,
			Environ:  []string{"PATH=" + cleanPath, "HOME=" + os.Getenv("HOME"), "PICKMAN_PUBLISH=0", "ZN_ACTOR=human:test"},
			Stdout:   &bytes.Buffer{},
			Stderr:   &bytes.Buffer{},
		}
	}

	opts := map[string][]string{"--project": {"z-nile"}}
	// Unrelated defect d0030 in a feature raft must still be refused.
	if err := runNewRaft(context.Background(), env(), []string{"raft", "feature", "mixed-bad", "d0020", "f0100", "d0030"}, opts); err == nil || !strings.Contains(err.Error(), "d0030") {
		t.Fatalf("expected unrelated defect d0030 refusal, got %v", err)
	}
	// Bound parent d0020 + feature child f0100 (with: d0020) must be accepted.
	if err := runNewRaft(context.Background(), env(), []string{"raft", "feature", "mixed-ok", "d0020", "f0100"}, opts); err != nil {
		t.Fatalf("expected mixed-type bound parent d0020 + child f0100 allowed, got %v", err)
	}
}
