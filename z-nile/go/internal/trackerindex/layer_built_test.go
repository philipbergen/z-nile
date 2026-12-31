package trackerindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
)

func initLayerTestRepo(t *testing.T) (repo, gitDir string, env []string, runGit func(dir string, args ...string) string) {
	t.Helper()
	tmp := t.TempDir()
	repo = filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env = gittest.Env(t)
	runGit = func(dir string, args ...string) string {
		t.Helper()
		return gittest.Run(t, dir, env, args...)
	}
	runGit(repo, "init", "-q", "-b", "main")
	gitDir = filepath.Join(repo, ".git")
	return repo, gitDir, env, runGit
}

func writeLayerFile(t *testing.T, repo, rel, body string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitOnBranch(t *testing.T, repo string, runGit func(string, ...string) string, branch, base, rel, msg string) string {
	t.Helper()
	if base != "" {
		runGit(repo, "checkout", "-q", "-B", branch, base)
	} else {
		runGit(repo, "checkout", "-q", "-B", branch)
	}
	writeLayerFile(t, repo, rel, msg+"\n")
	runGit(repo, "add", rel)
	runGit(repo, "commit", "-qm", msg)
	sha := runGit(repo, "rev-parse", "HEAD")
	runGit(repo, "checkout", "-q", "main")
	return sha
}

func TestReadLayerBranchRefsFastPrecedence(t *testing.T) {
	t.Parallel()
	if got := ReadLayerBranchRefsFast(""); got != nil {
		t.Fatalf("ReadLayerBranchRefsFast(\"\") = %v, want nil", got)
	}
	if got := ReadLayerBranchesFast(""); got != nil {
		t.Fatalf("ReadLayerBranchesFast(\"\") = %v, want nil", got)
	}

	gdir := filepath.Join(t.TempDir(), ".git")
	shaPackedRemote := strings.Repeat("1", 40)
	shaPackedLocal := strings.Repeat("2", 40)
	shaLooseRemote := strings.Repeat("3", 40)
	shaLooseLocal := strings.Repeat("4", 40)
	shaLooseLocalAlt := strings.Repeat("5", 40)
	shaOriginOnly := strings.Repeat("6", 40)
	shaPackedValid := strings.Repeat("7", 40)

	// packed-refs has remote+local for f0001, remote-only for f0002, remote for f0003,
	// packed local R0002 for f0006 (to test loose R0001 beating packed R0002),
	// and packed valid SHA for f0007 (to test broken loose ref not overwriting packed SHA).
	packed := strings.Join([]string{
		"# pack-refs with: peeled fully-peeled sorted",
		shaPackedLocal + " refs/heads/R0001/1/f0001",
		shaPackedRemote + " refs/remotes/origin/R0001/1/f0001",
		shaOriginOnly + " refs/remotes/origin/R0002/1/f0002",
		shaPackedRemote + " refs/remotes/origin/R0003/1/f0003",
		shaPackedLocal + " refs/heads/R0004/1/f0004",
		shaLooseLocalAlt + " refs/heads/R0005/2/f0005",
		shaPackedLocal + " refs/heads/R0005/1/f0005",
		shaPackedLocal + " refs/heads/R0002/1/f0006",
		shaPackedValid + " refs/heads/R0007/1/f0007",
		"",
	}, "\n")
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gdir, "packed-refs"), []byte(packed), 0o644); err != nil {
		t.Fatal(err)
	}

	writeLoose := func(ref, body string) {
		p := filepath.Join(gdir, filepath.FromSlash(ref))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Loose local overrides packed local for same branch name.
	writeLoose("refs/heads/R0001/1/f0001", shaLooseLocal+"\n")
	// Loose remote overrides packed remote for same branch name.
	writeLoose("refs/remotes/origin/R0002/1/f0002", shaLooseRemote+"\n")
	// Loose local overrides packed remote for same issue ID.
	writeLoose("refs/heads/R0003/1/f0003", shaLooseLocalAlt+"\n")
	// Loose R0001 beats packed R0002 lexicographically.
	writeLoose("refs/heads/R0001/1/f0006", shaLooseLocal+"\n")
	// Broken/unreadable loose ref must not clobber valid packed SHA with "".
	writeLoose("refs/heads/R0007/1/f0007", "ref: refs/heads/does-not-exist\n")

	refs := ReadLayerBranchRefsFast(gdir)
	branches := ReadLayerBranchesFast(gdir)

	cases := map[string]LayerBranchRef{
		"f0001": {Branch: "R0001/1/f0001", SHA: shaLooseLocal},
		"f0002": {Branch: "R0002/1/f0002", SHA: shaLooseRemote},
		"f0003": {Branch: "R0003/1/f0003", SHA: shaLooseLocalAlt},
		"f0004": {Branch: "R0004/1/f0004", SHA: shaPackedLocal},
		"f0005": {Branch: "R0005/1/f0005", SHA: shaPackedLocal},
		"f0006": {Branch: "R0001/1/f0006", SHA: shaLooseLocal},
		"f0007": {Branch: "R0007/1/f0007", SHA: shaPackedValid},
	}
	for id, want := range cases {
		if got := refs[id]; got != want {
			t.Errorf("refs[%s] = %+v, want %+v", id, got, want)
		}
		if got := branches[id]; got != want.Branch {
			t.Errorf("branches[%s] = %q, want %q", id, got, want.Branch)
		}
	}
}

