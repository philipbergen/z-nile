package gitx_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/gitx"
)

// R17: callers racing for one folder get one Reader, a different Args gets another, and the end closes them all and
// leaves no Reader to make; R18: a nested StartSession shares and its end does nothing.
func TestSessionSharesUnderRace(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	ctx, end := gitx.StartSession(context.Background())
	var wg sync.WaitGroup
	got := make([]*gitx.Reader, 16)
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got[i] = gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env})
		}(i)
	}
	wg.Wait()
	for _, r := range got {
		if r == nil || r != got[0] {
			t.Fatal("racing callers did not share one Reader")
		}
	}
	other := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env, Args: []string{"-c", "core.fsmonitor=false"}})
	if other == got[0] {
		t.Error("a different Args shared a Reader")
	}
	inner, endInner := gitx.StartSession(ctx)
	if gitx.SessionReader(inner, gitx.ReaderOptions{Dir: dir, Env: env}) != got[0] {
		t.Error("a nested session made its own Reader")
	}
	endInner()
	if _, ok, err := got[0].Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("a nested end closed the outer Reader: %v, %v", ok, err)
	}
	if _, ok, err := other.Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("Resolve through the second Reader: %v, %v", ok, err)
	}
	if gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir + "/nonexistent"}) != nil {
		t.Error("a Reader was made for a folder that cannot be resolved")
	}
	end()
	end()
	for _, r := range []*gitx.Reader{got[0], other} {
		if _, _, err := r.Resolve("HEAD"); err == nil {
			t.Error("a Reader answered after its session ended")
		}
	}
	if gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env}) != nil {
		t.Error("a Reader was made after the session ended")
	}
	if gitx.SessionReader(context.Background(), gitx.ReaderOptions{Dir: dir}) != nil {
		t.Error("a Reader was made with no session")
	}
}

// A session's Reader lives as long as one command's reads under load, not the Reader's 2 s default: a command whose
// fetches and pushes take longer than that between two reads still reads through one process (rework's count of git
// processes flaked with a second cat-file under a loaded suite); an Idle the caller names is kept, and the pool keeps
// its short one.
func TestSessionReaderOutlivesSlowSteps(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	ctx, end := gitx.StartSession(context.Background())
	defer end()
	if r := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env}); r == nil || gitx.IdleOf(r) < 30*time.Second {
		t.Errorf("a session Reader ends after %v idle; want at least 30s", gitx.IdleOf(r))
	}
	if r := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env, Args: []string{"-c", "core.quotePath=false"}, Idle: time.Second}); r == nil || gitx.IdleOf(r) != time.Second {
		t.Errorf("a session Reader with Idle 1s ends after %v idle", gitx.IdleOf(r))
	}
	if r := gitx.PoolReader(gitx.ReaderOptions{Dir: dir, Env: env}); r == nil || gitx.IdleOf(r) >= time.Second {
		t.Errorf("a pooled Reader ends after %v idle; want under 1s", gitx.IdleOf(r))
	}
}

