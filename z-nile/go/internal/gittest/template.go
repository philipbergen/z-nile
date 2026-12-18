package gittest

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"znile/internal/fxtree"
)

// template is one key's tree: built once per test binary, by the first caller.
type template struct {
	once sync.Once
	dir  string // the built tree, once built
	err  string // why the key cannot be used; "" once built
}

var (
	templates sync.Map // key -> *template
	sweepOnce sync.Once
	madeMu    sync.Mutex
	made      []string // every template folder this binary made, for CleanTemplates
	unsafeKey = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

// Template returns a fresh copy, under t.TempDir(), of the tree build makes. The tree is built once per test binary for
// each key: the first caller builds it in a folder of its own, outside any test's TempDir. Every caller, the first too,
// gets an independent copy (fxtree.Copy). In each file named in rewrite (slash paths relative to the tree), the template's
// absolute folder is replaced by the copy's, in both its plain and its symlink-resolved form. A failed build fails every
// caller, naming the key. Template calls only Helper, TempDir and Fatalf (or Fatal) on t.
//
// After build returns, every regular file of the tree outside an objects or logs folder, and every symlink, is read once:
// a file that holds the template's folder and is not named in rewrite, or a link whose target holds it, would let a
// copy's git reach the shared template, so the key fails, naming each of them.
func Template(t testing.TB, key string, rewrite []string, build func(t testing.TB, dir string)) string {
	t.Helper()
	if key == "" || build == nil {
		t.Fatalf("gittest: Template needs a key and a build")
		return ""
	}
	sweepOnce.Do(func() { fxtree.Sweep(os.TempDir(), time.Hour) }) // a killed run's templates, never cleaned
	v, _ := templates.LoadOrStore(key, &template{})
	tp := v.(*template)
	tp.once.Do(func() {
		// until the build returns, the key is failed: a build that calls Fatal or panics leaves this message
		tp.err = "gittest: template " + key + " could not be built: see the first test that built it"
		dir, err := os.MkdirTemp("", "zn-template-gittest-"+unsafeKey.ReplaceAllString(key, "_")+"-")
		if err != nil {
			tp.err = "gittest: template " + key + ": " + err.Error()
			return
		}
		madeMu.Lock()
		made = append(made, dir)
		madeMu.Unlock()
		build(t, dir)
		if leak := unlisted(dir, rewrite); len(leak) > 0 {
			tp.err = fmt.Sprintf("gittest: template %s: %s hold the template's folder; name each file in rewrite (a link cannot be rewritten)", key, strings.Join(leak, ", "))
			return
		}
		tp.dir, tp.err = dir, ""
	})
	if tp.err != "" {
		t.Fatalf("%s", tp.err)
		return ""
	}
	dst := filepath.Join(t.TempDir(), "tpl")
	if err := fxtree.Copy(tp.dir, dst); err != nil {
		t.Fatalf("gittest: template %s: copy: %v", key, err)
		return ""
	}
	forms := pathForms(tp.dir, dst)
	for _, rel := range rewrite {
		p := filepath.Join(dst, filepath.FromSlash(rel))
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() {
			t.Fatalf("gittest: template %s: rewrite path %s is not a file of the tree (%v)", key, rel, err)
			return ""
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("gittest: template %s: rewrite path %s: %v", key, rel, err)
			return ""
		}
		for _, f := range forms {
			b = bytes.ReplaceAll(b, []byte(f[0]), []byte(f[1]))
		}
		if err := os.WriteFile(p, b, fi.Mode().Perm()); err != nil {
			t.Fatalf("gittest: template %s: rewrite %s: %v", key, rel, err)
			return ""
		}
	}
	return dst
}

// CleanTemplates removes every template this test binary built (fxtree.Release). A package that uses Template calls it
// from TestMain after m.Run (internal/modtest's TestTemplateUsersCleanUp checks it). A later Template call builds its key
// again.
func CleanTemplates() {
	madeMu.Lock()
	dirs := made
	made = nil
	madeMu.Unlock()
	templates.Range(func(k, _ any) bool {
		templates.Delete(k)
		return true
	})
	for _, d := range dirs {
		fxtree.Release(d)
	}
}

// pathForms gives the (template, copy) pairs to replace: the symlink-resolved form first, so the plain form never
// matches inside a resolved path that was already rewritten.
func pathForms(tpl, dst string) [][2]string {
	var out [][2]string
	rt, e1 := filepath.EvalSymlinks(tpl)
	rd, e2 := filepath.EvalSymlinks(dst)
	if e1 == nil && e2 == nil && rt != tpl {
		out = append(out, [2]string{rt, rd})
	}
	return append(out, [2]string{tpl, dst})
}

// unlisted names, sorted, every regular file of the tree at dir (slash path, outside any objects or logs folder) that
// holds dir in either form and is not in rewrite, and every symlink whose target holds it. It starts no process.
func unlisted(dir string, rewrite []string) []string {
	listed := map[string]bool{}
	for _, r := range rewrite {
		listed[r] = true
	}
	forms := []string{dir}
	if r, err := filepath.EvalSymlinks(dir); err == nil && r != dir {
		forms = append(forms, r)
	}
	holds := func(b []byte) bool {
		for _, f := range forms {
			if bytes.Contains(b, []byte(f)) {
				return true
			}
		}
		return false
	}
	var found []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != dir && d.IsDir() && (d.Name() == "objects" || d.Name() == "logs") {
			return filepath.SkipDir // git writes through neither: alternates are read through, reflogs are records
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			if target, err := os.Readlink(p); err == nil && holds([]byte(target)) {
				found = append(found, rel)
			}
			return nil
		}
		if !d.Type().IsRegular() || listed[rel] {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && holds(b) {
			found = append(found, rel)
		}
		return nil
	})
	sort.Strings(found)
	return found
}
