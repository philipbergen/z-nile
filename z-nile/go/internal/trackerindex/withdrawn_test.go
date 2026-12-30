package trackerindex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/statebus"
	"znile/internal/trackerfmt"
)

func testWithdrawnGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func testWithdrawnWrite(t *testing.T, repo, rel, body string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seedWithdrawnRepo(t *testing.T) (repo, gitDir, gateDir string, env []string) {
	t.Helper()
	tmp := t.TempDir()
	repo = filepath.Join(tmp, "repo")
	gateDir = filepath.Join(tmp, "gate")
	shimDir := filepath.Join(tmp, "shim")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(gateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}

	testWithdrawnGit(t, repo, "init", "-q", "-b", "main")
	testWithdrawnGit(t, repo, "config", "user.name", "Withdrawn Tester")
	testWithdrawnGit(t, repo, "config", "user.email", "withdrawn@example.invalid")

	testWithdrawnWrite(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	testWithdrawnWrite(t, repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	testWithdrawnWrite(t, repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	testWithdrawnWrite(t, repo, ".trackers/z-nile/issues/c0009/c0009.md", "---\nid: c0009\ntype: chore\ntitle: Old nine\nslug: old-nine\ncreated: 2026-12-01\ntributary: ui\nstatus: new\n---\n\n# c0009: Old nine\n")
	testWithdrawnWrite(t, repo, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Live ten\nslug: live-ten\ncreated: 2026-12-02\ntributary: ui\nstatus: new\n---\n\n# c0010: Live ten\n")
	testWithdrawnWrite(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Live eleven\nslug: live-eleven\ncreated: 2026-12-03\ntributary: ui\nstatus: new\n---\n\n# c0011: Live eleven\n")
	testWithdrawnWrite(t, repo, ".trackers/z-nile/issues/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Live twelve\nslug: live-twelve\ncreated: 2026-12-04\ntributary: ui\nstatus: new\n---\n\n# c0012: Live twelve\n")
	testWithdrawnGit(t, repo, "add", "-A")
	testWithdrawnGit(t, repo, "commit", "-qm", "seed items")

	testWithdrawnGit(t, repo, "rm", "-rq", ".trackers/z-nile/issues/c0009")
	testWithdrawnWrite(t, repo, ".trackers/compaction.txt", "c0009 c0010\n")
	testWithdrawnGit(t, repo, "add", "-A")
	testWithdrawnGit(t, repo, "commit", "-qm", "renumber c0009 to c0010")

	shimScript := fmt.Sprintf(`#!/bin/sh
has_diff=0
has_names=0
for arg in "$@"; do
  case "$arg" in
    --diff-filter=D) has_diff=1 ;;
    --name-only) has_names=1 ;;
  esac
done
if [ "$has_diff" = "1" ] && [ "$has_names" = "1" ]; then
  printf 'hit\n' >> %q
  if [ -f %q ]; then
    exit 1
  fi
  i=0
  while [ ! -f %q ] && [ "$i" -lt 600 ]; do
    sleep 0.025
    i=$((i + 1))
  done
  if [ -f %q ]; then
    exit 1
  fi
fi
exec %q "$@"
`, filepath.Join(gateDir, "started"), filepath.Join(gateDir, "fail"), filepath.Join(gateDir, "release"), filepath.Join(gateDir, "fail"), realGit)
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(shimScript), 0o755); err != nil {
		t.Fatal(err)
	}

	var filtered []string
	pathVal := shimDir
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			pathVal = shimDir + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
			continue
		}
		filtered = append(filtered, kv)
	}
	env = append(filtered, "PATH="+pathVal, "GIT_OPTIONAL_LOCKS=0")
	return repo, filepath.Join(repo, ".git"), gateDir, env
}

func scanCount(gateDir string) int {
	b, err := os.ReadFile(filepath.Join(gateDir, "started"))
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func waitScans(t *testing.T, gateDir string, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if scanCount(gateDir) >= want {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d scan(s); got %d", want, scanCount(gateDir))
}

func hasWithdrawn(stubs []WithdrawnStub, id, fate, to string) bool {
	for _, s := range stubs {
		if s.ID == id && s.Fate == fate && s.To == to {
			return true
		}
	}
	return false
}

func TestApplyWithdrawnFilter(t *testing.T) {
	t.Parallel()
	raw := []trackerfmt.Withdrawn{
		{ID: "c0001", When: "2026-12-01", Subject: "live again", Fate: "removed"},
		{ID: "c0002", When: "2026-12-02", Subject: "renumbered", Fate: "removed"},
		{ID: "R0003", When: "2026-12-03", Subject: "withdrawn raft", Fate: "withdrawn"},
	}
	exists := map[string]bool{"c0001": true}
	compaction := map[string]string{"c0002": "c0010"}

	stubs1, cut1 := applyWithdrawnFilter(raw, exists, compaction)
	if cut1 != 0 || len(stubs1) != 2 {
		t.Fatalf("got len=%d cut=%d want len=2 cut=0: %+v", len(stubs1), cut1, stubs1)
	}
	if stubs1[0].ID != "c0002" || stubs1[0].Kind != "ticket" || stubs1[0].Fate != "renumbered" || stubs1[0].To != "c0010" {
		t.Fatalf("unexpected stubs1[0]: %+v", stubs1[0])
	}
	if stubs1[1].ID != "R0003" || stubs1[1].Kind != "raft" || stubs1[1].Fate != "withdrawn" || stubs1[1].To != "" {
		t.Fatalf("unexpected stubs1[1]: %+v", stubs1[1])
	}

	// Returned slice must be fresh so callers mutating it do not affect subsequent calls.
	stubs1[0].Fate = "mutated"
	stubs2, _ := applyWithdrawnFilter(raw, exists, compaction)
	if stubs2[0].Fate != "renumbered" {
		t.Fatalf("applyWithdrawnFilter reused backing slice: %+v", stubs2[0])
	}

	// Verify WithdrawnMax cap and cut count.
	many := make([]trackerfmt.Withdrawn, 0, trackerfmt.WithdrawnMax+5)
	for i := 0; i < trackerfmt.WithdrawnMax+5; i++ {
		many = append(many, trackerfmt.Withdrawn{
			ID:      fmt.Sprintf("c%04d", i+100),
			When:    "2026-12-01",
			Subject: "removed",
			Fate:    "removed",
		})
	}
	capped, cut := applyWithdrawnFilter(many, nil, nil)
	if len(capped) != trackerfmt.WithdrawnMax || cut != 5 {
		t.Fatalf("cap mismatch: len=%d cut=%d want len=%d cut=5", len(capped), cut, trackerfmt.WithdrawnMax)
	}
}

func TestAsyncWithdrawnColdStartAndConvergence(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)

	idx := New(Config{
		RepoRoot:       repo,
		GitCommonDir:   gitDir,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo},
		AsyncWithdrawn: true,
	})
	defer idx.Close()

	// Cold Get must return while the withdrawn scan is still blocked (shim sleeps 15s unless released).
	snap, hit, err := idx.Get(ctx)
	if err != nil || hit {
		t.Fatalf("cold Get failed: hit=%v err=%v", hit, err)
	}
	if _, serr := os.Stat(filepath.Join(gateDir, "release")); serr == nil {
		t.Fatal("release marker unexpectedly existed when cold Get returned")
	}
	if snap.Withdrawn == nil || len(snap.Withdrawn) != 0 {
		t.Fatalf("expected empty non-nil Withdrawn while cold scan blocked, got %#v", snap.Withdrawn)
	}
	waitScans(t, gateDir, 1, 5*time.Second)

	// Stats must be lock-free even while idx.mu is held exclusively.
	idx.mu.Lock()
	statsDone := make(chan Stats, 1)
	go func() { statsDone <- idx.Stats() }()
	select {
	case st := <-statsDone:
		if st.ItemCount == 0 || st.MainCommitSHA == "" {
			t.Fatalf("Stats missing snapshot metadata: %+v", st)
		}
	case <-time.After(time.Second):
		idx.mu.Unlock()
		t.Fatal("Stats blocked on idx.mu")
	}
	idx.mu.Unlock()

	_, etag1, ok1 := idx.UnitsJSON(ctx)
	if !ok1 {
		t.Fatal("UnitsJSON failed while withdrawn scan blocked")
	}

	// Release scan and wait for withdrawn stub to converge with a fresh ETag.
	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	var etag2 string
	converged := false
	for time.Now().Before(deadline) {
		body, etag, ok := idx.UnitsJSON(ctx)
		if ok {
			var env struct {
				Facts struct {
					Units []struct {
						ID    string `json:"id"`
						State string `json:"state"`
						Fate  string `json:"fate"`
						To    string `json:"to"`
					} `json:"units"`
				} `json:"facts"`
			}
			if json.Unmarshal(body, &env) == nil {
				for _, u := range env.Facts.Units {
					if u.ID == "c0009" && u.State == "withdrawn" && u.Fate == "renumbered" && u.To == "c0010" {
						etag2 = etag
						converged = true
						break
					}
				}
			}
		}
		if converged {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !converged {
		t.Fatal("c0009 did not converge after async withdrawn scan completed")
	}
	if etag2 == etag1 {
		t.Fatalf("UnitsJSON ETag did not advance after withdrawn convergence: %q", etag2)
	}
	idx.Close()
}

func TestAsyncWithdrawnAdvancePreservesCacheAndCoalesces(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)
	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := New(Config{
		RepoRoot:       repo,
		GitCommonDir:   gitDir,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo},
		AsyncWithdrawn: true,
	})
	defer idx.Close()

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("cold Get: %v", err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		s, _, _ := idx.Get(ctx)
		if hasWithdrawn(s.Withdrawn, "c0009", "renumbered", "c0010") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	before := scanCount(gateDir)

	// Block scan, delete c0011, verify cached c0009 stays visible.
	_ = os.Remove(filepath.Join(gateDir, "release"))
	testWithdrawnGit(t, repo, "rm", "-rq", ".trackers/z-nile/issues/c0011")
	testWithdrawnGit(t, repo, "commit", "-qm", "remove c0011")

	sDuring, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("Get after c0011 deletion: %v", err)
	}
	if !hasWithdrawn(sDuring.Withdrawn, "c0009", "renumbered", "c0010") {
		t.Fatalf("cached c0009 lost during blocked advance: %+v", sDuring.Withdrawn)
	}
	waitScans(t, gateDir, before+1, 3*time.Second)

	// Delete c0012 while first advance scan is still running: worker must coalesce single-flight.
	testWithdrawnGit(t, repo, "rm", "-rq", ".trackers/z-nile/issues/c0012")
	testWithdrawnGit(t, repo, "commit", "-qm", "remove c0012")
	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("Get after c0012 deletion: %v", err)
	}
	if got := scanCount(gateDir); got != before+1 {
		t.Fatalf("expected single-flight worker while blocked, got %d scans (before=%d)", got, before)
	}

	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(4 * time.Second)
	converged := false
	for time.Now().Before(deadline) {
		s, _, _ := idx.Get(ctx)
		if hasWithdrawn(s.Withdrawn, "c0009", "renumbered", "c0010") &&
			hasWithdrawn(s.Withdrawn, "c0011", "removed", "") &&
			hasWithdrawn(s.Withdrawn, "c0012", "removed", "") {
			converged = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !converged {
		t.Fatal("coalesced advance did not converge c0009, c0011, and c0012")
	}
}

func TestAsyncWithdrawnFailureBackoffAndInvalidateRetry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)
	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := New(Config{
		RepoRoot:       repo,
		GitCommonDir:   gitDir,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo},
		AsyncWithdrawn: true,
	})
	defer idx.Close()

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("cold Get: %v", err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		s, _, _ := idx.Get(ctx)
		if hasWithdrawn(s.Withdrawn, "c0009", "renumbered", "c0010") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Make withdrawn git log fail and delete c0011.
	if err := os.WriteFile(filepath.Join(gateDir, "fail"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testWithdrawnGit(t, repo, "rm", "-rq", ".trackers/z-nile/issues/c0011")
	testWithdrawnGit(t, repo, "commit", "-qm", "remove c0011")
	before := scanCount(gateDir)

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("Get on failed scan commit: %v", err)
	}
	waitScans(t, gateDir, before+1, 3*time.Second)

	// Wait for worker to finish recording withdrawnFailedSHA.
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		idx.withdrawnMu.Lock()
		running := idx.withdrawnRunning
		failed := idx.withdrawnFailedSHA
		idx.withdrawnMu.Unlock()
		if !running && failed != "" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Repeated Get on the same SHA must not spin-respawn and must keep cached c0009.
	sAfterFail, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("Get after failure: %v", err)
	}
	if !hasWithdrawn(sAfterFail.Withdrawn, "c0009", "renumbered", "c0010") {
		t.Fatalf("cached c0009 lost after failed scan: %+v", sAfterFail.Withdrawn)
	}
	if got := scanCount(gateDir); got != before+1 {
		t.Fatalf("expected failed SHA backoff without respawn, got %d (before=%d)", got, before)
	}

	// Remove fail flag and call Invalidate: next Get must retry and converge c0011.
	_ = os.Remove(filepath.Join(gateDir, "fail"))
	idx.Invalidate()
	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("Get after Invalidate: %v", err)
	}
	deadline = time.Now().Add(4 * time.Second)
	converged := false
	for time.Now().Before(deadline) {
		s, _, _ := idx.Get(ctx)
		if hasWithdrawn(s.Withdrawn, "c0011", "removed", "") {
			converged = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !converged {
		t.Fatal("Invalidate did not retry previously failed withdrawn SHA")
	}
}

func TestSyncWithdrawnDefaultParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)
	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := New(Config{
		RepoRoot:     repo,
		GitCommonDir: gitDir,
		Env:          env,
		Bus:          &statebus.Bus{RepoRoot: repo},
	})
	defer idx.Close()

	snap, hit, err := idx.Get(ctx)
	if err != nil || hit {
		t.Fatalf("sync cold Get failed: hit=%v err=%v", hit, err)
	}
	if !hasWithdrawn(snap.Withdrawn, "c0009", "renumbered", "c0010") {
		t.Fatalf("expected synchronous withdrawn stub c0009 on default Config, got %+v", snap.Withdrawn)
	}
	idx.withdrawnMu.Lock()
	running := idx.withdrawnRunning
	idx.withdrawnMu.Unlock()
	if running {
		t.Fatal("default AsyncWithdrawn=false must not spawn a background worker")
	}
}

func TestAsyncWithdrawnCloseCancelsBlockedScan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)

	idx := New(Config{
		RepoRoot:       repo,
		GitCommonDir:   gitDir,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo},
		AsyncWithdrawn: true,
	})

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("cold Get: %v", err)
	}
	waitScans(t, gateDir, 1, 3*time.Second)

	t0 := time.Now()
	idx.Close()
	if time.Since(t0) > 5*time.Second {
		t.Fatalf("Close blocked too long on cancelled withdrawn scan: %v", time.Since(t0))
	}
	idx.Close() // idempotent
}