// TestSessionCanonicalDirAndRepoCacheLRU verifies relative-path os.Chdir safety, failure non-caching,
// LRU eviction at sessionNativeCap=64 closing pack FDs, and race-free concurrent invalidation.
// serial: calls os.Chdir and measures process-wide /dev/fd count.
func TestSessionCanonicalDirAndRepoCacheLRU(t *testing.T) {
	base := t.TempDir()
	env := gittest.Env(t)
	r1 := filepath.Join(base, "r1")
	r2 := filepath.Join(base, "r2")
	for _, d := range []string{r1, r2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		gittest.Run(t, d, env, "init", "-q", "-b", "main")
		if err := os.WriteFile(filepath.Join(d, "f.txt"), []byte(filepath.Base(d)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gittest.Run(t, d, env, "add", "f.txt")
		gittest.Run(t, d, env, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-qm", "init")
		gittest.Run(t, d, env, "repack", "-a", "-d", "-q")
	}
	want1, err := filepath.EvalSymlinks(r1)
	if err != nil {
		t.Fatal(err)
	}
	want2, err := filepath.EvalSymlinks(r2)
	if err != nil {
		t.Fatal(err)
	}
	ctx, end := gitx.StartSession(context.Background())
	defer end()

	// Relative "." must track os.Chdir rather than returning stale r1.
	// affected: local (saves and restores process cwd around os.Chdir into t.TempDir)
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(r1); err != nil {
		t.Fatal(err)
	}
	if out, _, code, e, ok := gitx.NativeWithContext(ctx, ".", env, []string{"rev-parse", "--show-toplevel"}); !ok || e != nil || code != 0 || strings.TrimSpace(out) != want1 {
		t.Fatalf("relative '.' in r1 = (%q, %d, %v, %v), want %q", out, code, e, ok, want1)
	}
	if err := os.Chdir(r2); err != nil {
		t.Fatal(err)
	}
	if out, _, code, e, ok := gitx.NativeWithContext(ctx, ".", env, []string{"rev-parse", "--show-toplevel"}); !ok || e != nil || code != 0 || strings.TrimSpace(out) != want2 {
		t.Fatalf("relative '.' in r2 = (%q, %d, %v, %v), want %q", out, code, e, ok, want2)
	}

	// Missing directory failure must not be cached; creating the repo later succeeds.
	missing := filepath.Join(base, "later")
	if _, _, _, _, ok := gitx.NativeWithContext(ctx, missing, env, []string{"rev-parse", "--show-toplevel"}); ok {
		t.Fatalf("expected failure for missing dir %s", missing)
	}
	if err := os.MkdirAll(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, missing, env, "init", "-q", "-b", "main")
	wantMissing, err := filepath.EvalSymlinks(missing)
	if err != nil {
		t.Fatal(err)
	}
	if out, _, code, e, ok := gitx.NativeWithContext(ctx, missing, env, []string{"rev-parse", "--show-toplevel"}); !ok || e != nil || code != 0 || strings.TrimSpace(out) != wantMissing {
		t.Fatalf("later-created repo = (%q, %d, %v, %v), want %q", out, code, e, ok, wantMissing)
	}

	// Concurrent reads + invalidations must be race-free.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if id%2 == 0 && j%5 == 0 {
					gitx.InvalidateSession(ctx)
				}
				_, _, _, _, _ = gitx.NativeWithContext(ctx, r1, env, []string{"rev-parse", "--show-toplevel"})
			}
		}(i)
	}
	wg.Wait()

	// LRU cap eviction (64) over 70 distinct symlink aliases must not leak open pack FDs.
	countFDs := func() int {
		entries, err := os.ReadDir("/dev/fd")
		if err != nil {
			t.Skipf("/dev/fd unavailable: %v", err)
		}
		return len(entries)
	}
	template := filepath.Join(base, "tpl")
	if err := os.MkdirAll(template, 0o755); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, template, env, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(template, "p.txt"), []byte("packed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, template, env, "add", "p.txt")
	gittest.Run(t, template, env, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-qm", "init")
	gittest.Run(t, template, env, "repack", "-a", "-d", "-q")

	repos := make([]string, 72)
	for i := range repos {
		dst := filepath.Join(base, "repo-"+filepath.Base(t.TempDir()))
		if err := copyDirSimple(template, dst); err != nil {
			t.Fatal(err)
		}
		repos[i] = dst
	}
	for i := 0; i < 64; i++ {
		if out, _, _, _, ok := gitx.NativeWithContext(ctx, repos[i], env, []string{"ls-tree", "-r", "--name-only", "HEAD"}); !ok || out == "" {
			t.Fatalf("warm repo[%d] ls-tree failed", i)
		}
	}
	before := countFDs()
	for i := 64; i < len(repos); i++ {
		if out, _, _, _, ok := gitx.NativeWithContext(ctx, repos[i], env, []string{"ls-tree", "-r", "--name-only", "HEAD"}); !ok || out == "" {
			t.Fatalf("evict repo[%d] ls-tree failed", i)
		}
	}
	after := countFDs()
	if after > before+4 {
		t.Fatalf("LRU eviction leaked FDs: before=%d after=%d (added %d repos past cap 64)", before, after, len(repos)-64)
	}
}

func copyDirSimple(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}
