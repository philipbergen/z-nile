package gitx_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/gitx"
)

// readerRepo is a repository with a nested folder, a link and a gitlink, and its environment.
func readerRepo(t *testing.T, format string) (string, []string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := gittest.Env(t)
	gittest.Run(t, dir, env, "init", "-q", "-b", "main", "--object-format="+format)
	for rel, text := range map[string]string{"a.txt": "a\n", "d/e/b.txt": "b\n", "d/c.txt": "c\n"} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("a.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env, "add", "-A")
	gittest.Run(t, dir, env, "commit", "-q", "-m", "one")
	head := gittest.Run(t, dir, env, "rev-parse", "HEAD")
	gittest.Run(t, dir, env, "update-index", "--add", "--cacheinfo", "160000,"+head+",d/sub")
	gittest.Run(t, dir, env, "commit", "-q", "-m", "gitlink")
	return dir, env
}

// lsTree parses `git ls-tree -z` output.
func lsTree(t *testing.T, out string) []gitx.TreeEntry {
	t.Helper()
	var list []gitx.TreeEntry
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		meta, path, _ := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		list = append(list, gitx.TreeEntry{Mode: f[0], Type: f[1], OID: f[2], Path: path})
	}
	return list
}

// R3, R6: in a SHA-256 repository a 40-digit name names nothing and a 64-digit one is answered without the store; trees
// parse with 32-byte ids; a gitlink is listed as a commit and never descended into.
func TestReaderSHA256AndGitlinks(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			dir, env := readerRepo(t, format)
			r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env, Files: true})
			defer r.Close()
			width := 40
			if format == "sha256" {
				width = 64
			}
			for _, n := range []int{40, 64} {
				name := strings.Repeat("A", n)
				got, ok, err := r.Resolve(name)
				if err != nil {
					t.Fatal(err)
				}
				if ok != (n == width) || (ok && got != strings.Repeat("a", n)) {
					t.Errorf("Resolve(%d digits) = %q, %v in a %s repository", n, got, ok, format)
				}
			}
			for _, treeish := range []string{"main", "main:d"} {
				out := gittest.Run(t, dir, env, "ls-tree", "-z", treeish)
				got, ok, err := r.Tree(treeish)
				if err != nil || !ok || !reflect.DeepEqual(got, lsTree(t, out+"\x00")) {
					t.Errorf("Tree(%s) = %v, %v, %v; ls-tree says %v", treeish, got, ok, err, lsTree(t, out))
				}
				out = gittest.Run(t, dir, env, "ls-tree", "-r", "-z", treeish)
				got, ok, err = r.Walk(treeish)
				if err != nil || !ok || !reflect.DeepEqual(got, lsTree(t, out+"\x00")) {
					t.Errorf("Walk(%s) = %v, %v, %v; ls-tree -r says %v", treeish, got, ok, err, lsTree(t, out))
				}
			}
			want := 1 // a SHA-256 store is cat-file's to read
			if format == "sha1" {
				want = 0 // a SHA-1 store's loose objects are read from their files (f0643)
			}
			if r.Starts() != want {
				t.Errorf("%d processes; want %d", r.Starts(), want)
			}
			// Without Files every read is cat-file's (AC1's Reader): one batch process, whatever the store.
			plain := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env})
			defer plain.Close()
			if _, ok, err := plain.Resolve("main"); err != nil || !ok {
				t.Fatalf("Resolve(main) without Files: %v, %v", ok, err)
			}
			if _, ok, err := plain.Read("main"); err != nil || !ok {
				t.Fatalf("Read(main) without Files: %v, %v", ok, err)
			}
			if plain.Starts() != 1 {
				t.Errorf("a Reader without Files started %d processes; want its one batch process", plain.Starts())
			}
		})
	}
}

// writeStub puts an executable git first on a PATH and returns the environment.
func writeStub(t *testing.T, env []string, script string) []string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return append(append([]string{}, env...), "PATH="+bin+string(os.PathListSeparator)+"/usr/bin:/bin")
}

// R8: a request with no answer within Timeout fails with the batch command's error shape and the next request starts a
// new process.
func TestReaderTimeout(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	stub := "#!/bin/sh\necho 'warning: slow' >&2\nexec sleep 30\n"
	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: writeStub(t, env, stub), Timeout: 500 * time.Millisecond})
	defer r.Close()
	start := time.Now()
	_, _, err := r.Resolve("HEAD")
	if err == nil || !strings.Contains(err.Error(), "gitx: git cat-file --batch-command: no answer within 500ms") {
		t.Fatalf("a request with no answer: %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("the timeout took %s", time.Since(start))
	}
	if _, _, err := r.Resolve("HEAD"); err == nil {
		t.Fatal("a second request to a hung git succeeded")
	}
	if r.Starts() != 2 {
		t.Errorf("after a timeout the next request started %d processes in all; want a new one (2)", r.Starts())
	}
}