func TestAsyncWithdrawnNonDeletionCommitSkipsRescan(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)
	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := New(Config{
		RepoRoot:       repo,
		GitCommonDir:   gitDir,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo},
		AsyncWithdrawn: true,
	})
	defer idx.Close()

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("cold Get: %v", err)
	}
	deadline := time.Now().Add(4 * time.Second)
	converged := false
	for time.Now().Before(deadline) {
		s, _, _ := idx.Get(ctx)
		if hasWithdrawn(s.Withdrawn, "c0009", "renumbered", "c0010") {
			converged = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !converged {
		t.Fatal("c0009 did not converge at sha1")
	}
	before := scanCount(gateDir)

	// Non-deletion code commit (Case 3 treeSkip) followed by Invalidate + Get (Case 2).
	testWithdrawnWrite(t, repo, "README.md", "non-deletion change\n")
	testWithdrawnGit(t, repo, "add", "README.md")
	testWithdrawnGit(t, repo, "commit", "-qm", "code-only commit")

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("Get after non-deletion commit: %v", err)
	}
	idx.Invalidate()
	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("Get after Invalidate on non-deletion commit: %v", err)
	}
	// Give any erroneously spawned goroutine a brief window to hit the git shim.
	time.Sleep(150 * time.Millisecond)
	if got := scanCount(gateDir); got != before {
		t.Fatalf("non-deletion commit triggered %d extra withdrawn scan(s) (before=%d, after=%d)", got-before, before, got)
	}
}

