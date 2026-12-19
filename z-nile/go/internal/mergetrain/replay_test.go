package mergetrain

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
)

// replayRepo is a repository with main and binds made as `zn done` makes them: a --no-ff merge of a layer onto main.
type replayRepo struct {
	t    *testing.T
	dir  string
	env  []string
	main string
}

func newReplayRepo(t *testing.T) *replayRepo {
	t.Helper()
	r := &replayRepo{t: t, dir: t.TempDir(), env: gittest.Env(t, "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid",
		"GIT_COMMITTER_NAME=c", "GIT_COMMITTER_EMAIL=c@example.invalid", "GIT_AUTHOR_DATE=1700000000 +0000", "GIT_COMMITTER_DATE=1700000000 +0000")}
	r.git("init", "-q", "-b", "main")
	r.write(map[string]string{"shared.txt": "one\ntwo\n", ".trackers/x/issues/active/c0002/c0002.md": "c2\n"})
	r.git("commit", "-qm", "seed")
	r.main = r.git("rev-parse", "HEAD")
	return r
}

func (r *replayRepo) git(args ...string) string {
	r.t.Helper()
	return gittest.Run(r.t, r.dir, r.env, args...)
}

func (r *replayRepo) write(files map[string]string) {
	r.t.Helper()
	for p, c := range files {
		abs := filepath.Join(r.dir, p)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(c), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
}

// bind makes a layer off base writing files, and its bind: a --no-ff merge onto base, then moves (from -> to).
func (r *replayRepo) bind(name, base string, files map[string]string, moves [][2]string) (tip, bind string) {
	r.t.Helper()
	r.git("switch", "-q", "--detach", base)
	r.write(files)
	r.git("commit", "-qm", "work "+name)
	tip = r.git("rev-parse", "HEAD")
	r.git("switch", "-q", "--detach", base)
	r.git("merge", "-q", "--no-ff", "--no-commit", tip)
	for _, m := range moves {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(r.dir, m[1])), 0o755)
		r.git("mv", m[0], m[1])
	}
	r.git("commit", "-qm", name+": bind c0001\n\nVerdict: approve")
	return tip, r.git("rev-parse", "HEAD")
}

func TestReplay(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r := newReplayRepo(t)
	_, a := r.bind("R0001", r.main, map[string]string{"a.txt": "a\n"}, nil)
	tipB, b := r.bind("R0002", r.main, map[string]string{"b.txt": "b\n"}, nil)
	head, status := r.git("rev-parse", "HEAD"), r.git("status", "--porcelain")
	// on its own base: the bind itself
	if res, err := Replay(ctx, r.dir, r.env, b, r.main); err != nil || res.Spec != b {
		t.Fatalf("on its own base: %+v %v", res, err)
	}
	// on another base: base plus the bind's change, parents base and the tip, the bind's message and identity
	res, err := Replay(ctx, r.dir, r.env, b, a)
	if err != nil || res.Spec == "" || res.Spec == b {
		t.Fatalf("on another base: %+v %v", res, err)
	}
	if got := r.git("log", "-1", "--format=%P", res.Spec); got != a+" "+tipB {
		t.Fatalf("parents %s, want %s %s", got, a, tipB)
	}
	if got := r.git("ls-tree", "-r", "--name-only", res.Spec); !strings.Contains(got, "a.txt") || !strings.Contains(got, "b.txt") {
		t.Fatalf("tree: %s", got)
	}
	for _, f := range []string{"%B", "%an %ae %ad", "%cn %ce %cd"} {
		if r.git("log", "-1", "--format="+f, res.Spec) != r.git("log", "-1", "--format="+f, b) {
			t.Fatalf("%s differs from the bind's", f)
		}
	}
	if again, _ := Replay(ctx, r.dir, r.env, b, a); again.Spec != res.Spec {
		t.Fatal("the same replay twice gives the same commit")
	}
	if r.git("rev-parse", "HEAD") != head || r.git("status", "--porcelain") != status {
		t.Fatal("Replay touched HEAD, the index or the working tree")
	}
	// a conflict returns the paths
	_, c1 := r.bind("R0003", r.main, map[string]string{"shared.txt": "one by 3\ntwo\n"}, nil)
	_, c2 := r.bind("R0004", r.main, map[string]string{"shared.txt": "one by 4\ntwo\n"}, nil)
	if res, err := Replay(ctx, r.dir, r.env, c2, c1); err != nil || len(res.Conflicts) != 1 || res.Conflicts[0] != "shared.txt" || res.Spec != "" {
		t.Fatalf("conflict: %+v %v", res, err)
	}
	// a watch file main gained since the bind's base, and a bind that moves a path: the owner rebuilds
	_, w := r.bind("R0005", r.main, map[string]string{"sample.watch.txt": ".trackers/x/issues/active/c0002/c0002.md\n"}, nil)
	_, mv := r.bind("R0006", r.main, map[string]string{"m.txt": "m\n"}, [][2]string{{".trackers/x/issues/active/c0002", ".trackers/x/issues/done/c0002"}})
	if res, err := Replay(ctx, r.dir, r.env, mv, w); err != nil || !strings.Contains(res.Rebuild, "sample.watch.txt") || res.Spec != "" {
		t.Fatalf("watch rule: %+v %v", res, err)
	}
	// a bind that moves nothing is replayed over a watch file
	if res, err := Replay(ctx, r.dir, r.env, a, w); err != nil || res.Spec == "" {
		t.Fatalf("no move, no rebuild: %+v %v", res, err)
	}
	// a commit that is not a bind
	if _, err := Replay(ctx, r.dir, r.env, r.main, a); err == nil {
		t.Fatal("a one-parent commit is not a bind")
	}
}
