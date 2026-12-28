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

func TestEvalWorktreeStaged_AddedOrderAndNumberedTrace(t *testing.T) {
	t.Parallel()
	baseEnv := cleanGitEnv()
	gitBin := realGitPath(baseEnv)
	projRoot := ".trackers/z-nile"
	runGit := func(dir string, args ...string) string {
		t.Helper()
		c := exec.Command(gitBin, args...)
		c.Dir = dir
		c.Env = baseEnv
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile := func(dir, rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stageBranch := func(wt, raftID, raftDir, mainSHA string, memberDirs []string) {
		t.Helper()
		lsOut, _, err := gitx.RunEnv(context.Background(), wt, baseEnv, nil, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		treeHash, err := stageproof.NonApprovalTreeHash(lsOut, raftDir, memberDirs)
		if err != nil {
			t.Fatal(err)
		}
		proof := stageproof.Render(stageproof.Proof{
			Raft: raftID,
			Main: mainSHA,
			Tree: treeHash,
			Gate: stageproof.GateAffected,
			When: "2026-12-27T00:00:00Z",
		})
		writeFile(wt, raftDir+"/"+stageproof.File, proof)
		runGit(wt, "add", raftDir+"/"+stageproof.File)
		runGit(wt, "commit", "-qm", "stage")
	}

	idx := &Index{cfg: Config{Env: baseEnv}}

	t.Run("in-front added issue with higher layer position", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0030"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		writeFile(wt, raftDir+"/R0030.md", "---\nid: R0030\nissues: [c0010, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0030\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/c0011.md", "---\nid: c0011\nraft: R0030\nwaits: approval\nbefore: c0010\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/approval.md", "# approved\n")
		writeFile(wt, raftDir+"/trace.md", "# Trace: R0030\n")
		writeFile(wt, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")
		mainSHA := runGit(wt, "rev-parse", "HEAD")

		runGit(wt, "checkout", "-qb", "R0030/2/c0011")
		writeFile(wt, "c0011.txt", "front\n")
		runGit(wt, "add", "c0011.txt")
		runGit(wt, "commit", "-qm", "c0011: Front")

		runGit(wt, "checkout", "-qb", "R0030/1/c0010")
		writeFile(wt, "c0010.txt", "back\n")
		runGit(wt, "add", "c0010.txt")
		runGit(wt, "commit", "-qm", "c0010: Back")

		stageBranch(wt, "R0030", raftDir, mainSHA, []string{c10Dir, c11Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0030", mainSHA)
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready on R0030/1/c0010, got %+v", st)
		}
	})

	t.Run("parked upper layer above waiting added issue", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0031"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		c12Dir := ".trackers/z-nile/issues/active/c0012"
		writeFile(wt, raftDir+"/R0031.md", "---\nid: R0031\nissues: [c0010, c0012, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\nc0011\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0031\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/c0011.md", "---\nid: c0011\nraft: R0031\nstatus: active\n---\n")
		writeFile(wt, c12Dir+"/c0012.md", "---\nid: c0012\nraft: R0031\nwaits: approval\nbefore: c0011\nstatus: active\n---\n")
		writeFile(wt, raftDir+"/trace.md", "# Trace: R0031\n")
		writeFile(wt, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")
		mainSHA := runGit(wt, "rev-parse", "HEAD")

		runGit(wt, "checkout", "-qb", "R0031/1/c0010")
		writeFile(wt, "c0010.txt", "first\n")
		runGit(wt, "add", "c0010.txt")
		runGit(wt, "commit", "-qm", "c0010: First")

		runGit(wt, "checkout", "-qb", "R0031/2/c0011")
		writeFile(wt, "c0011.txt", "parked\n")
		runGit(wt, "add", "c0011.txt")
		runGit(wt, "commit", "-qm", "c0011: Parked")

		runGit(wt, "checkout", "-q", "R0031/1/c0010")
		stageBranch(wt, "R0031", raftDir, mainSHA, []string{c10Dir, c11Dir, c12Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0031", mainSHA)
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready on landing prefix R0031/1/c0010, got %+v", st)
		}
	})

	t.Run("front waiting blocker returns not ready", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0032"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		writeFile(wt, raftDir+"/R0032.md", "---\nid: R0032\nissues: [c0010, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0032\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/c0011.md", "---\nid: c0011\nraft: R0032\nwaits: approval\nbefore: c0010\nstatus: active\n---\n")
		writeFile(wt, raftDir+"/trace.md", "# Trace: R0032\n")
		writeFile(wt, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")
		mainSHA := runGit(wt, "rev-parse", "HEAD")

		runGit(wt, "checkout", "-qb", "R0032/1/c0010")
		stageBranch(wt, "R0032", raftDir, mainSHA, []string{c10Dir, c11Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0032", mainSHA)
		if st.State != "staged" || st.Ready {
			t.Fatalf("expected staged & not ready when front waiting blocker exists, got %+v", st)
		}
	})

	t.Run("layers reviewed with trace-002.md and final-review-002.md", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0033"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		writeFile(wt, raftDir+"/R0033.md", "---\nid: R0033\nissues: [c0010]\nlayers: reviewed\nstatus: active\n---\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0033\nstatus: active\n---\n")
		writeFile(wt, raftDir+"/trace-002.md", "# Trace: R0033\n")
		writeFile(wt, raftDir+"/final-review-002.md", "# Review 002\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")
		mainSHA := runGit(wt, "rev-parse", "HEAD")

		runGit(wt, "checkout", "-qb", "R0033/1/c0010")
		stageBranch(wt, "R0033", raftDir, mainSHA, []string{c10Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0033", mainSHA)
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready with trace-002.md matching final-review-002.md, got %+v", st)
		}

		// Removing trace-002.md while leaving only stale trace-001.md must report not ready.
		if err := os.Remove(filepath.Join(wt, filepath.FromSlash(raftDir), "trace-002.md")); err != nil {
			t.Fatal(err)
		}
		writeFile(wt, raftDir+"/trace-001.md", "# Old Trace\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "stale trace")
		stageBranch(wt, "R0033", raftDir, mainSHA, []string{c10Dir})
		st = idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0033", mainSHA)
		if st.State != "staged" || st.Ready || !strings.Contains(st.Why, "trace") {
			t.Fatalf("expected staged & not ready when only stale trace-001.md exists for final-review-002.md, got %+v", st)
		}
	})

	t.Run("waiting added issue published only on main after layers cut", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0034"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		c12Dir := ".trackers/z-nile/issues/active/c0012"
		writeFile(wt, raftDir+"/R0034.md", "---\nid: R0034\nissues: [c0010, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\nc0011\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0034\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/c0011.md", "---\nid: c0011\nraft: R0034\nstatus: active\n---\n")
		writeFile(wt, raftDir+"/trace.md", "# Trace: R0034\n")
		writeFile(wt, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")

		runGit(wt, "checkout", "-qb", "R0034/1/c0010")
		writeFile(wt, "c0010.txt", "first\n")
		runGit(wt, "add", "c0010.txt")
		runGit(wt, "commit", "-qm", "c0010: First")

		runGit(wt, "checkout", "-qb", "R0034/2/c0011")
		writeFile(wt, "c0011.txt", "parked\n")
		runGit(wt, "add", "c0011.txt")
		runGit(wt, "commit", "-qm", "c0011: Parked")

		// Publish c0012 (waits: approval, before: c0011) only to main after layers were cut.
		runGit(wt, "checkout", "-q", "main")
		writeFile(wt, raftDir+"/R0034.md", "---\nid: R0034\nissues: [c0010, c0011, c0012]\nstatus: active\n---\n\n## Order & dependencies\nc0010\nc0011\n")
		writeFile(wt, c12Dir+"/c0012.md", "---\nid: c0012\nraft: R0034\nwaits: approval\nbefore: c0011\nstatus: active\n---\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "publish waiting c0012")
		main2 := runGit(wt, "rev-parse", "HEAD")

		// Switch back to stale layer branch R0034/1/c0010 and stage against main2.
		runGit(wt, "checkout", "-q", "R0034/1/c0010")
		stageBranch(wt, "R0034", raftDir, main2, []string{c10Dir, c11Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0034", main2)
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready when c0012 waits only on main, got %+v", st)
		}
	})

	t.Run("landed member and rejected waiting issue published only on main", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0035"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c10DoneDir := ".trackers/z-nile/issues/done/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		c12Dir := ".trackers/z-nile/issues/active/c0012"
		writeFile(wt, raftDir+"/R0035.md", "---\nid: R0035\nissues: [c0010, c0012, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\nc0011\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0035\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/c0011.md", "---\nid: c0011\nraft: R0035\nstatus: active\n---\n")
		writeFile(wt, c12Dir+"/c0012.md", "---\nid: c0012\nraft: R0035\nwaits: approval\nbefore: c0011\nstatus: active\n---\n")
		writeFile(wt, raftDir+"/trace.md", "# Trace: R0035\n")
		writeFile(wt, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")

		runGit(wt, "checkout", "-qb", "R0035/1/c0010")
		writeFile(wt, "c0010.txt", "first\n")
		runGit(wt, "add", "c0010.txt")
		runGit(wt, "commit", "-qm", "c0010: First")

		runGit(wt, "checkout", "-qb", "R0035/2/c0011")
		writeFile(wt, "c0011.txt", "second\n")
		runGit(wt, "add", "c0011.txt")
		runGit(wt, "commit", "-qm", "c0011: Second")

		// Also leave a stale branch for the soon-to-be-rejected waiting issue.
		runGit(wt, "branch", "R0035/3/c0012")

		// On main, land c0010 to done/ and reject c0012 (remove dir and issues: entry).
		runGit(wt, "checkout", "-q", "main")
		if err := os.RemoveAll(filepath.Join(wt, filepath.FromSlash(c10Dir))); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(wt, filepath.FromSlash(c12Dir))); err != nil {
			t.Fatal(err)
		}
		writeFile(wt, c10DoneDir+"/c0010.md", "---\nid: c0010\nraft: R0035\nstatus: done\n---\n")
		writeFile(wt, raftDir+"/R0035.md", "---\nid: R0035\nissues: [c0010, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\nc0011\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "land c0010 and reject c0012")
		main2 := runGit(wt, "rev-parse", "HEAD")

		// On stale R0035/2/c0011, active/c0010 and active/c0012 remain on disk; staging against main2 must be ready.
		runGit(wt, "checkout", "-q", "R0035/2/c0011")
		stageBranch(wt, "R0035", raftDir, main2, []string{c10Dir, c11Dir, c12Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0035", main2)
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready after c0010 landed and c0012 rejected on main, got %+v", st)
		}
	})

	t.Run("waiting issue approved only on main while approval.md absent on disk", func(t *testing.T) {
		t.Parallel()
		wt := t.TempDir()
		runGit(wt, "init", "-q", "-b", "main")
		raftDir := ".trackers/z-nile/rafts/active/R0036"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		c12Dir := ".trackers/z-nile/issues/active/c0012"
		writeFile(wt, raftDir+"/R0036.md", "---\nid: R0036\nissues: [c0010, c0012, c0011]\nstatus: active\n---\n\n## Order & dependencies\nc0010\nc0011\n")
		writeFile(wt, c10Dir+"/c0010.md", "---\nid: c0010\nraft: R0036\nstatus: active\n---\n")
		writeFile(wt, c11Dir+"/c0011.md", "---\nid: c0011\nraft: R0036\nstatus: active\n---\n")
		writeFile(wt, c12Dir+"/c0012.md", "---\nid: c0012\nraft: R0036\nwaits: approval\nbefore: c0011\nstatus: active\n---\n")
		writeFile(wt, raftDir+"/trace.md", "# Trace: R0036\n")
		writeFile(wt, raftDir+"/final-review-001.md", "# Review 001\n\nVerdict: approve\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "base")

		runGit(wt, "checkout", "-qb", "R0036/1/c0010")
		writeFile(wt, "c0010.txt", "first\n")
		runGit(wt, "add", "c0010.txt")
		runGit(wt, "commit", "-qm", "c0010: First")

		runGit(wt, "checkout", "-qb", "R0036/2/c0011")
		writeFile(wt, "c0011.txt", "second\n")
		runGit(wt, "add", "c0011.txt")
		runGit(wt, "commit", "-qm", "c0011: Second")

		// Approve c0012 only on main; approval.md is absent on R0036/2/c0011 disk.
		runGit(wt, "checkout", "-q", "main")
		writeFile(wt, c12Dir+"/approval.md", "# approval\n")
		runGit(wt, "add", "-A")
		runGit(wt, "commit", "-qm", "approve c0012")
		main2 := runGit(wt, "rev-parse", "HEAD")

		runGit(wt, "checkout", "-q", "R0036/2/c0011")
		stageBranch(wt, "R0036", raftDir, main2, []string{c10Dir, c11Dir, c12Dir})
		st := idx.evalWorktreeStaged(wt, raftDir, projRoot, "R0036", main2)
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready when c0012 approval.md exists only on main, got %+v", st)
		}
	})
}