// R11: Args go before cat-file, on the batch process and on the fallback's.
func TestReaderArgs(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	log := filepath.Join(t.TempDir(), "args")
	stub := "#!/bin/sh\necho \"$*\" >>'" + log + "'\nexec '" + gittest.RealGit(t) + "' \"$@\"\n"
	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: writeStub(t, env, stub), Args: []string{"-c", "core.fsmonitor=false"}})
	defer r.Close()
	if _, ok, err := r.Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("Resolve: %v, %v", ok, err)
	}
	text, _ := os.ReadFile(log)
	if got := strings.TrimSpace(string(text)); got != "-c core.fsmonitor=false cat-file --batch-command" {
		t.Errorf("git was started as %q", got)
	}
}

// R8: a process that dies after it answered is an error with its stderr's first line, and the next request starts a
// new one; a cancelled context ends the process and every later request returns ctx.Err() wrapped.
func TestReaderDeathAndCancel(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	real := gittest.RealGit(t)
	count := filepath.Join(t.TempDir(), "n")
	// The first batch process answers one request, then says why and exits 1; later ones are the real git.
	stub := "#!/bin/sh\nif [ ! -e '" + count + "' ]; then : >'" + count + "'; read line; '" + real + "' cat-file --batch-command <<EOF\n$line\nEOF\necho 'fatal: broken pipe of doom' >&2; exit 1; fi\nexec '" + real + "' \"$@\"\n"
	ctx, cancel := context.WithCancel(context.Background())
	r := gitx.NewReader(ctx, gitx.ReaderOptions{Dir: dir, Env: writeStub(t, env, stub)})
	defer r.Close()
	if _, ok, err := r.Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("first request: %v, %v", ok, err)
	}
	_, _, err := r.Resolve("main")
	if err == nil || !strings.Contains(err.Error(), "gitx: git cat-file --batch-command: ") || !strings.Contains(err.Error(), "fatal: broken pipe of doom") {
		t.Fatalf("a process that died: %v", err)
	}
	if _, ok, err := r.Resolve("main"); !ok || err != nil {
		t.Fatalf("the request after a death: %v, %v", ok, err)
	}
	cancel()
	_, _, err = r.Resolve("HEAD")
	if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "gitx: git cat-file --batch-command: ") {
		t.Errorf("after the context ended: %v", err)
	}
}

// R2: the empty revision names nothing without a process.
func TestReaderEmptyRevision(t *testing.T) {
	t.Parallel()
	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: t.TempDir()})
	defer r.Close()
	if _, ok, err := r.Resolve(""); ok || err != nil {
		t.Errorf("Resolve(\"\") = %v, %v", ok, err)
	}
	if _, _, _, ok, err := r.Info("-x"); ok || err != nil {
		t.Errorf("Info(-x) = %v, %v", ok, err)
	}
	if _, ok, err := r.Read("--all"); ok || err != nil {
		t.Errorf("Read(--all) = %v, %v", ok, err)
	}
	if _, ok, err := r.Walk("-"); ok || err != nil {
		t.Errorf("Walk(-) = %v, %v", ok, err)
	}
	if r.Starts() != 0 {
		t.Errorf("%d processes", r.Starts())
	}
}

