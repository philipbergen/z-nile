package assets

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

// withFiles swaps the embedded tree for the test's.
func withFiles(t *testing.T, m fstest.MapFS) {
	t.Helper()
	old := source
	if m == nil {
		source = nil
	} else {
		source = m
	}
	t.Cleanup(func() { source = old })
}

func appTree() fstest.MapFS {
	return fstest.MapFS{
		"app/index.html":           {Data: []byte("<p>html</p>")},
		"app/live.js":              {Data: []byte("var x = 1;\n")},
		"templates/issue/doc.md":   {Data: []byte("---\nid: {{ID}}\n---\n")},
		"templates/board.html":     {Data: []byte("<title>board</title>")},
		"vendor/marked.umd.js":     {Data: []byte("// marked\n")},
		"templates/raft/check.sh":  {Data: []byte("#!/bin/sh\n"), Mode: 0o755},
		"templates/issue/check.sh": {Data: []byte("#!/bin/sh\n"), Mode: 0o755},
		"templates/raft/doc.md":    {Data: []byte("raft\n")},
		"templates/prompt.md":      {Data: []byte("prompt\n")},
	}
}

// privateTemp is a folder under the test's temp folder whose mode is 0700 (TempDir's folders already are).
func privateTemp(t *testing.T) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "cache")
	if err := os.Mkdir(d, 0o700); err != nil {
		t.Fatal(err)
	}
	return d
}

// serial: swaps the package-level source
func TestNoEmbeddedFilesWithoutTheTag(t *testing.T) {
	withFiles(t, nil)
	if HasEmbedded() || AssetID() != "" {
		t.Fatalf("HasEmbedded() = %v, AssetID() = %q with no tree", HasEmbedded(), AssetID())
	}
	if _, ok := AppFile("index.html"); ok {
		t.Fatal("AppFile found a file with no tree")
	}
	if _, err := ExtractApp(privateTemp(t), os.Getuid()); err == nil || !strings.Contains(err.Error(), "carries no app files") {
		t.Fatalf("ExtractApp with no tree = %v", err)
	}
}

// serial: swaps the package-level source
func TestReadersAndEscapes(t *testing.T) {
	m := appTree()
	withFiles(t, m)
	if b, ok := Template("issue/doc.md"); !ok || !strings.Contains(string(b), "{{ID}}") {
		t.Fatalf("Template(issue/doc.md) = %q, %v", b, ok)
	}
	if b, ok := VendorFile("marked.umd.js"); !ok || string(b) != "// marked\n" {
		t.Fatalf("VendorFile = %q, %v", b, ok)
	}
	for _, bad := range []string{"", "../app/index.html", "/board.html", "missing.md"} {
		if _, ok := Template(bad); ok {
			t.Errorf("Template(%q) found a file", bad)
		}
	}
}

// serial: swaps the package-level source
func TestAssetIDDeterministic(t *testing.T) {
	m := appTree()
	withFiles(t, m)
	a := AssetID()
	if len(a) != 12 || strings.Trim(a, "0123456789abcdef") != "" {
		t.Fatalf("AssetID() = %q, want 12 hex digits", a)
	}
	if AssetID() != a {
		t.Fatal("AssetID changed between calls")
	}
	m2 := appTree()
	m2["app/live.js"] = &fstest.MapFile{Data: []byte("var x = 2;\n")}
	withFiles(t, m2)
	if AssetID() == a {
		t.Fatal("AssetID did not change when a file's content did")
	}
	m3 := appTree()
	m3["templates/prompt2.md"] = m3["templates/prompt.md"]
	delete(m3, "templates/prompt.md")
	withFiles(t, m3)
	if AssetID() == a {
		t.Fatal("AssetID did not change when a file's name did")
	}
}

