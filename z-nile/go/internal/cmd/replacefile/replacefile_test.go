package replacefile

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func run(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	st, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode()
}

// serial: changes the process's working folder
func TestHelpAndUsage(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, help := range []string{"-h", "--help"} {
		if code, out, errOut := run(t, "", help); code != 0 || !strings.HasPrefix(out, "usage: zn replace-file") || errOut != "" {
			t.Errorf("%s: exit %d %q %q", help, code, out, errOut)
		}
	}
	for _, args := range [][]string{nil, {"--no-such-flag"}, {"-x", "a"}, {"a", "b", "c"}, {"--"}} {
		if code, out, errOut := run(t, "", args...); code != 2 || out != "" || !strings.Contains(errOut, "usage:") {
			t.Errorf("%v: exit %d %q %q", args, code, out, errOut)
		}
	}
	if got := names(t, dir); got != "" {
		t.Errorf("usage wrote %q", got)
	}
}

// serial: changes the process's working folder
func TestDashFileAfterDoubleDash(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if code, _, errOut := run(t, "dash-ok", "--", "-dashfile"); code != 0 {
		t.Fatalf("exit %d %q", code, errOut)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "-dashfile")); err != nil || string(b) != "dash-ok" {
		t.Errorf("%q %v", b, err)
	}
}

func TestStdinAndSourceWrite0644(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dest := filepath.Join(dir, "dest")
	if code, _, errOut := run(t, "from-stdin", dest); code != 0 {
		t.Fatalf("stdin: exit %d %q", code, errOut)
	}
	if b, _ := os.ReadFile(dest); string(b) != "from-stdin" || mode(t, dest).Perm() != 0o644 {
		t.Errorf("stdin: %q %v", b, mode(t, dest))
	}
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("from-src"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "ignored", dest, src); code != 0 {
		t.Fatalf("src: exit %d %q", code, errOut)
	}
	if b, _ := os.ReadFile(dest); string(b) != "from-src" || mode(t, dest).Perm() != 0o644 {
		t.Errorf("src: %q %v", b, mode(t, dest))
	}
	if got := names(t, dir); got != "dest src" {
		t.Errorf("left %q", got)
	}
}

func TestSymlinksAreReplacedNotFollowed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "victim-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "victim-dir", "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "victim"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"victim-dir", "victim"} {
		link := filepath.Join(dir, "to-"+target)
		if err := os.Symlink(filepath.Join(dir, target), link); err != nil {
			t.Fatal(err)
		}
		if code, _, errOut := run(t, "new", link); code != 0 {
			t.Fatalf("%s: exit %d %q", target, code, errOut)
		}
		if m := mode(t, link); m&os.ModeSymlink != 0 || m.Perm() != 0o644 {
			t.Errorf("%s: still a link or wrong mode: %v", target, m)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "victim")); string(b) != "original" {
		t.Errorf("the link's target changed: %q", b)
	}
	if got := names(t, filepath.Join(dir, "victim-dir")); got != "keep" {
		t.Errorf("the linked folder changed: %q", got)
	}
	if got := names(t, dir); got != "to-victim to-victim-dir victim victim-dir" {
		t.Errorf("left %q", got)
	}
}

func TestRefusalsKeepDestAndLeaveNoTemp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	real := filepath.Join(dir, "real-dir")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "nope", real); code != 1 || !strings.Contains(errOut, "is a directory") {
		t.Errorf("real dir: exit %d %q", code, errOut)
	}
	dest := filepath.Join(dir, "dest")
	if err := os.WriteFile(dest, []byte("keep-old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "", dest, real); code != 1 || errOut == "" {
		t.Errorf("a folder as source: exit %d %q", code, errOut)
	}
	if code, _, errOut := run(t, "", dest, filepath.Join(dir, "missing")); code != 1 || errOut == "" {
		t.Errorf("a missing source: exit %d %q", code, errOut)
	}
	if b, _ := os.ReadFile(dest); string(b) != "keep-old" {
		t.Errorf("dest changed: %q", b)
	}
	if code, _, _ := run(t, "x", filepath.Join(dir, "no-parent", "dest")); code != 1 {
		t.Errorf("missing parent: exit %d", code)
	}
	if got := names(t, dir); got != "dest real-dir" {
		t.Errorf("left %q", got)
	}
}
