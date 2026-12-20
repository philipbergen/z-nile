package stateutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/statebus"
)

func runGitHoldTest(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestReadEffectiveHoldsRemoteFetchAndCorruptFailClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	env := gittest.Env(t, "ZN_LIVE=off")
	origin := filepath.Join(tmp, "origin.git")
	cloneA := filepath.Join(tmp, "cloneA")
	cloneB := filepath.Join(tmp, "cloneB")

	runGitHoldTest(t, tmp, env, "init", "--bare", origin)
	runGitHoldTest(t, tmp, env, "clone", origin, cloneA)
	if err := os.MkdirAll(filepath.Join(cloneA, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cloneA, ".trackers/z-nile/rafts/active/R0020"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloneA, "z-nile/projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloneA, ".trackers/z-nile/rafts/active/R0020/R0020.md"), []byte("---\nid: R0020\nslug: held\ntributary: pipeline\nissues: [c0020]\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitHoldTest(t, cloneA, env, "add", "-A")
	runGitHoldTest(t, cloneA, env, "commit", "-m", "init")
	runGitHoldTest(t, cloneA, env, "branch", "-M", "main")
	runGitHoldTest(t, cloneA, env, "push", "-u", "origin", "main")
	runGitHoldTest(t, tmp, env, "clone", origin, cloneB)

	// Clone A persists a stack-hold record on origin.
	envA := guardutil.Env{RepoRoot: cloneA, Environ: env}
	busA := NewBus(envA)
	if _, err := busA.MutateStackHoldsCAS(ctx, true, func(cur map[string]statebus.StackHoldRecord) (map[string]statebus.StackHoldRecord, string, error) {
		cur["R0020"] = statebus.StackHoldRecord{
			Version:   1,
			Raft:      "R0020",
			RootRaft:  "R0010",
			Cause:     statebus.HoldCauseConflict,
			Detail:    "merge conflict in clone A",
			CreatedAt: "2026-12-20T05:00:00Z",
			UpdatedAt: "2026-12-20T05:00:00Z",
			Actor:     "test",
		}
		return cur, "statebus: hold R0020", nil
	}); err != nil {
		t.Fatalf("MutateStackHoldsCAS failed: %v", err)
	}

	// Clone B with fetchStackHold=false does not see the remote hold yet.
	envB := guardutil.Env{RepoRoot: cloneB, Environ: env}
	if _, holds, err := ReadEffectiveHoldsWithOpts(ctx, envB, nil, false, false, false); err != nil {
		t.Fatalf("offline read failed: %v", err)
	} else if _, held := holds["R0020"]; held {
		t.Fatalf("expected clone B offline read not to have unfetched remote hold")
	}
	// Clone B with fetchStackHold=true fetches refs/zn/state/stack-hold and enforces the hold.
	if _, holds, err := ReadEffectiveHoldsWithOpts(ctx, envB, nil, false, true, false); err != nil {
		t.Fatalf("remote fetch read failed: %v", err)
	} else if h, held := holds["R0020"]; !held || h.Cause != statebus.HoldCauseConflict {
		t.Fatalf("expected clone B to observe remote conflict hold on R0020, got %+v", holds)
	}

	// Corrupt refs/zn/state/stack-hold blob in clone B: ReadEffectiveHoldsWithOpts must fail closed.
	badFile := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badFile, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	badBlob := runGitHoldTest(t, cloneB, env, "hash-object", "-w", badFile)
	cmd := exec.Command(gittest.RealGit(t), "mktree")
	cmd.Dir = cloneB
	cmd.Env = env
	cmd.Stdin = strings.NewReader("100644 blob " + badBlob + "\tR0020.json\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mktree rafts failed: %v\n%s", err, string(out))
	}
	rt := strings.TrimSpace(string(out))
	cmd2 := exec.Command(gittest.RealGit(t), "mktree")
	cmd2.Dir = cloneB
	cmd2.Env = env
	cmd2.Stdin = strings.NewReader("040000 tree " + rt + "\trafts\n")
	out2, err := cmd2.CombinedOutput()
	if err != nil {
		t.Fatalf("mktree root failed: %v\n%s", err, string(out2))
	}
	rootTree := strings.TrimSpace(string(out2))
	commitSHA := runGitHoldTest(t, cloneB, env, "commit-tree", rootTree, "-m", "corrupt hold")
	runGitHoldTest(t, cloneB, env, "update-ref", "refs/zn/state/stack-hold", commitSHA)
	if _, _, err := ReadEffectiveHoldsWithOpts(ctx, envB, nil, false, false, false); err == nil {
		t.Fatalf("expected corrupt refs/zn/state/stack-hold to fail closed with error")
	}
}
