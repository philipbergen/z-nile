package f0531_acceptance_test

// AC3: the repository's taste.md exists at the checkout's top in the shape the Design names, every entry cites an owner ruling that
// exists, and the Go test the gate runs fails when the file is over 60 lines or missing.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var (
	// - <the rule> (YYYY-MM-DD, <item id>[ <where in it>])
	ruleRe = regexp.MustCompile(`^- (\S.*\S) \(([0-9]{4}-[0-9]{2}-[0-9]{2}), ([fdcR][0-9]{4})((?: [^()]+)?)\)$`)
	// - <the example>: <why, one line> (YYYY-MM-DD, <item id>[ <where in it>])
	exampleRe = regexp.MustCompile(`^- (\S[^:]*): (\S.*\S) \(([0-9]{4}-[0-9]{2}-[0-9]{2}), ([fdcR][0-9]{4})((?: [^()]+)?)\)$`)
	sections  = []string{"## Always", "## Never", "## Loved", "## Hated", "## The bar"}
)

// tasteSections splits taste.md into its "## " sections, comment lines left out; it fails on a heading out of the order.
func tasteSections(t *testing.T, text string) map[string][]string {
	t.Helper()
	text = commentRe.ReplaceAllString(text, "")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if lines[0] != "# Taste" {
		t.Fatalf(`taste.md's first line is %q, not "# Taste"`, lines[0])
	}
	out := make(map[string][]string)
	at, cur := 0, ""
	for _, line := range lines[1:] {
		if strings.HasPrefix(line, "#") {
			if at >= len(sections) || line != sections[at] {
				t.Fatalf("taste.md has the heading %q where %v come, in that order, and no other heading", line, sections)
			}
			cur = line
			at++
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if cur == "" {
			t.Fatalf("taste.md has %q before its first section", line)
		}
		out[cur] = append(out[cur], line)
	}
	if at != len(sections) {
		t.Fatalf("taste.md has %d of the sections %v", at, sections)
	}
	return out
}

var rulingMarker = `(?:Ruled \(user, |Scope decision \(user, |Decided with the user \()`

// cited reports whether item id exists in the checkout's trackers and one of its files records an owner ruling on date.
func cited(t *testing.T, id, date string) bool {
	t.Helper()
	root := repoRoot(t)
	var dirs []string
	for _, kind := range []string{"issues", "rafts"} {
		for _, state := range []string{"", "active", "done"} {
			found, _ := filepath.Glob(filepath.Join(root, ".trackers", "*", kind, state, id))
			dirs = append(dirs, found...)
		}
	}
	marker := regexp.MustCompile(rulingMarker + regexp.QuoteMeta(date) + `|^## W[0-9]+ \([a-z]+, ` + regexp.QuoteMeta(date) + `T`)
	for _, dir := range dirs {
		for _, name := range []string{id + ".md", "rework.md"} {
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if marker.MatchString(line) {
					return true
				}
			}
		}
	}
	return false
}

func TestAC3_TasteFileHasItsShapeAndCitesOwnerRulings(t *testing.T) {
	text := repoFile(t, "taste.md")
	if n := strings.Count(text, "\n") + map[bool]int{true: 1, false: 0}[text != "" && !strings.HasSuffix(text, "\n")]; n > 60 {
		t.Errorf("taste.md has %d lines; the cap is 60", n)
	}
	got := tasteSections(t, text)
	for _, s := range []string{"## Always", "## Never"} {
		if len(got[s]) == 0 {
			t.Errorf("taste.md's %s has no rule", s)
		}
	}
	for _, s := range []string{"## Loved", "## Hated"} {
		if n := len(got[s]); n < 3 || n > 5 {
			t.Errorf("taste.md's %s has %d examples; it holds 3 to 5", s, n)
		}
	}
	if len(got["## The bar"]) == 0 {
		t.Error("taste.md's ## The bar is empty")
	}
	check := func(section, line, date, id string) {
		if !cited(t, id, date) {
			t.Errorf("taste.md %s: %q cites %s on %s, but no tracker file of %s records an owner ruling that day", section, line, id, date, id)
		}
	}
	for _, s := range []string{"## Always", "## Never"} {
		for _, line := range got[s] {
			m := ruleRe.FindStringSubmatch(line)
			if m == nil {
				t.Errorf("taste.md %s: %q is not \"- <the rule> (YYYY-MM-DD, <item id>[ <where in it>])\"", s, line)
				continue
			}
			check(s, line, m[2], m[3])
		}
	}
	for _, s := range []string{"## Loved", "## Hated"} {
		for _, line := range got[s] {
			m := exampleRe.FindStringSubmatch(line)
			if m == nil {
				t.Errorf("taste.md %s: %q is not \"- <the example>: <why, one line> (YYYY-MM-DD, <item id>[ <where in it>])\"", s, line)
				continue
			}
			check(s, line, m[3], m[4])
		}
	}
}

// capRun copies z-nile/go's go.mod and internal/taste into a scratch checkout under the test's temporary folder, writes taste as that
// checkout's taste.md (nil: no file), and runs the cap test there.
func capRun(t *testing.T, taste *string) (string, int) {
	t.Helper()
	top := t.TempDir()
	mod := filepath.Join(top, "z-nile", "go")
	src := goModuleRoot(t)
	files, _ := filepath.Glob(filepath.Join(src, "internal", "taste", "*.go"))
	if len(files) == 0 {
		t.Fatal("z-nile/go/internal/taste has no Go file")
	}
	for _, from := range append(files, filepath.Join(src, "go.mod")) {
		rel, _ := filepath.Rel(src, from)
		raw, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(mod, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if taste != nil {
		if err := os.WriteFile(filepath.Join(top, "taste.md"), []byte(*taste), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-run", "^TestRepositoryTasteWithinCap$", "-v", "./internal/taste")
	cmd.Dir = mod
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOWORK=off")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("go test: %v", err)
		}
		code = ee.ExitCode()
	}
	return out.String(), code
}

func linesOf(n int) *string {
	s := "# Taste\n" + strings.Repeat("- a rule\n", n-1)
	return &s
}

func TestAC3_TheGatesGoTestHoldsTheCap(t *testing.T) {
	if out, code := capRun(t, linesOf(60)); code != 0 || !strings.Contains(out, "--- PASS: TestRepositoryTasteWithinCap") {
		t.Errorf("a 60-line taste.md: exit %d, want the cap test to pass:\n%s", code, out)
	}
	over := *linesOf(60) + "- the sixty-first line" // no final line break: still a line
	if out, code := capRun(t, &over); code == 0 || !strings.Contains(out, "taste.md has 61 lines; the cap is 60") {
		t.Errorf("a 61-line taste.md: exit %d, want the cap test to fail naming 61 and 60:\n%s", code, out)
	}
	if out, code := capRun(t, nil); code == 0 || !strings.Contains(out, "taste.md is missing") {
		t.Errorf("no taste.md: exit %d, want the cap test to fail naming the missing file:\n%s", code, out)
	}
}
