package deliveryutil

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/stageproof"
)

func seedStagedRaftFixture(t *testing.T, write func(rel, body string), root string, env []string, raftID, mainSHA, stagedBranch, raftDir string, memberDirs []string) {
	t.Helper()
	lsOut := gittest.Run(t, root, env, "ls-tree", "-r", "-z", "--full-tree", stagedBranch)
	treeHash, err := stageproof.NonApprovalTreeHash(lsOut, raftDir, memberDirs)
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
	gittest.Run(t, root, env, "checkout", "-q", stagedBranch)
	write(raftDir+"/"+stageproof.File, proof)
	gittest.Run(t, root, env, "add", raftDir+"/"+stageproof.File)
	gittest.Run(t, root, env, "commit", "-qm", "stage "+stagedBranch)
}

func TestReadStagedStatus_InFrontAndParkedUpperLayer(t *testing.T) {
	t.Parallel()

	t.Run("in-front approved added issue with higher layer position", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		origin := filepath.Join(tmp, "origin.git")
		root := filepath.Join(tmp, "repo")
		env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_PUBLISH=0")
		gittest.Run(t, tmp, env, "init", "--bare", "-b", "main", origin)
		gittest.Run(t, tmp, env, "init", "-b", "main", root)
		gittest.Run(t, root, env, "remote", "add", "origin", origin)
		gittest.Run(t, root, env, "config", "user.name", "Test")
		gittest.Run(t, root, env, "config", "user.email", "test@example.invalid")

		write := func(rel, body string) {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		raftDir := ".trackers/z-nile/rafts/active/R0010"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\nslug: r\nissues: [c0010, c0011]\nstatus: active-a-b-c\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
		write(c10Dir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Back\nslug: back\nraft: R0010\nstatus: active-a-b-c\n---\n")
		write(c11Dir+"/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Front\nslug: front\nraft: R0010\nwaits: approval\nbefore: c0010\nfound: rev\nstatus: active-a-b-c\n---\n")
		write(c11Dir+"/approval.md", "# approved\n")
		gittest.Run(t, root, env, "add", "-A")
		gittest.Run(t, root, env, "commit", "-qm", "seed")
		mainSHA := gittest.Run(t, root, env, "rev-parse", "HEAD")
		gittest.Run(t, root, env, "push", "-qu", "origin", "main")

		// c0011 was started later with higher layer number 2, below c0010 (layer 1).
		gittest.Run(t, root, env, "checkout", "-qb", "R0010/2/c0011")
		write("c0011.txt", "front\n")
		gittest.Run(t, root, env, "add", "c0011.txt")
		gittest.Run(t, root, env, "commit", "-qm", "c0011: Front")

		gittest.Run(t, root, env, "checkout", "-qb", "R0010/1/c0010")
		write("c0010.txt", "back\n")
		gittest.Run(t, root, env, "add", "c0010.txt")
		gittest.Run(t, root, env, "commit", "-qm", "c0010: Back")

		seedStagedRaftFixture(t, write, root, env, "R0010", mainSHA, "R0010/1/c0010", raftDir, []string{c10Dir, c11Dir})
		// Check out R0010/2/c0011 to prove ReadStagedStatus selects R0010/1/c0010 by order, not HEAD or maxPos.
		gittest.Run(t, root, env, "checkout", "-q", "R0010/2/c0011")

		e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
		st := ReadStagedStatus(context.Background(), e, root, "R0010", true, "")
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready for in-front added issue, got %+v", st)
		}
	})

	t.Run("parked upper layer above waiting added issue", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		origin := filepath.Join(tmp, "origin.git")
		root := filepath.Join(tmp, "repo")
		env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_PUBLISH=0")
		gittest.Run(t, tmp, env, "init", "--bare", "-b", "main", origin)
		gittest.Run(t, tmp, env, "init", "-b", "main", root)
		gittest.Run(t, root, env, "remote", "add", "origin", origin)
		gittest.Run(t, root, env, "config", "user.name", "Test")
		gittest.Run(t, root, env, "config", "user.email", "test@example.invalid")

		write := func(rel, body string) {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		raftDir := ".trackers/z-nile/rafts/active/R0010"
		c10Dir := ".trackers/z-nile/issues/active/c0010"
		c11Dir := ".trackers/z-nile/issues/active/c0011"
		c12Dir := ".trackers/z-nile/issues/active/c0012"
		write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		write(raftDir+"/R0010.md", "---\nid: R0010\ntype: chore\nslug: r\nissues: [c0010, c0012, c0011]\nstatus: active-a-b-c\n---\n\n# R0010\n\n## Order & dependencies\nc0010\nc0011\n")
		write(c10Dir+"/c0010.md", "---\nid: c0010\ntype: chore\ntitle: First\nslug: first\nraft: R0010\nstatus: active-a-b-c\n---\n")
		write(c11Dir+"/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Parked\nslug: parked\nraft: R0010\nstatus: active-a-b-c\n---\n")
		write(c12Dir+"/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Waiter\nslug: waiter\nraft: R0010\nwaits: approval\nbefore: c0011\nfound: rev\nstatus: active-a-b-c\n---\n")
		gittest.Run(t, root, env, "add", "-A")
		gittest.Run(t, root, env, "commit", "-qm", "seed")
		mainSHA := gittest.Run(t, root, env, "rev-parse", "HEAD")
		gittest.Run(t, root, env, "push", "-qu", "origin", "main")

		// c0010 is layer 1 (staged landing prefix), c0012 waits in front of parked c0011 (layer 2).
		gittest.Run(t, root, env, "checkout", "-qb", "R0010/1/c0010")
		write("c0010.txt", "first\n")
		gittest.Run(t, root, env, "add", "c0010.txt")
		gittest.Run(t, root, env, "commit", "-qm", "c0010: First")

		gittest.Run(t, root, env, "checkout", "-qb", "R0010/2/c0011")
		write("c0011.txt", "parked\n")
		gittest.Run(t, root, env, "add", "c0011.txt")
		gittest.Run(t, root, env, "commit", "-qm", "c0011: Parked")

		seedStagedRaftFixture(t, write, root, env, "R0010", mainSHA, "R0010/1/c0010", raftDir, []string{c10Dir, c11Dir, c12Dir})
		// Check out R0010/2/c0011 to prove ReadStagedStatus picks the landing prefix top (R0010/1/c0010), not maxPos.
		gittest.Run(t, root, env, "checkout", "-q", "R0010/2/c0011")

		e := guardutil.Env{RepoRoot: root, Environ: env}.Normalized()
		st := ReadStagedStatus(context.Background(), e, root, "R0010", true, "")
		if st.State != "staged" || !st.Ready {
			t.Fatalf("expected staged & ready for landing prefix below waiting issue, got %+v", st)
		}
	})
}