func TestRefreshLayerStateLockedActiveRaftBeatsHistoricalBranch(t *testing.T) {
	t.Parallel()
	repo, gitDir, env, runGit := initLayerTestRepo(t)
	writeLayerFile(t, repo, "seed.txt", "seed\n")
	runGit(repo, "add", "seed.txt")
	runGit(repo, "commit", "-qm", "seed")
	mainSHA := runGit(repo, "rev-parse", "HEAD")
	runGit(repo, "update-ref", "refs/remotes/origin/main", mainSHA)

	// Historical stopped-raft branch for f0001 (lexicographically earlier than active R0010).
	commitOnBranch(t, repo, runGit, "R0001/1/f0001", "origin/main", "old.txt", "tracker: start f0001")
	// Active raft R0010: layer 1 (f0001) is built; layer 2 (f0002) has only tracker: start on top of layer 1.
	commitOnBranch(t, repo, runGit, "R0010/1/f0001", "origin/main", "l1.txt", "f0001: built layer 1")
	commitOnBranch(t, repo, runGit, "R0010/2/f0002", "R0010/1/f0001", "l2.txt", "tracker: start f0002")

	var logCalls [][]string
	idx := New(Config{
		RepoRoot:     repo,
		GitCommonDir: gitDir,
		Env:          env,
		Clock:        func() time.Time { return time.Unix(1_798_000_000, 0) },
		Loader: LoaderHooks{
			OnGitExec: func(args []string) {
				if len(args) > 0 && args[0] == "log" {
					logCalls = append(logCalls, append([]string(nil), args...))
				}
			},
		},
	})
	base := &Snapshot{
		Items: map[string]*IndexedItem{
			"R0010": {ID: "R0010", Kind: "raft", Where: "active"},
			"f0001": {ID: "f0001", Kind: "issue", Where: "active", Raft: "R0010"},
			"f0002": {ID: "f0002", Kind: "issue", Where: "active", Raft: "R0010"},
		},
	}
	fast := IndexKey{RefsSig: "sig-multi"}

	idx.mu.Lock()
	snap, err := idx.applyOverlaysLocked(context.Background(), base, fast)
	idx.mu.Unlock()
	if err != nil {
		t.Fatalf("applyOverlaysLocked: %v", err)
	}
	if len(logCalls) != 2 {
		t.Fatalf("expected exactly 2 git log calls (R0010 layers only, zero for R0001), got %d: %v", len(logCalls), logCalls)
	}
	if !snap.Items["f0001"].Built {
		t.Fatalf("f0001.Built = false, want true")
	}
	if snap.Items["f0002"].Built {
		t.Fatalf("f0002.Built = true, want false (must evaluate against R0010/1/f0001, not origin/main)")
	}
	if got := snap.Items["f0001"].Links.Branch; got != "R0010/1/f0001" {
		t.Fatalf("f0001.Links.Branch = %q, want %q", got, "R0010/1/f0001")
	}
	if got := snap.Items["f0002"].Links.Branch; got != "R0010/2/f0002" {
		t.Fatalf("f0002.Links.Branch = %q, want %q", got, "R0010/2/f0002")
	}
}

