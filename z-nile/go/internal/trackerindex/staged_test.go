package trackerindex

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gitx"
	"znile/internal/stageproof"
	"znile/internal/trackerfmt"
)

func cleanGitEnv() []string {
	var kept []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	return []string{
		"PATH=" + strings.Join(kept, string(os.PathListSeparator)),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	}
}

func realGitPath(env []string) string {
	for _, kv := range env {
		if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, d := range filepath.SplitList(pv) {
				cand := filepath.Join(d, "git")
				if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
					return cand
				}
			}
		}
	}
	return "/usr/bin/git"
}

func initStagedFixture(t *testing.T, raftID, issueID, projRoot string) (string, string, string, string) {
	t.Helper()
	wt := t.TempDir()
	env := cleanGitEnv()
	gitBin := realGitPath(env)
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = wt
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q", "-b", "main")
	raftDir := ".trackers/" + projRoot + "/rafts/active/" + raftID
	issueDir := ".trackers/" + projRoot + "/issues/active/" + issueID
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(wt, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(raftDir+"/"+raftID+".md", "---\nid: "+raftID+"\nissues: ["+issueID+"]\nstatus: active\n---\n")
	write(issueDir+"/"+issueID+".md", "---\nid: "+issueID+"\nraft: "+raftID+"\nstatus: active\n---\n")
	write(raftDir+"/trace.md", "# Trace: "+raftID+"\n")
	write(raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
	runGit("add", "-A")
	runGit("commit", "-qm", "base")
	mainSHA := runGit("rev-parse", "HEAD")
	runGit("checkout", "-qb", raftID+"/1/"+issueID)

	lsOut, _, err := gitx.RunEnv(context.Background(), wt, env, nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	if err != nil {
		t.Fatalf("ls-tree: %v", err)
	}
	treeHash, err := stageproof.NonApprovalTreeHash(lsOut, raftDir, []string{issueDir})
	if err != nil {
		t.Fatalf("NonApprovalTreeHash: %v", err)
	}
	proof := stageproof.Render(stageproof.Proof{
		Raft: raftID,
		Main: mainSHA,
		Tree: treeHash,
		Gate: stageproof.GateAffected,
		When: "2026-12-27T00:00:00Z",
	})
	write(raftDir+"/"+stageproof.File, proof)
	runGit("add", raftDir+"/"+stageproof.File)
	runGit("commit", "-qm", "stage")
	return wt, raftDir, issueDir, mainSHA
}

func TestEvalWorktreeStaged_ReadinessAndGateMode(t *testing.T) {
	t.Parallel()
	baseEnv := cleanGitEnv()
	gitBin := realGitPath(baseEnv)

	// 1. Clean, top layer, approved review, trace present, no rework, matching gate -> staged & ready.
	wt, raftDir, issueDir, mainSHA := initStagedFixture(t, "R0020", "c0020", "z-nile")
	projRoot := ".trackers/z-nile"
	idx := &Index{cfg: Config{Env: baseEnv}}
	st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
	if st.State != "staged" || !st.Ready || st.Gate != "affected" {
		t.Fatalf("expected staged & ready, got %+v", st)
	}

	// 2. Unresolved review (missing approve / changes without refute) -> staged & not ready.
	if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(raftDir), "final-review-001.md"), []byte("# Review 001\n\nVerdict: changes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gitBin, "add", raftDir+"/final-review-001.md")
	cmd.Dir = wt
	cmd.Env = baseEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	cmd = exec.Command(gitBin, "commit", "-qm", "review changes")
	cmd.Dir = wt
	cmd.Env = baseEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v %s", err, out)
	}
	// Re-stage proof for new tree so state stays "staged" and only readiness changes.
	lsOut, _, err := gitx.RunEnv(context.Background(), wt, baseEnv, nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	treeHash, err := stageproof.NonApprovalTreeHash(lsOut, raftDir, []string{issueDir})
	if err != nil {
		t.Fatal(err)
	}
	proof := stageproof.Render(stageproof.Proof{Raft: "R0020", Main: mainSHA, Tree: treeHash, Gate: stageproof.GateAffected, When: "2026-12-27T00:00:00Z"})
	if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(raftDir), stageproof.File), []byte(proof), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(gitBin, "add", raftDir+"/"+stageproof.File)
	cmd.Dir = wt
	cmd.Env = baseEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add proof: %v %s", err, out)
	}
	cmd = exec.Command(gitBin, "commit", "-qm", "restage")
	cmd.Dir = wt
	cmd.Env = baseEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit restage: %v %s", err, out)
	}
	st = idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
	if st.State != "staged" || st.Ready || !strings.Contains(st.Why, "review") {
		t.Fatalf("expected staged & not ready due to review, got %+v", st)
	}

	// 3. Required gate mismatch (proof is promoted, required gate is affected) -> stale & not ready.
	weakProof := stageproof.Render(stageproof.Proof{Raft: "R0020", Main: mainSHA, Tree: treeHash, Gate: stageproof.GatePromoted, When: "2026-12-27T00:00:00Z"})
	if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(raftDir), stageproof.File), []byte(weakProof), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", raftDir + "/" + stageproof.File},
		{"commit", "-qm", "weak gate proof"},
	} {
		c := exec.Command(gitBin, args...)
		c.Dir = wt
		c.Env = baseEnv
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	st = idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
	if st.State != "stale" || st.Ready || !strings.Contains(st.Why, "gate") {
		t.Fatalf("expected stale due to gate mismatch, got %+v", st)
	}

	// 4. Open rework on member -> staged & not ready naming rework.
	if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(raftDir), "final-review-001.md"), []byte("# Review 001\n\nVerdict: approve\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rw := trackerfmt.RenderRework([]trackerfmt.ReworkEntry{{
		N:        1,
		Stage:    "code",
		When:     "2026-12-27T00:00:00Z",
		Run:      "R0020",
		Guess:    "G1",
		Rejected: "patch deadbeef",
		Owner:    "owner",
		Lesson:   "one-off: test",
		Ask:      "fix it",
		Into:     "R0020",
	}})
	if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(issueDir), "rework.md"), []byte(rw), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-qm", "open rework"},
	} {
		c := exec.Command(gitBin, args...)
		c.Dir = wt
		c.Env = baseEnv
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	lsOut, _, err = gitx.RunEnv(context.Background(), wt, baseEnv, nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	treeHash, err = stageproof.NonApprovalTreeHash(lsOut, raftDir, []string{issueDir})
	if err != nil {
		t.Fatal(err)
	}
	proof = stageproof.Render(stageproof.Proof{Raft: "R0020", Main: mainSHA, Tree: treeHash, Gate: stageproof.GateAffected, When: "2026-12-27T00:00:00Z"})
	if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(raftDir), stageproof.File), []byte(proof), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", raftDir + "/" + stageproof.File},
		{"commit", "-qm", "restage rework"},
	} {
		c := exec.Command(gitBin, args...)
		c.Dir = wt
		c.Env = baseEnv
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	st = idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0020", mainSHA)
	if st.State != "staged" || st.Ready || !strings.Contains(st.Why, "rework") {
		t.Fatalf("expected staged & not ready due to rework, got %+v", st)
	}
}
