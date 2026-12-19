package gitx_test

import (
	"context"
	"sync"
	"testing"
	"time"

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