func TestRefreshLayerStateLockedMissingOriginMainAdvancesPrevSHA(t *testing.T) {
	t.Parallel()
	repo, gitDir, env, runGit := initLayerTestRepo(t)
	writeLayerFile(t, repo, "seed.txt", "seed\n")
	runGit(repo, "add", "seed.txt")
	runGit(repo, "commit", "-qm", "seed")

	// Intentionally no origin/main ref.
	sha1 := commitOnBranch(t, repo, runGit, "R0001/1/f0001", "main", "l1.txt", "f0001: layer 1")
	sha2 := commitOnBranch(t, repo, runGit, "R0001/2/f0002", "R0001/1/f0001", "l2.txt", "f0002: layer 2")

	var gitCalls [][]string
	idx := New(Config{
		RepoRoot:     repo,
		GitCommonDir: gitDir,
		Env:          env,
		Clock:        func() time.Time { return time.Unix(1_798_000_000, 0) },
		Loader: LoaderHooks{
			OnGitExec: func(args []string) {
				gitCalls = append(gitCalls, append([]string(nil), args...))
			},
		},
	})
	base := &Snapshot{
		Items: map[string]*IndexedItem{
			"R0001": {ID: "R0001", Kind: "raft", Where: "active"},
		},
	}
	fast := IndexKey{RefsSig: "sig1"}

	idx.mu.Lock()
	err := idx.refreshLayerStateLocked(context.Background(), gitDir, base, fast)
	idx.mu.Unlock()
	if err != nil {
		t.Fatalf("refreshLayerStateLocked: %v", err)
	}

	if len(gitCalls) != 1 {
		t.Fatalf("expected 1 git log call (pos==2 only when origin/main absent), got %d: %v", len(gitCalls), gitCalls)
	}
	wantRange := sha1 + ".." + sha2
	if len(gitCalls[0]) != 3 || gitCalls[0][0] != "log" || gitCalls[0][1] != "--format=%s" || gitCalls[0][2] != wantRange {
		t.Fatalf("unexpected git log args: %v, want range %s", gitCalls[0], wantRange)
	}
	if idx.layerBuilt["f0001"] {
		t.Fatalf("pos==1 f0001 should remain false when origin/main is absent")
	}
	if !idx.layerBuilt["f0002"] {
		t.Fatalf("pos==2 f0002 should be true when evaluated against pos==1")
	}
}

