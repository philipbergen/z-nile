package gittest

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// stubTB records a failure instead of failing the test, so a Template failure can be observed. Template calls only
// Helper, TempDir, Fatalf and Fatal; anything else reaches the embedded nil TB and panics, which fails the test loudly.
type stubTB struct {
	testing.TB
	dir    string
	mu     sync.Mutex
	failed bool
	msg    string
}

func (s *stubTB) Helper() {}

func (s *stubTB) TempDir() string {
	d, err := os.MkdirTemp(s.dir, "td-")
	if err != nil {
		s.Fatalf("tempdir: %v", err)
	}
	return d
}

func (s *stubTB) Fatalf(format string, args ...any) {
	s.mu.Lock()
	s.failed, s.msg = true, fmt.Sprintf(format, args...)
	s.mu.Unlock()
	runtime.Goexit()
}

func (s *stubTB) Fatal(args ...any) { s.Fatalf("%s", fmt.Sprint(args...)) }

// call runs Template through a stubTB in its own goroutine and returns the copy, or the failure's message.
func call(t *testing.T, key string, rewrite []string, build func(testing.TB, string)) (dir string, failed bool, msg string) {
	t.Helper()
	s := &stubTB{dir: t.TempDir()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		dir = Template(s, key, rewrite, build)
	}()
	<-done
	return dir, s.failed, s.msg
}

func writeFile(tb testing.TB, path, text string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		tb.Fatal(err)
	}
}

func TestTemplateBuildsEachKeyOnceAndCopiesIndependently(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	build := func(tb testing.TB, dir string) {
		builds.Add(1)
		writeFile(tb, filepath.Join(dir, "repo", ".git", "config"), "url = "+dir+"/origin.git\n")
		writeFile(tb, filepath.Join(dir, "repo", "file.txt"), "seed\n")
	}
	const n = 6
	copies := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			copies[i], _, _ = call(t, "unit-once", []string{"repo/.git/config"}, build)
		}()
	}
	wg.Wait()
	if got := builds.Load(); got != 1 {
		t.Fatalf("built %d times, want once", got)
	}
	seen := map[string]bool{}
	for i, c := range copies {
		if c == "" || seen[c] {
			t.Fatalf("caller %d got %q (empty or shared)", i, c)
		}
		seen[c] = true
		if b, _ := os.ReadFile(filepath.Join(c, "repo", ".git", "config")); string(b) != "url = "+c+"/origin.git\n" {
			t.Fatalf("caller %d: config reads %q, want its own folder", i, b)
		}
	}
	writeFile(t, filepath.Join(copies[0], "repo", "file.txt"), "changed\n")
	if b, _ := os.ReadFile(filepath.Join(copies[1], "repo", "file.txt")); string(b) != "seed\n" {
		t.Fatalf("a write to one copy shows in another: %q", b)
	}
}

func TestTemplateFailuresReachEveryCaller(t *testing.T) {
	t.Parallel()
	broken := func(tb testing.TB, dir string) { tb.Fatalf("the build broke") }
	if _, failed, msg := call(t, "unit-broken", nil, broken); !failed || msg != "the build broke" {
		t.Fatalf("the builder: failed %v msg %q, want its build's own failure", failed, msg)
	}
	want := "gittest: template unit-broken could not be built: see the first test that built it"
	if _, failed, msg := call(t, "unit-broken", nil, broken); !failed || msg != want {
		t.Fatalf("a later caller: failed %v msg %q, want %q", failed, msg, want)
	}
	ok := func(tb testing.TB, dir string) { writeFile(tb, filepath.Join(dir, "a"), "a") }
	if _, failed, msg := call(t, "unit-missing", []string{"no/such/file"}, ok); !failed || !strings.Contains(msg, "no/such/file") {
		t.Fatalf("a missing rewrite path: failed %v msg %q", failed, msg)
	}
	if _, failed, msg := call(t, "", nil, ok); !failed || msg != "gittest: Template needs a key and a build" {
		t.Fatalf("an empty key: failed %v msg %q", failed, msg)
	}
	if _, failed, _ := call(t, "unit-nil", nil, nil); !failed {
		t.Fatal("a nil build must fail")
	}
}

