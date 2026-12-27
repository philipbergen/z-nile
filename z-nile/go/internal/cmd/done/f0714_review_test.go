package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/store"
)

func seedApprovalDoneFixture(t *testing.T, mode string, branchMode string, postApprovalGuess bool) (wt string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	wt = filepath.Join(root, ".worktree", "R0010")
	env = gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
		if gerr != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(dir, rel, content string, perm os.FileMode) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), perm); err != nil {
			t.Fatal(err)
		}
	}

	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", root)
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	const (
		raftDir  = ".trackers/z-nile/rafts/active/R0010"
		issueDir = ".trackers/z-nile/issues/active/f0010"
	)
	doc := "---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\ntributary: velocity\nrisk: normal\napproval: " + mode + "\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# f0010\n\n## Problem\nOne.\n\n## Solution\nOne.\n\n## Design\nOne.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- Unit test.\n"
	write(root, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	write(root, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	write(root, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\npurpose = \"Speed.\"\n", 0o644)
	write(root, raftDir+"/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: One\nslug: one\nsingle: true\nissues: [f0010]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-19\nstatus: active-a-b-c\n---\n\n# R0010\n", 0o644)
	write(root, raftDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(root, issueDir+"/f0010.md", doc, 0o644)
	write(root, issueDir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)

	// Record matching approval row against the initial contract.
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tr.Get("f0010")
	if err != nil {
		t.Fatal(err)
	}
	parts, _, err := query.CollectContract(root, tr.Registry, *item)
	if err != nil {
		t.Fatal(err)
	}
	hash := query.HashContract(parts)
	encoded, err := query.EncodePartHashes(query.PartHashes(parts))
	if err != nil {
		t.Fatal(err)
	}
	write(root, issueDir+"/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-19T20:00:00Z\thuman:Pat\t"+hash+"\t"+encoded+"\n", 0o644)

	runGit(root, "add", "-A")
	runGit(root, "commit", "-qm", "tracker: ready R0010 One")
	runGit(root, "push", "-qu", "origin", "main")

	runGit(root, "worktree", "add", "-q", "-b", "R0010/1/f0010", wt, "origin/main")
	runGit(wt, "config", "user.name", gittest.Name)
	runGit(wt, "config", "user.email", gittest.Email)
	if branchMode != "" {
		badDoc := strings.Replace(doc, "approval: "+mode, "approval: "+branchMode, 1)
		write(wt, issueDir+"/f0010.md", badDoc, 0o644)
	}
	if postApprovalGuess {
		write(wt, issueDir+"/guesses.md",
			"# guesses\n- G1 (build, 2026-12-19): choice? Chose: option A Why: fastest.\n", 0o644)
	}
	write(wt, "src.txt", "hello\n", 0o644)
	runGit(wt, "add", "-A")
	runGit(wt, "commit", "-qm", "f0010: One")
	write(wt, raftDir+"/trace.md", "# Trace: R0010\n", 0o644)
	write(wt, raftDir+"/final-review-001.md", "# Review 001: R0010 (final mode)\n\nVerdict: approve\n", 0o644)
	runGit(wt, "add", "-A")
	runGit(wt, "commit", "-qm", "R0010: final-review-001")
	runGit(wt, "push", "-qu", "origin", "R0010/1/f0010")
	return wt, env
}

func TestDoneRefusesChangedApprovalAndInvalidMode(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"auto", "post-code", "pre-code"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			wt, env := seedApprovalDoneFixture(t, mode, "", true)
			var out, errBuf bytes.Buffer
			code := Run(context.Background(), guardutil.Env{RepoRoot: wt, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0010"})
			if code == 0 || !strings.Contains(errBuf.String(), "changed: guesses") {
				t.Fatalf("mode %s with post-approval guess: expected refusal mentioning 'changed: guesses', got code=%d out=%q err=%q", mode, code, out.String(), errBuf.String())
			}
		})
	}

	t.Run("bogus", func(t *testing.T) {
		t.Parallel()
		wtBad, envBad := seedApprovalDoneFixture(t, "auto", "bogus", false)
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), guardutil.Env{RepoRoot: wtBad, Environ: envBad, Stdout: &out, Stderr: &errBuf}, []string{"R0010"})
		if code == 0 || !strings.Contains(errBuf.String(), "approval is bogus") {
			t.Fatalf("invalid branch approval mode: expected refusal mentioning 'approval is bogus', got code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
	})
}