func TestRefreshLayerStateLockedDoesNotCacheErrorsAndEvictsAtLimit(t *testing.T) {
	t.Parallel()
	repo, gitDir, env, runGit := initLayerTestRepo(t)
	writeLayerFile(t, repo, "seed.txt", "seed\n")
	runGit(repo, "add", "seed.txt")
	runGit(repo, "commit", "-qm", "seed")
	mainSHA := runGit(repo, "rev-parse", "HEAD")
	runGit(repo, "update-ref", "refs/remotes/origin/main", mainSHA)
	layerSHA := commitOnBranch(t, repo, runGit, "R0001/1/f0001", "origin/main", "l1.txt", "f0001: layer 1")

	var calls int
	idx := New(Config{
		RepoRoot:     repo,
		GitCommonDir: gitDir,
		Env:          env,
		Clock:        func() time.Time { return time.Unix(1_798_000_000, 0) },
		Loader: LoaderHooks{
			OnGitExec: func(args []string) {
				if len(args) > 0 && args[0] == "log" {
					calls++
				}
			},
		},
	})
	base := &Snapshot{
		Items: map[string]*IndexedItem{
			"R0001": {ID: "R0001", Kind: "raft", Where: "active"},
		},
	}

	// (a) Canceled context returns ctx.Err() without poisoning layerRefsSig, layerActiveSig, or layerBuilt.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	idx.mu.Lock()
	err := idx.refreshLayerStateLocked(canceled, gitDir, base, IndexKey{RefsSig: "sig-same"})
	idx.mu.Unlock()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled refreshLayerStateLocked err = %v, want context.Canceled", err)
	}
	if idx.layerRefsSig != "" || idx.layerActiveSig != "" {
		t.Fatalf("canceled refresh must not commit sigs: refsSig=%q activeSig=%q", idx.layerRefsSig, idx.layerActiveSig)
	}
	if _, cached := idx.layerBuiltCache[layerBuiltKey{prevSHA: mainSHA, brSHA: layerSHA}]; cached {
		t.Fatalf("canceled git log must not be stored in layerBuiltCache")
	}

	// Immediate retry with the exact same RefsSig and live context succeeds without manual state mutation.
	calls = 0
	idx.mu.Lock()
	err = idx.refreshLayerStateLocked(context.Background(), gitDir, base, IndexKey{RefsSig: "sig-same"})
	idx.mu.Unlock()
	if err != nil {
		t.Fatalf("retry refreshLayerStateLocked: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 retry git log call after canceled context, got %d", calls)
	}
	if !idx.layerBuilt["f0001"] {
		t.Fatalf("expected f0001 to be built after retry with same RefsSig")
	}

	// (b) Non-context git log error (missing object OID) degrades to Built=false, does not cache,
	// and retries on the next call with the same RefsSig.
	missingSHA := strings.Repeat("a", 40)
	refPath := filepath.Join(gitDir, "refs", "heads", "R0001", "1", "f0001")
	if err := os.WriteFile(refPath, []byte(missingSHA+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls = 0
	idx.mu.Lock()
	err1 := idx.refreshLayerStateLocked(context.Background(), gitDir, base, IndexKey{RefsSig: "sig-bad"})
	built1 := idx.layerBuilt["f0001"]
	_, cachedBad := idx.layerBuiltCache[layerBuiltKey{prevSHA: mainSHA, brSHA: missingSHA}]
	err2 := idx.refreshLayerStateLocked(context.Background(), gitDir, base, IndexKey{RefsSig: "sig-bad"})
	idx.mu.Unlock()
	if err1 != nil || err2 != nil {
		t.Fatalf("non-context git log failure should degrade cleanly, got err1=%v err2=%v", err1, err2)
	}
	if built1 {
		t.Fatalf("errored git log must leave layerBuilt[f0001] false")
	}
	if cachedBad {
		t.Fatalf("errored git log must not be stored in layerBuiltCache")
	}
	if calls != 2 {
		t.Fatalf("expected non-context git log error to retry on same RefsSig (2 calls), got %d", calls)
	}

	// (c) Restore valid ref and pre-fill cache to maxLayerBuiltCache; next insert must reset and bound size.
	if err := os.WriteFile(refPath, []byte(layerSHA+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	idx.mu.Lock()
	idx.layerBuiltCache = make(map[layerBuiltKey]bool, maxLayerBuiltCache)
	for i := 0; i < maxLayerBuiltCache; i++ {
		idx.layerBuiltCache[layerBuiltKey{prevSHA: fmt.Sprintf("%040d", i), brSHA: "b"}] = true
	}
	calls = 0
	err = idx.refreshLayerStateLocked(context.Background(), gitDir, base, IndexKey{RefsSig: "sig-ok"})
	cacheLen := len(idx.layerBuiltCache)
	idx.mu.Unlock()
	if err != nil {
		t.Fatalf("eviction refreshLayerStateLocked: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 git log call after cache prefill, got %d", calls)
	}
	if !idx.layerBuilt["f0001"] {
		t.Fatalf("expected f0001 to be built after restoring valid ref")
	}
	if cacheLen != 1 {
		t.Fatalf("expected layerBuiltCache to reset at maxLayerBuiltCache (%d) and hold 1 entry, got %d", maxLayerBuiltCache, cacheLen)
	}
}
