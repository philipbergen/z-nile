package projects_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"znile/internal/projects"
)

func TestNameOKAndShapeOK(t *testing.T) {
	for _, good := range []string{"a", "z-nile", "pickman", "app2", "a-b-c", "x1-y2"} {
		if !projects.NameOK(good) {
			t.Errorf("NameOK(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{"", "A", "1a", "-a", "a-", "a--b", "a_b", "a/b", "__root__"} {
		if projects.NameOK(bad) {
			t.Errorf("NameOK(%q) = true, want false", bad)
		}
	}

	for _, good := range []string{
		"tracker",
		".trackers/__root__",
		".trackers/pickman",
		".trackers/z-nile",
		"pickman/.tracker",
	} {
		if !projects.ShapeOK(good) {
			t.Errorf("ShapeOK(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{
		"",
		".",
		"..",
		"/tracker",
		"../tracker",
		".trackers/next",
		".trackers/watch-passed",
		".trackers/__other__",
		"__root__/.tracker",
		".trackers/a/b",
		"a/b/.tracker",
		".trackers/a--b",
		"next/.tracker/extra",
	} {
		if projects.ShapeOK(bad) {
			t.Errorf("ShapeOK(%q) = true, want false", bad)
		}
	}
}

func TestFolderOfAndRootOf(t *testing.T) {
	if f, ok := projects.FolderOf(".trackers/z-nile"); !ok || f != "z-nile" {
		t.Fatalf("FolderOf(.trackers/z-nile) = (%q, %v)", f, ok)
	}
	if f, ok := projects.FolderOf("pickman/.tracker"); !ok || f != "pickman" {
		t.Fatalf("FolderOf(pickman/.tracker) = (%q, %v)", f, ok)
	}
	for _, none := range []string{"tracker", ".trackers/__root__", ".trackers/next", ".trackers/A", "bad/path"} {
		if f, ok := projects.FolderOf(none); ok || f != "" {
			t.Errorf("FolderOf(%q) = (%q, %v), want (\"\", false)", none, f, ok)
		}
	}

	roots := []string{".trackers/pickman", ".trackers/z-nile"}
	if r, rest, ok := projects.RootOf(".trackers/z-nile/issues/c0520", roots); !ok || r != ".trackers/z-nile" || rest != "issues/c0520" {
		t.Fatalf("RootOf match = (%q, %q, %v)", r, rest, ok)
	}
	if _, _, ok := projects.RootOf(".trackers/z-nile", roots); ok {
		t.Fatal("RootOf matched exact root without trailing slash")
	}
	if _, _, ok := projects.RootOf("other/path", roots); ok {
		t.Fatal("RootOf matched unregistered path")
	}
}

func TestParseValidAndResolution(t *testing.T) {
	raw := strings.Join([]string{
		`# Header comment with 'single' and "double" quotes`,
		`retired = [`,
		`  "tracker", # inline comment`,
		`  'legacy-app/.tracker',`,
		`]`,
		``,
		`[[project]]`,
		`name = 'rootapp'`,
		`root = ".trackers/__root__"`,
		``,
		`[[project]] # trailing comment`,
		`name = "pickman"`,
		`root = ".trackers/pickman"`,
		``,
		`[[project]]`,
		`name = "z-nile"`,
		`root = '.trackers/z-nile'`,
	}, "\n")

	reg, err := projects.Parse(raw)
	if err != nil {
		t.Fatalf("Parse valid: %v", err)
	}
	if !reflect.DeepEqual(reg.Roots(), []string{".trackers/__root__", ".trackers/pickman", ".trackers/z-nile"}) {
		t.Fatalf("Roots() = %v", reg.Roots())
	}
	if !reflect.DeepEqual(reg.AllRoots(), []string{".trackers/__root__", ".trackers/pickman", ".trackers/z-nile", "tracker", "legacy-app/.tracker"}) {
		t.Fatalf("AllRoots() = %v", reg.AllRoots())
	}

	rp, ok := reg.RootProject()
	if !ok || rp.Name != "rootapp" || rp.Home != "." || !projects.IsCatchAll(rp) {
		t.Fatalf("RootProject() = (%+v, %v)", rp, ok)
	}
	if p, ok := reg.ProjectOf(".trackers/pickman"); !ok || p.Name != "pickman" || p.Home != "pickman" {
		t.Fatalf("ProjectOf = (%+v, %v)", p, ok)
	}
	if _, ok := reg.ProjectOf("tracker"); ok {
		t.Fatal("ProjectOf matched retired root")
	}
	if got := reg.HomeOf(".trackers/z-nile/issues/c0520/c0520.md"); got != "z-nile" {
		t.Fatalf("HomeOf(z-nile) = %q", got)
	}
	if got := reg.HomeOf(".trackers/__root__/issues/f0001"); got != "." {
		t.Fatalf("HomeOf(__root__) = %q", got)
	}
	if got := reg.HomeOf("tracker/issues/f0001"); got != "." {
		t.Fatalf("HomeOf(retired) = %q", got)
	}
	if got := reg.PromotedDir(".trackers/__root__", "f0001"); got != "tests/acceptance/f0001" {
		t.Fatalf("PromotedDir(__root__) = %q", got)
	}
	if got := reg.PromotedDir(".trackers/pickman", "f0001"); got != "pickman/tests/acceptance/f0001" {
		t.Fatalf("PromotedDir(pickman) = %q", got)
	}
	if !reflect.DeepEqual(reg.AcceptanceRoots(), []string{"tests/acceptance", "pickman/tests/acceptance", "z-nile/tests/acceptance"}) {
		t.Fatalf("AcceptanceRoots() = %v", reg.AcceptanceRoots())
	}

	cases := []struct {
		dir  string
		want string
		ok   bool
	}{
		{"", "rootapp", true},
		{".", "rootapp", true},
		{"./", "rootapp", true},
		{"pickman/", "pickman", true},
		{"pickman/src/Logic", "pickman", true},
		{".trackers/pickman/", "pickman", true},
		{".trackers/__root__/issues/f0001", "rootapp", true},
		{".trackers", "", false},
		{".trackers/", "", false},
		{".trackers/other", "", false},
		{"tracker", "", false},
		{"tracker/issues", "", false},
		{"legacy-app/.tracker", "", false},
		{"legacy-app/.tracker/issues", "", false},
		{"legacy-app/src", "rootapp", true},
		{"docs/readme", "rootapp", true},
	}
	for _, tc := range cases {
		got, ok := reg.InDir(tc.dir)
		if ok != tc.ok || (ok && got.Name != tc.want) {
			t.Errorf("InDir(%q) = (%q, %v), want (%q, %v)", tc.dir, got.Name, ok, tc.want, tc.ok)
		}
	}
}

func TestParseRejections(t *testing.T) {
	bad := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"no-projects", "retired = [\"tracker\"]\n"},
		{"single-bracket", "[project]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"unknown-array-table", "[[other]]\nname = \"a\"\n"},
		{"unknown-top-key", "extra = \"x\"\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"unknown-proj-key", "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\nhome = \"a\"\n"},
		{"retired-in-project", "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\nretired = [\"tracker\"]\n"},
		{"dup-retired-top", "retired = [\"tracker\"]\nretired = [\"old/.tracker\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"dup-project-key", "[[project]]\nname = \"a\"\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"missing-name", "[[project]]\nroot = \".trackers/a\"\n"},
		{"missing-root", "[[project]]\nname = \"a\"\n"},
		{"bad-escape", "[[project]]\nname = \"a\\q\"\nroot = \".trackers/a\"\n"},
		{"bad-unicode-escape", "[[project]]\nname = \"a\\u123Z\"\nroot = \".trackers/a\"\n"},
		{"trailing-token-kv", "[[project]]\nname = \"a\" junk\nroot = \".trackers/a\"\n"},
		{"trailing-token-header", "[[project]] junk\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"unterminated-basic", "[[project]]\nname = \"a\nroot = \".trackers/a\"\n"},
		{"unterminated-literal", "[[project]]\nname = 'a\nroot = '.trackers/a'\n"},
		{"unterminated-array", "retired = [\"tracker\"\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"missing-comma-array", "retired = [\"tracker\" \"old/.tracker\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"non-array-retired", "retired = \"tracker\"\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"bad-retired-shape", "retired = [\"bad\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"dup-retired-entry", "retired = [\"tracker\", \"tracker\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"retired-overlaps-active", "retired = [\".trackers/a\"]\n[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n"},
		{"dup-project-name", "[[project]]\nname = \"a\"\nroot = \".trackers/a\"\n[[project]]\nname = \"a\"\nroot = \"a/.tracker\"\n"},
		{"dup-root-legacy", "[[project]]\nname = \"a\"\nroot = \"tracker\"\n[[project]]\nname = \"b\"\nroot = \"tracker\"\n"},
		{"two-dot-homes", "[[project]]\nname = \"a\"\nroot = \"tracker\"\n[[project]]\nname = \"b\"\nroot = \".trackers/__root__\"\n"},
		{"znile-root-tracker", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/__root__\"\n"},
		{"reserved-name", "[[project]]\nname = \"next\"\nroot = \".trackers/next\"\n"},
		{"mismatched-root", "[[project]]\nname = \"a\"\nroot = \".trackers/b\"\n"},
	}
	for _, tc := range bad {
		if _, err := projects.Parse(tc.text); err == nil {
			t.Errorf("Parse(%s) succeeded, want error", tc.name)
		}
	}
}

func TestBasicStringEscapesAndLiteralStrings(t *testing.T) {
	// Valid \u0061 -> "a" in basic string; literal single-quoted string keeps backslashes verbatim (tested by invalid name failure)
	reg, err := projects.Parse("[[project]]\nname = \"\\u0061\"\nroot = \".trackers/\\u0061\"\n")
	if err != nil {
		t.Fatalf("Parse valid \\u escape: %v", err)
	}
	if p, ok := reg.Named("a"); !ok || p.Root != ".trackers/a" {
		t.Fatalf("Named(a) = (%+v, %v)", p, ok)
	}
	// In literal string, '\u0061' is literally 6 chars, not "a", so NameOK rejects it.
	if _, err := projects.Parse("[[project]]\nname = '\\u0061'\nroot = '.trackers/a'\n"); err == nil {
		t.Fatal("literal single-quoted string unexpectedly interpreted escape")
	}
}

func TestLoadAndAt(t *testing.T) {
	dir := t.TempDir()
	if _, err := projects.Load(dir); err == nil {
		t.Fatal("Load missing file succeeded")
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, projects.File), []byte("[[project]]\nname = \"alpha\"\nroot = \".trackers/alpha\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := projects.Load(dir)
	if err != nil {
		t.Fatalf("Load valid: %v", err)
	}
	if _, ok := reg.Named("alpha"); !ok {
		t.Fatalf("Load missing alpha: %+v", reg)
	}

	runGit("add", projects.File)
	runGit("-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "seed")

	// Overwrite working tree to verify At ignores working tree
	if err := os.WriteFile(filepath.Join(dir, projects.File), []byte("[[project]]\nname = \"beta\"\nroot = \".trackers/beta\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	atReg, err := projects.At(ctx, dir, "HEAD")
	if err != nil {
		t.Fatalf("At(HEAD): %v", err)
	}
	if _, ok := atReg.Named("alpha"); !ok {
		t.Fatalf("At(HEAD) missing alpha: %+v", atReg)
	}
	if _, ok := atReg.Named("beta"); ok {
		t.Fatalf("At(HEAD) leaked dirty beta: %+v", atReg)
	}
	if _, err := projects.At(ctx, dir, "nonexistent-rev"); err == nil {
		t.Fatal("At(nonexistent-rev) succeeded")
	}
}