// serial: swaps the package-level source
func TestExtractAppWritesOnlyHTMLAndJS(t *testing.T) {
	m := appTree()
	withFiles(t, m)
	cache := privateTemp(t)
	root, err := ExtractApp(cache, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(cache)
	if want := filepath.Join(real, "zn", AssetID()); root != want {
		t.Fatalf("root = %q, want %q", root, want)
	}
	var got []string
	filepath.WalkDir(filepath.Join(real, "zn"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			got = append(got, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(got)
	if strings.Join(got, ",") != "z-nile/app/index.html,z-nile/app/live.js" {
		t.Fatalf("extracted %v, want only the page and its script", got)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "z-nile", "app", "index.html")); string(b) != "<p>html</p>" {
		t.Fatalf("index.html = %q", b)
	}
	// a second run leaves the files; a changed file is put back
	p := filepath.Join(root, "z-nile", "app", "live.js")
	if err := os.WriteFile(p, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractApp(cache, os.Getuid()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "var x = 1;\n" {
		t.Fatalf("live.js after a rerun = %q", b)
	}
}

// serial: swaps the package-level source
func TestEveryFolderAndFileIsCreatedPrivate(t *testing.T) {
	m := appTree()
	withFiles(t, m)
	base := filepath.Join(t.TempDir(), "made", "here") // missing parents are made too
	root, err := ExtractApp(base, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{filepath.Dir(filepath.Dir(root)), filepath.Dir(root), root, filepath.Join(root, "z-nile"), filepath.Join(root, "z-nile", "app")} {
		fi, err := os.Lstat(d)
		if err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("%s mode = %v (%v), want 0700", d, fi.Mode().Perm(), err)
		}
	}
	for _, n := range appNames {
		fi, err := os.Lstat(filepath.Join(root, "z-nile", "app", n))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %v (%v), want 0600", n, fi.Mode().Perm(), err)
		}
	}
	if err := CheckPrivateDir(root, os.Getuid()); err != nil {
		t.Fatal(err)
	}
}

// serial: swaps the package-level source
func TestForeignOwnedCacheRefused(t *testing.T) {
	m := appTree()
	withFiles(t, m)
	cache := privateTemp(t)
	if _, err := ExtractApp(cache, os.Getuid()); err != nil {
		t.Fatal(err)
	}
	// the same tree, asked for as another user: the folders are not theirs
	_, err := ExtractApp(cache, os.Getuid()+1)
	if err == nil || !strings.Contains(err.Error(), "owned by user") {
		t.Fatalf("ExtractApp as another user = %v, want an ownership refusal", err)
	}
	if err := CheckPrivateDir(cache, os.Getuid()+1); err == nil || !strings.Contains(err.Error(), cache) {
		t.Fatalf("CheckPrivateDir of another user's folder = %v", err)
	}
	// a link where a folder belongs is refused, naming it
	cache2 := privateTemp(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(cache2, "zn")); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractApp(cache2, os.Getuid()); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("ExtractApp through a link = %v", err)
	}
	// a link where a file belongs is refused
	cache3 := privateTemp(t)
	root, err := ExtractApp(cache3, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(root, "z-nile", "app", "index.html")
	os.Remove(page)
	if err := os.Symlink(filepath.Join(t.TempDir(), "elsewhere"), page); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractApp(cache3, os.Getuid()); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("ExtractApp over a linked file = %v", err)
	}
}

// serial: swaps the package-level source
func TestGroupOrWorldWritableCacheRefused(t *testing.T) {
	m := appTree()
	withFiles(t, m)
	// the zn folder itself open to others
	cache := privateTemp(t)
	zn := filepath.Join(cache, "zn")
	if err := os.Mkdir(zn, 0o700); err != nil {
		t.Fatal(err)
	}
	os.Chmod(zn, 0o777)
	if _, err := ExtractApp(cache, os.Getuid()); err == nil || !strings.Contains(err.Error(), zn) {
		t.Fatalf("ExtractApp with a 0777 zn folder = %v", err)
	}
	// a folder above the cache writable by others, not sticky
	open := filepath.Join(t.TempDir(), "open")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	os.Chmod(open, 0o777)
	if _, err := ExtractApp(filepath.Join(open, "cache"), os.Getuid()); err == nil || !strings.Contains(err.Error(), "writable by group or others") {
		t.Fatalf("ExtractApp below a 0777 folder = %v", err)
	}
	// a group-readable folder in the tree is refused too
	cache2 := privateTemp(t)
	root, err := ExtractApp(cache2, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	os.Chmod(filepath.Join(root, "z-nile"), 0o750)
	if _, err := ExtractApp(cache2, os.Getuid()); err == nil || !strings.Contains(err.Error(), "group and others must have no access") {
		t.Fatalf("ExtractApp with a 0750 folder = %v", err)
	}
	// a file open to others is refused
	os.Chmod(filepath.Join(root, "z-nile"), 0o700)
	os.Chmod(filepath.Join(root, "z-nile", "app", "live.js"), 0o644)
	if _, err := ExtractApp(cache2, os.Getuid()); err == nil || !strings.Contains(err.Error(), "live.js has mode") {
		t.Fatalf("ExtractApp with a 0644 file = %v", err)
	}
}

func TestCacheFolder(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	cases := []struct {
		env  []string
		want string
		bad  string
	}{
		{[]string{"HOME=" + home, "ZN_CACHE=/x/c"}, "/x/c", ""},
		{[]string{"HOME=" + home, "ZN_CACHE=rel"}, "", "must be an absolute path"},
		{[]string{"HOME=" + home, "XDG_CACHE_HOME=" + home}, home, ""},
		{[]string{"HOME=" + home, "XDG_CACHE_HOME=rel"}, filepath.Join(home, ".cache"), ""},
		{[]string{"HOME=" + home, "XDG_CACHE_HOME=/no/such/folder"}, filepath.Join(home, ".cache"), ""},
		{[]string{"HOME=rel"}, "", "must be an absolute path"},
		{nil, "", "HOME is not set"},
	}
	for _, c := range cases {
		got, err := CacheFolder(c.env)
		if c.bad != "" {
			if err == nil || !strings.Contains(err.Error(), c.bad) {
				t.Errorf("CacheFolder(%v) = %q, %v; want %q", c.env, got, err, c.bad)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("CacheFolder(%v) = %q, %v; want %q", c.env, got, err, c.want)
		}
	}
}

// serial: swaps the package-level source
func TestEmbeddedSkillsReadersAndID(t *testing.T) {
	withFiles(t, appTree())
	if HasEmbeddedSkills() || SkillsID() != "" || SkillFiles() != nil || EmbeddedSkillsMap() != nil {
		t.Fatalf("expected no embedded skills when skills/ is absent")
	}
	m := appTree()
	m["skills/z-design/SKILL.md"] = &fstest.MapFile{Data: []byte("# z-design\n")}
	m["skills/z-design/checklists/feature.md"] = &fstest.MapFile{Data: []byte("- check\n")}
	m["skills/z-idea/SKILL.md"] = &fstest.MapFile{Data: []byte("# z-idea\n")}
	withFiles(t, m)

	if !HasEmbeddedSkills() {
		t.Fatal("HasEmbeddedSkills() = false, want true")
	}
	wantFiles := "z-design/SKILL.md,z-design/checklists/feature.md,z-idea/SKILL.md"
	if got := strings.Join(SkillFiles(), ","); got != wantFiles {
		t.Fatalf("SkillFiles() = %q, want %q", got, wantFiles)
	}
	if b, ok := SkillFile("z-design/checklists/feature.md"); !ok || string(b) != "- check\n" {
		t.Fatalf("SkillFile(feature.md) = %q, %v", b, ok)
	}
	for _, bad := range []string{"", "../app/index.html", "/z-idea/SKILL.md", "z-design/missing.md"} {
		if _, ok := SkillFile(bad); ok {
			t.Errorf("SkillFile(%q) unexpectedly succeeded", bad)
		}
	}
	id1 := SkillsID()
	if len(id1) != 12 || strings.Trim(id1, "0123456789abcdef") != "" {
		t.Fatalf("SkillsID() = %q, want 12 lowercase hex", id1)
	}
	if SkillsID() != id1 {
		t.Fatal("SkillsID() is not deterministic")
	}
	sm := EmbeddedSkillsMap()
	if len(sm) != 3 || string(sm["z-idea/SKILL.md"]) != "# z-idea\n" {
		t.Fatalf("EmbeddedSkillsMap() = %#v", sm)
	}
	sm["z-idea/SKILL.md"][0] = 'X'
	if b, ok := SkillFile("z-idea/SKILL.md"); !ok || string(b) != "# z-idea\n" {
		t.Fatalf("mutating EmbeddedSkillsMap() mutated embedded bytes: %q", b)
	}
	m2 := appTree()
	m2["skills/z-design/SKILL.md"] = &fstest.MapFile{Data: []byte("# z-design v2\n")}
	m2["skills/z-design/checklists/feature.md"] = &fstest.MapFile{Data: []byte("- check\n")}
	m2["skills/z-idea/SKILL.md"] = &fstest.MapFile{Data: []byte("# z-idea\n")}
	withFiles(t, m2)
	if SkillsID() == id1 {
		t.Fatal("SkillsID() did not change when a skill file changed")
	}
}