// R21, R22: in a session, every form SessionRead serves gives git's own stdout, through one process; anything it does
// not serve (a failure, a form outside R22, an index or reflog revision, ls-tree below the top) is left to git.
func TestSessionReadMatchesGit(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	gittest.Run(t, dir, env, "tag", "-a", "-m", "t", "v1")
	ctx, end := gitx.StartSession(context.Background())
	defer end()
	served := [][]string{
		{"show", "main:a.txt"}, {"show", "HEAD:d/c.txt"}, {"cat-file", "-e", "main"}, {"cat-file", "-t", "v1"},
		{"cat-file", "-s", "main:a.txt"}, {"rev-parse", "HEAD"}, {"rev-parse", "--verify", "v1^{commit}"},
		{"rev-parse", "-q", "--verify", "main:d"}, {"rev-parse", "--verify", "--quiet", "main~1"},
		{"ls-tree", "-z", "main"}, {"ls-tree", "-r", "-z", "--name-only", "main"}, {"ls-tree", "-z", "--name-only", "main", "--"},
		{"ls-tree", "-r", "-z", "--full-tree", "v1"}, {"-c", "core.fsmonitor=false", "show", "main:d/e/b.txt"},
	}
	for _, args := range served {
		got, ok := gitx.SessionRead(ctx, dir, env, args)
		if !ok {
			t.Errorf("SessionRead %v was not served", args)
			continue
		}
		if want := gittestRaw(t, dir, env, args...); got != want {
			t.Errorf("SessionRead %v = %q; git says %q", args, got, want)
		}
	}
	left := [][]string{
		{"show", "main:nope"}, {"show", "main:d"}, {"show", "main"}, {"show", ":a.txt"}, {"show", "main@{0}:a.txt"},
		{"cat-file", "-e", "main:nope"}, {"cat-file", "-p", "main"}, {"rev-parse", "nope"}, {"rev-parse", "--short", "HEAD"},
		{"rev-parse", "--verify", "-q", "-q", "HEAD"}, {"rev-parse", "HEAD@{0}"}, {"rev-parse", "--show-toplevel"},
		{"ls-tree", "main"}, {"ls-tree", "-z", "main", "a.txt"}, {"ls-tree", "-z", "-t", "main"}, {"ls-tree", "-z", "main:a.txt"},
		{"status"}, {"show"}, {"-C", dir, "show", "main:a.txt"},
	}
	for _, args := range left {
		if got, ok := gitx.SessionRead(ctx, dir, env, args); ok {
			t.Errorf("SessionRead %v was served (%q); git must answer it", args, got)
		}
	}
	if _, ok := gitx.SessionRead(ctx, filepath.Join(dir, "d"), env, []string{"ls-tree", "-z", "main"}); ok {
		t.Error("ls-tree without --full-tree below the top was served; git lists only that folder there")
	}
	if got, ok := gitx.SessionRead(ctx, filepath.Join(dir, "d"), env, []string{"ls-tree", "-z", "--full-tree", "main"}); !ok || got != gittestRaw(t, filepath.Join(dir, "d"), env, "ls-tree", "-z", "--full-tree", "main") {
		t.Errorf("ls-tree --full-tree below the top = %q, %v", got, ok)
	}
	// Without a session the process's pooled Reader serves a real git; a stand-in git keeps one process per read.
	if got, ok := gitx.SessionRead(context.Background(), dir, env, []string{"show", "main:a.txt"}); !ok || got != gittestRaw(t, dir, env, "show", "main:a.txt") {
		t.Errorf("SessionRead without a session = %q, %v; the pooled Reader serves it", got, ok)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nexec "+gittest.RealGit(t)+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := append(append([]string{}, env...), "PATH="+bin+":/usr/bin:/bin")
	if _, ok := gitx.SessionRead(context.Background(), dir, stub, []string{"show", "main:a.txt"}); ok {
		t.Error("SessionRead without a session was served under a stand-in git")
	}
}

// The pool: one Reader per folder, environment and Args, shared by every read outside a session, its git ended when
// idle and started again on the next read; a folder made again under the same name gets a new Reader.
func TestPoolReader(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	a := gitx.PoolReader(gitx.ReaderOptions{Dir: dir, Env: env})
	if a == nil || gitx.PoolReader(gitx.ReaderOptions{Dir: filepath.Join(dir, "d", ".."), Env: env}) != a {
		t.Fatal("PoolReader did not give one Reader for one folder named two ways")
	}
	if gitx.PoolReader(gitx.ReaderOptions{Dir: dir, Env: append(append([]string{}, env...), "X_POOL=1")}) == a {
		t.Error("another environment shared a pooled Reader")
	}
	// HEAD~0 is a revision only cat-file answers (Native reads plain names), so each read asks the pooled process
	for i := 0; i < 3; i++ {
		if _, ok, err := a.Resolve("HEAD~0"); !ok || err != nil {
			t.Fatalf("pooled Resolve: %v, %v", ok, err)
		}
	}
	if a.Starts() != 1 {
		t.Errorf("three reads started %d processes; want 1", a.Starts())
	}
	time.Sleep(time.Second)
	if _, ok, err := a.Resolve("HEAD~0"); !ok || err != nil || a.Starts() != 2 {
		t.Errorf("a read after the idle end: %v, %v, %d starts; want a second process", ok, err, a.Starts())
	}
	moved := dir + ".old"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env, "init", "-q", "-b", "main")
	if gitx.PoolReader(gitx.ReaderOptions{Dir: dir, Env: env}) == a {
		t.Error("a folder made again under the same name kept the old Reader")
	}
}

