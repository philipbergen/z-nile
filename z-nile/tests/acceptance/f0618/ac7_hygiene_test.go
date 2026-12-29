// f0618 AC7: the new and touched Go packages keep zz-arch rule 2 (stdlib only, no cgo, a doc comment on every exported
// name, no shared package importing internal/cmd/*); the skills document the worktree-free transitions; SETUP.md
// names the Git floor; and the guard tables move with the stage (design-review-001 F2): the stage folder survives the
// cache sweep, the stage variables never reach a spec a step starts, and the one line that names .cache/plumbing is on
// the cache-path allow list. SEQUESTERED: check.sh runs it as a command-line test from z-nile/go with F0618_TOP set.
package f0618_hygiene_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestF0618AC7_GoPackageHygiene(t *testing.T) {
	goRoot := filepath.Join(f0618Top(t), "z-nile", "go")

	// Verify shared plumbing packages exist, import stdlib + znile internal (no C, no third-party, no internal/cmd/*),
	// and every exported declaration has a doc comment (zz-arch Rule 2).
	sharedPkgs := []string{
		"internal/gitx",
		"internal/publish",
		"internal/plumbing",
		"internal/trackerstate",
		"internal/dispatch",
	}
	cmdPkgs := []string{
		"internal/cmd/stage",
	}

	checkDir := func(rel string, forbidCmdImport bool) {
		dir := filepath.Join(goRoot, filepath.FromSlash(rel))
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read package dir %s: %v", rel, err)
		}
		goFiles := 0
		fset := token.NewFileSet()
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			goFiles++
			f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse %s/%s: %v", rel, name, err)
			}
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if p == "C" {
					t.Errorf("%s/%s imports C (CGO forbidden)", rel, name)
				}
				if strings.Contains(p, ".") && !strings.HasPrefix(p, "znile/") {
					t.Errorf("%s/%s imports third-party package %q", rel, name, p)
				}
				if forbidCmdImport && strings.HasPrefix(p, "znile/internal/cmd/") {
					t.Errorf("%s/%s imports %q (shared package must not import internal/cmd/*)", rel, name, p)
				}
			}
			for _, decl := range f.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Recv == nil && ast.IsExported(d.Name.Name) && d.Doc == nil {
						t.Errorf("%s/%s: exported func %s missing doc comment", rel, name, d.Name.Name)
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if ts, ok := spec.(*ast.TypeSpec); ok && ast.IsExported(ts.Name.Name) && d.Doc == nil && ts.Doc == nil {
							t.Errorf("%s/%s: exported type %s missing doc comment", rel, name, ts.Name.Name)
						}
					}
				}
			}
		}
		if goFiles == 0 {
			t.Errorf("package %s has no non-test .go files", rel)
		}
	}

	for _, pkg := range sharedPkgs {
		checkDir(pkg, true)
	}
	for _, pkg := range cmdPkgs {
		checkDir(pkg, false)
	}
}

func f0618Top(t *testing.T) string {
	t.Helper()
	top := os.Getenv("F0618_TOP")
	if top == "" {
		t.Fatal("F0618_TOP is not set (check.sh sets it to the checkout)")
	}
	return top
}

func f0618Read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f0618Top(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestF0618AC7_SkillDocs(t *testing.T) {
	// c0372 override: ./zn land renamed to ./zn publish
	for rel, needles := range map[string][]string{
		"z-nile/skills/zz-rules/SKILL.md": {"refs/zn/pending-approve/", "publish --prep", "zn stage", ".cache/plumbing/"},
		"z-nile/skills/z-idea/SKILL.md":   {"publish --capture"},
		"z-nile/skills/z-design/SKILL.md": {"publish --prep", "zn stage"},
		"z-nile/skills/z-raft/SKILL.md":   {"publish --raft"},
		"z-nile/skills/zz-arch/SKILL.md":  {"internal/plumbing"},
		"SETUP.md":                        {"2.38"},
	} {
		text := f0618Read(t, rel)
		for _, n := range needles {
			if !strings.Contains(text, n) {
				t.Errorf("%s does not name %q", rel, n)
			}
		}
	}
}

// f0618Tables reads each existing file of a guard table (its shell or Luau form, or the Go form a cutover moved it
// to) and requires one to exist and every existing one to hold the entry.
func f0618Tables(t *testing.T, what string, entry *regexp.Regexp, rels ...string) {
	t.Helper()
	seen := 0
	for _, rel := range rels {
		b, err := os.ReadFile(filepath.Join(f0618Top(t), filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		seen++
		if !entry.Match(b) {
			t.Errorf("%s: %s lacks %s", what, rel, entry)
		}
	}
	if seen == 0 {
		t.Errorf("%s: none of %v exists", what, rels)
	}
}

func TestF0618AC7_GuardTables(t *testing.T) {
	f0618Tables(t, "the cache sweep keeps the stage", regexp.MustCompile(`(?m)^\s*tests-run\.lock\|[^\n]*\|plumbing[|)]`), "z-nile/lib/scratch.sh")
	// z-nile/go/internal/scratch/scratch.go is the Spotlight stamper, not a sweep list (design-review-002 F8)
	f0618Tables(t, "the preserved cache folders", regexp.MustCompile(`\bplumbing = true|"plumbing"`), "z-nile/tests/lib/scratch.luau")
	f0618Tables(t, "the step variables a spec never sees", regexp.MustCompile(`(?s)STEP_VARS.*"ZN_STAGE_DIR".*"ZN_STAGE_ROOT"|(?s)STEP_VARS.*"ZN_STAGE_ROOT".*"ZN_STAGE_DIR"`), "z-nile/tests/lib/fence.luau", "z-nile/go/internal/fence/fence.go")
	// the Go suites' own scrub: a fixture test a dispatched step starts never inherits the run's stage
	f0618Tables(t, "the variables no Go fixture inherits", regexp.MustCompile(`(?s)var isolated = \[\]string\{[^}]*"ZN_STAGE_DIR"[^}]*\}`), "z-nile/go/internal/gittest/gittest.go")
	f0618Tables(t, "the variables no Go fixture inherits", regexp.MustCompile(`(?s)var isolated = \[\]string\{[^}]*"ZN_STAGE_ROOT"[^}]*\}`), "z-nile/go/internal/gittest/gittest.go")
	f0618Tables(t, "the cache-path allow list", regexp.MustCompile(`"z-nile/lib/ac\.sh"[^\n]*(\n[^\n]*){0,4}\.cache/plumbing/`), "z-nile/tests/lib/cachepaths.luau", "z-nile/go/internal/cachepaths/cachepaths.go")
}
