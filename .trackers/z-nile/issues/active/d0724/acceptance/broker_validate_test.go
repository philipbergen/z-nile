package d0724accept_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/publish"
	"znile/internal/statebus"
)

func runGitStdin(t *testing.T, dir string, env []string, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestD0724AC2_BrokerPushRefAndStateBusValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	env := gittest.Env(t)

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "README.md")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	hdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"
	row1 := "2026-12-15 20:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	sha1, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{
		"c0010": {"w1": hdr + row1},
	}, "spend c0010")
	if err != nil || sha1 == "" {
		t.Fatalf("AppendLocalSpend #1: sha=%q err=%v", sha1, err)
	}

	// BrokerPushRef refuses non-state, unknown state, malformed sha, and unreachable broker fail-closed.
	brokerDir := filepath.Join(tmp, "broker")
	if err := os.MkdirAll(brokerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := publish.BrokerPushRef(ctx, brokerDir, "tok", "refs/heads/main", sha1); err == nil {
		t.Fatal("expected BrokerPushRef to refuse refs/heads/main fail-closed")
	}
	if err := publish.BrokerPushRef(ctx, brokerDir, "tok", "refs/zn/state/invalid", sha1); err == nil {
		t.Fatal("expected BrokerPushRef to refuse refs/zn/state/invalid fail-closed")
	}
	if err := publish.BrokerPushRef(ctx, brokerDir, "tok", "refs/zn/state/spend", "not-a-sha"); err == nil {
		t.Fatal("expected BrokerPushRef to refuse malformed sha fail-closed")
	}
	shortCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := publish.BrokerPushRef(shortCtx, brokerDir, "tok", "refs/zn/state/spend", sha1); err == nil {
		t.Fatal("expected BrokerPushRef to fail closed when broker dir is unreachable")
	}

	// ValidateCommit accepts a valid spend commit and rejects refs/heads/main, non-fast-forward, and malformed TSV payloads.
	if err := statebus.ValidateCommit(ctx, repo, env, "refs/zn/state/spend", "", sha1); err != nil {
		t.Fatalf("expected ValidateCommit to accept valid spend commit: %v", err)
	}
	if err := statebus.ValidateCommit(ctx, repo, env, "refs/heads/main", "", sha1); err == nil {
		t.Fatal("expected ValidateCommit to reject refs/heads/main")
	}

	row2 := "2026-12-15 20:05\tprep\t5\t0\tprep\t200\tm1\t0.500\t0.050\t0.500\t\t\n"
	sha2, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{
		"c0010": {"w1": hdr + row2},
	}, "spend c0010 second")
	if err != nil || sha2 == "" || sha2 == sha1 {
		t.Fatalf("AppendLocalSpend #2: sha2=%q err=%v", sha2, err)
	}
	if err := statebus.ValidateCommit(ctx, repo, env, "refs/zn/state/spend", sha2, sha1); err == nil {
		t.Fatal("expected ValidateCommit to reject non-fast-forward move")
	}

	badOID := runGitStdin(t, repo, env, "not-a-valid-12-col-header\n", "hash-object", "-w", "--stdin")
	c10Tree := runGitStdin(t, repo, env, "100644 blob "+badOID+"\tbad.tsv\n", "mktree")
	itemsTree := runGitStdin(t, repo, env, "040000 tree "+c10Tree+"\tc0010\n", "mktree")
	rootTree := runGitStdin(t, repo, env, "040000 tree "+itemsTree+"\titems\n", "mktree")
	badCommit := strings.TrimSpace(gittest.Run(t, repo, env, "commit-tree", rootTree, "-p", sha2, "-m", "malformed spend"))
	if err := statebus.ValidateCommit(ctx, repo, env, "refs/zn/state/spend", sha2, badCommit); err == nil {
		t.Fatal("expected ValidateCommit to reject malformed spend TSV payload")
	}
}