func TestTemplateRefusesFilesAndLinksHoldingItsFolder(t *testing.T) {
	t.Parallel()
	leaky := func(tb testing.TB, dir string) {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			tb.Fatal(err)
		}
		writeFile(tb, filepath.Join(dir, "repo", ".git", "config"), "url = "+dir+"/origin.git\n")
		writeFile(tb, filepath.Join(dir, "repo", ".git", "objects", "info", "alternates"), dir+"/x\n")
		writeFile(tb, filepath.Join(dir, "repo", ".git", "logs", "HEAD"), dir+"\n")
		writeFile(tb, filepath.Join(dir, "repo", ".git", "pointer"), "gitdir: "+real+"/origin.git\n")
		if err := os.Symlink(filepath.Join(dir, "origin.git"), filepath.Join(dir, "repo", "link")); err != nil {
			tb.Fatal(err)
		}
	}
	_, failed, msg := call(t, "unit-leaky", []string{"repo/.git/config"}, leaky)
	if !failed || !strings.Contains(msg, "repo/.git/pointer, repo/link hold the template's folder") {
		t.Fatalf("failed %v msg %q: want one message naming the file and the link", failed, msg)
	}
	if strings.Contains(msg, "alternates") || strings.Contains(msg, "logs/HEAD") {
		t.Fatalf("objects and logs are not read: %q", msg)
	}
	noLink := func(tb testing.TB, dir string) {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			tb.Fatal(err)
		}
		writeFile(tb, filepath.Join(dir, "repo", ".git", "config"), "url = "+dir+"/origin.git\n")
		writeFile(tb, filepath.Join(dir, "repo", ".git", "pointer"), "gitdir: "+real+"/origin.git\n")
		if err := os.Chmod(filepath.Join(dir, "repo", ".git"), 0o750); err != nil {
			tb.Fatal(err)
		}
	}
	c, failed, msg := call(t, "unit-listed", []string{"repo/.git/config", "repo/.git/pointer"}, noLink)
	if failed {
		t.Fatalf("every such file listed: %q", msg)
	}
	realCopy, err := filepath.EvalSymlinks(c)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(c, "repo", ".git", "pointer")); string(b) != "gitdir: "+realCopy+"/origin.git\n" {
		t.Errorf("the resolved form: %q, want %q", b, realCopy)
	}
	if b, _ := os.ReadFile(filepath.Join(c, "repo", ".git", "config")); string(b) != "url = "+c+"/origin.git\n" {
		t.Errorf("the plain form: %q", b)
	}
	if fi, err := os.Stat(filepath.Join(c, "repo", ".git")); err != nil || fi.Mode().Perm() != 0o750 {
		t.Errorf("the copy keeps the build's folder modes: %v %v", fi, err)
	}
	writeFile(t, filepath.Join(c, "repo", "new"), "writable")
}

// TestCleanTemplatesRemovesFoldersAndRebuilds empties the binary's templates.
// serial: CleanTemplates removes every template of the test binary, which a parallel test may be copying
func TestCleanTemplatesRemovesFoldersAndRebuilds(t *testing.T) {
	var builds atomic.Int32
	build := func(tb testing.TB, dir string) {
		builds.Add(1)
		writeFile(tb, filepath.Join(dir, "marker"), "x")
	}
	if _, failed, msg := call(t, "unit-clean", nil, build); failed {
		t.Fatal(msg)
	}
	var folder string
	templates.Range(func(k, v any) bool {
		if k == "unit-clean" {
			folder = v.(*template).dir
		}
		return true
	})
	if !strings.HasPrefix(filepath.Base(folder), "zn-template-gittest-unit-clean-") {
		t.Fatalf("template folder %q", folder)
	}
	CleanTemplates()
	if _, err := os.Lstat(folder); !os.IsNotExist(err) {
		t.Fatalf("CleanTemplates left %s (%v)", folder, err)
	}
	if c, failed, msg := call(t, "unit-clean", nil, build); failed || c == "" || builds.Load() != 2 {
		t.Fatalf("after CleanTemplates the key builds again: %q %v %d", msg, failed, builds.Load())
	}
	CleanTemplates()
}

func TestTemplateKeysBecomeSafeFolderNames(t *testing.T) {
	t.Parallel()
	var dir string
	build := func(tb testing.TB, d string) { dir = d; writeFile(tb, filepath.Join(d, "x"), "x") }
	if _, failed, msg := call(t, "rig-a/b c", nil, build); failed {
		t.Fatal(msg)
	}
	if base := filepath.Base(dir); !strings.HasPrefix(base, "zn-template-gittest-rig-a_b_c-") {
		t.Fatalf("folder %q", base)
	}
	if fi, err := os.Stat(dir); err != nil || time.Since(fi.ModTime()) > time.Hour {
		t.Fatalf("the template folder is a fresh folder: %v %v", fi, err)
	}
}

// TestTemplateRewritesTheResolvedFormOnItsOwn puts the temporary folder behind a link whose resolved path does not
// contain the plain one (unlike macOS's /var and /private/var), so a rewrite of the plain form alone leaves the resolved
// form pointing at the template.
// serial: t.Setenv moves TMPDIR, which every test's TempDir and Template's own template folder read
func TestTemplateRewritesTheResolvedFormOnItsOwn(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	link := filepath.Join(base, "link")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", link)
	build := func(tb testing.TB, dir string) {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			tb.Fatal(err)
		}
		if strings.Contains(resolved, dir) {
			tb.Fatalf("the resolved form %s still holds the plain form %s", resolved, dir)
		}
		writeFile(tb, filepath.Join(dir, "repo", ".git", "pointer"), "gitdir: "+resolved+"/origin.git\n")
		writeFile(tb, filepath.Join(dir, "repo", ".git", "config"), "url = "+dir+"/origin.git\n")
	}
	c, failed, msg := call(t, "unit-resolved-alone", []string{"repo/.git/pointer", "repo/.git/config"}, build)
	if failed {
		t.Fatal(msg)
	}
	realCopy, err := filepath.EvalSymlinks(c)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(c, "repo", ".git", "pointer")); string(b) != "gitdir: "+realCopy+"/origin.git\n" {
		t.Errorf("the resolved form: %q, want %q", b, "gitdir: "+realCopy+"/origin.git\n")
	}
	if b, _ := os.ReadFile(filepath.Join(c, "repo", ".git", "config")); string(b) != "url = "+c+"/origin.git\n" {
		t.Errorf("the plain form: %q, want %q", b, "url = "+c+"/origin.git\n")
	}
}