func TestAsyncWithdrawnNonDeletionCommitRetriesAfterFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo, gitDir, gateDir, env := seedWithdrawnRepo(t)
	if err := os.WriteFile(filepath.Join(gateDir, "fail"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := New(Config{
		RepoRoot:       repo,
		GitCommonDir:   gitDir,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo},
		AsyncWithdrawn: true,
	})
	defer idx.Close()

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("cold Get: %v", err)
	}
	waitScans(t, gateDir, 1, 3*time.Second)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		idx.withdrawnMu.Lock()
		running := idx.withdrawnRunning
		failed := idx.withdrawnFailedSHA
		idx.withdrawnMu.Unlock()
		if !running && failed != "" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Clear fail flag and land a non-deletion code commit (Case 3).
	// Get without Invalidate must retry the withdrawn scan on the new mainSHA.
	_ = os.Remove(filepath.Join(gateDir, "fail"))
	if err := os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testWithdrawnWrite(t, repo, "README.md", "non-deletion retry commit\n")
	testWithdrawnGit(t, repo, "add", "README.md")
	testWithdrawnGit(t, repo, "commit", "-qm", "code-only commit after failure")

	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatalf("Get after non-deletion commit: %v", err)
	}
	deadline = time.Now().Add(4 * time.Second)
	converged := false
	for time.Now().Before(deadline) {
		s, _, _ := idx.Get(ctx)
		if hasWithdrawn(s.Withdrawn, "c0009", "renumbered", "c0010") {
			converged = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !converged {
		t.Fatal("non-deletion commit after failed withdrawn scan did not retry on Get without Invalidate")
	}
}
