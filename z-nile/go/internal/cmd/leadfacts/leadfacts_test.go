package leadfacts

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"znile/internal/cmd/spendutil"
	"znile/internal/leadtime"
	"znile/internal/store"
)

func floatPtr(v float64) *float64 { return &v }

func TestSpendRowMapping(t *testing.T) {
	t.Parallel()
	t.Run("measured wall row", func(t *testing.T) {
		t.Parallel()
		r := spendutil.Row{
			When:    "2026-12-10 12:30",
			Phase:   "test",
			Minutes: 2.0,
			Wall:    floatPtr(45),
			Subject: "1 run",
		}
		got := SpendRow(r)
		if got.End == 0 || got.Wall == nil || *got.Wall != 45 || got.Typed != 0 || got.Runs != 1 || got.Unread {
			t.Fatalf("unexpected SpendRow: %+v", got)
		}
	})
	t.Run("unmeasured wall falls back to no wall and not typed when measured cell present", func(t *testing.T) {
		t.Parallel()
		r := spendutil.Row{
			When:       "2026-12-10 12:30",
			Phase:      "build",
			Minutes:    5.0,
			Wall:       floatPtr(300),
			Unmeasured: "wall,tokens",
		}
		got := SpendRow(r)
		if got.Wall != nil || got.Typed != 0 || !got.Unread || got.Runs != 1 {
			t.Fatalf("unexpected SpendRow: %+v", got)
		}
	})
	t.Run("typed minutes when no measured cell", func(t *testing.T) {
		t.Parallel()
		r := spendutil.Row{
			When:    "2026-12-10 12:30",
			Phase:   "build",
			Minutes: 10.0,
		}
		got := SpendRow(r)
		if got.Wall != nil || got.Typed != 10.0 || got.Runs != 1 {
			t.Fatalf("unexpected SpendRow: %+v", got)
		}
	})
	t.Run("multi-run subject", func(t *testing.T) {
		t.Parallel()
		r := spendutil.Row{
			When:    "2026-12-10 12:30",
			Phase:   "test",
			Subject: "4 runs",
			Wall:    floatPtr(120),
		}
		got := SpendRow(r)
		if got.Runs != 4 {
			t.Fatalf("Runs = %d, want 4", got.Runs)
		}
	})
	t.Run("bad when gives Runs 0", func(t *testing.T) {
		t.Parallel()
		r := spendutil.Row{When: "not-a-date", Minutes: 5}
		got := SpendRow(r)
		if got.Runs != 0 {
			t.Fatalf("Runs = %d, want 0", got.Runs)
		}
	})
}

func TestDispatchWalkNestedFolders(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	parent := filepath.Join(home, "f0001")
	child := filepath.Join(parent, "zz-review-final-f0001-1")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "attempts-since"), []byte("2026-12-01T00:00:00Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "state.json"), []byte(`{"history":[{"outcome":"quota"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "attempts.tsv"), []byte("step\toutcome\tstarted\tended\tquestions\nz-design\tquota\t2026-12-02T00:00:00Z\t2026-12-02T00:01:00Z\tno\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "state.json"), []byte(`{"history":[{"outcome":"ok"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "attempts.tsv"), []byte("step\toutcome\tstarted\tended\tquestions\nzz-review\tok\t2026-12-02T00:05:00Z\t2026-12-02T00:06:00Z\tno\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := readDispatch(Input{DispatchHome: home}, store.Item{ID: "f0001"})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Found || d.Unreadable || d.Unlogged || len(d.Attempts) != 2 {
		t.Fatalf("unexpected dispatch: %+v", d)
	}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()
	end := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC).Unix()
	_, q := leadtime.DispatchSpans(d, leadtime.Window{Start: start, End: end})
	if q != leadtime.QuotaComplete {
		t.Fatalf("quota = %v, want complete", q)
	}
}

func TestDocVersionsSameSecondOrder(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	docRel := ".trackers/z-nile/issues/done/f0001/f0001.md"
	docAbs := filepath.Join(repo, filepath.FromSlash(docRel))
	if err := os.MkdirAll(filepath.Dir(docAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	sameDate := "2026-12-01T12:00:00Z"
	env := append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_AUTHOR_DATE="+sameDate,
		"GIT_COMMITTER_DATE="+sameDate,
	)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init")
	if err := os.WriteFile(docAbs, []byte("# f0001\n\n## Open to the human\n- F1: question\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", docRel)
	runGit("commit", "-m", "open bullet")
	if err := os.WriteFile(docAbs, []byte("# f0001\n\n## Open to the human\n- F1: question. Ruled (user, 2026-12-01): yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", docRel)
	runGit("commit", "-m", "rule bullet")

	vs, err := docVersions(Input{Ctx: context.Background(), Root: repo, Env: env}, store.Item{ID: "f0001", Root: ".trackers/z-nile", Doc: docRel})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 2 {
		t.Fatalf("len(vs) = %d, want 2", len(vs))
	}
	end := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC).Unix()
	spans := leadtime.OpenSpans(vs, nil, end)
	for _, s := range spans {
		if s.To != s.From || s.To == end {
			t.Fatalf("OpenSpans = %+v, want no unclosed span to %d for same-second open then ruled", spans, end)
		}
	}
}