// TestNativeRepoCachedAndInvalidated verifies Reader caches *nativeRepo across reads and invalidates on config/HEAD changes.
func TestNativeRepoCachedAndInvalidated(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env, Files: true})
	defer r.Close()
	if _, ok, err := r.Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("first Resolve: %v, %v", ok, err)
	}
	if _, ok, err := r.Read("HEAD"); !ok || err != nil {
		t.Fatalf("second Read: %v, %v", ok, err)
	}
	if r.Starts() != 0 {
		t.Fatalf("expected 0 git starts with Files: true, got %d", r.Starts())
	}
	// Mutating .git/config must invalidate the cached nativeRepo cleanly.
	cfgPath := filepath.Join(dir, ".git", "config")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, append(raw, []byte("\n# touch\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("Resolve after config change: %v, %v", ok, err)
	}
	// Setting core.worktree makes nativeRepo decline so Reader falls back to git cat-file.
	if err := os.WriteFile(cfgPath, append(raw, []byte("\n[core]\n\tworktree = .\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Read("HEAD"); !ok || err != nil {
		t.Fatalf("Read after core.worktree: %v, %v", ok, err)
	}
	if r.Starts() == 0 {
		t.Fatal("expected fallback to git after core.worktree invalidated nativeRepo")
	}
}

// TestReaderIdleReleasesNativeRepo verifies a native-only Reader releases its cached nativeRepo after Idle.
func TestReaderIdleReleasesNativeRepo(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	gittest.Run(t, dir, env, "repack", "-a", "-d", "-q")
	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env, Files: true, Idle: 50 * time.Millisecond})
	defer r.Close()
	if _, ok, err := r.Read("HEAD^{tree}"); !ok || err != nil {
		t.Fatalf("first Read: %v, %v", ok, err)
	}
	if !gitx.HasNativeRepo(r) {
		t.Fatal("expected Reader to cache nativeRepo after native Read")
	}
	deadline := time.Now().Add(2 * time.Second)
	for gitx.HasNativeRepo(r) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if gitx.HasNativeRepo(r) {
		t.Fatal("expected Reader idle timer to release nativeRepo")
	}
	// Subsequent Read re-opens cleanly with 0 git starts.
	if _, ok, err := r.Read("HEAD^{tree}"); !ok || err != nil {
		t.Fatalf("Read after idle release: %v, %v", ok, err)
	}
	if r.Starts() != 0 {
		t.Fatalf("expected 0 git starts after native re-open, got %d", r.Starts())
	}
}

// TestReaderTreeCacheMutationIsolated verifies mutating Object.Data from a tree read does not corrupt cached bytes.
func TestReaderTreeCacheMutationIsolated(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	r := gitx.NewReader(context.Background(), gitx.ReaderOptions{Dir: dir, Env: env, Files: true})
	defer r.Close()
	obj1, ok, err := r.Read("HEAD^{tree}")
	if !ok || err != nil || len(obj1.Data) == 0 {
		t.Fatalf("first tree Read: ok=%v err=%v len=%d", ok, err, len(obj1.Data))
	}
	want := bytes.Clone(obj1.Data)
	obj1.Data[0] ^= 0xff
	obj2, ok, err := r.Read("HEAD^{tree}")
	if !ok || err != nil {
		t.Fatalf("second tree Read: ok=%v err=%v", ok, err)
	}
	if !bytes.Equal(obj2.Data, want) {
		t.Fatalf("cached tree bytes corrupted by caller mutation")
	}
}

// TestReaderStampMismatchInvalidatesSession verifies Reader.nativeRepoLocked invalidates the session cache on config edit.
func TestReaderStampMismatchInvalidatesSession(t *testing.T) {
	t.Parallel()
	dir, env := readerRepo(t, "sha1")
	ctx, end := gitx.StartSession(context.Background())
	defer end()

	r := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: dir, Env: env})
	if r == nil {
		t.Fatal("SessionReader returned nil")
	}
	if _, ok, err := r.Resolve("HEAD"); !ok || err != nil {
		t.Fatalf("Resolve HEAD: %v, %v", ok, err)
	}
	if out, _, _, _, ok := gitx.NativeWithContext(ctx, dir, env, []string{"rev-parse", "--show-toplevel"}); !ok || out == "" {
		t.Fatalf("warm NativeWithContext failed: ok=%v out=%q", ok, out)
	}
	cfgPath := filepath.Join(dir, ".git", "config")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, append(raw, []byte("\n[core]\n\tworktree = .\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Read("HEAD"); !ok || err != nil {
		t.Fatalf("Read HEAD after config edit: %v, %v", ok, err)
	}
	if _, _, _, _, ok := gitx.NativeWithContext(ctx, dir, env, []string{"rev-parse", "--show-toplevel"}); ok {
		t.Fatal("expected Reader stamp mismatch to invalidate session nativeRepo cache")
	}
}

// gittestRaw is git's untrimmed stdout.
func gittestRaw(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, _, err := gitx.RunEnv(context.Background(), dir, env, []byte{}, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}
