package ideawork_acceptance_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("cannot locate repo root from %s", wd)
		}
		dir = parent
	}
}

func TestAC1_IdeaWorkPureRulesAndGoHygiene(t *testing.T) {
	root := repoRoot(t)
	goDir := filepath.Join(root, "z-nile", "go")

	// 1. stdlib-only go.mod (zero require directives).
	goMod, err := os.ReadFile(filepath.Join(goDir, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("go.mod must remain stdlib-only; found: %s", line)
		}
	}

	// 2. internal/ideawork/ideawork.go exists, is pure (zero os/os/exec/internal/cmd imports), and documents exports.
	ideaworkPath := filepath.Join(goDir, "internal", "ideawork", "ideawork.go")
	iwBytes, err := os.ReadFile(ideaworkPath)
	if err != nil {
		t.Fatalf("missing pure Go package file %s: %v", ideaworkPath, err)
	}
	fset := token.NewFileSet()
	iwAST, err := parser.ParseFile(fset, ideaworkPath, iwBytes, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse %s: %v", ideaworkPath, err)
	}
	for _, imp := range iwAST.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if p == "os" || p == "os/exec" || strings.Contains(p, "internal/cmd") {
			t.Fatalf("internal/ideawork must stay pure; forbidden import %q", p)
		}
	}
	for _, decl := range iwAST.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.IsExported() && d.Doc == nil {
				t.Fatalf("exported func %s missing one-line doc comment", d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.IsExported() && d.Doc == nil && ts.Doc == nil {
					t.Fatalf("exported type %s missing one-line doc comment", ts.Name.Name)
				}
			}
		}
	}

	// 3. Zero forbidden runtime references (.luau, lunepin, perl) in new Go source files.
	newGoFiles := []string{
		filepath.Join(goDir, "internal", "ideawork", "ideawork.go"),
		filepath.Join(goDir, "internal", "cmd", "idea", "owner.go"),
	}
	for _, fp := range newGoFiles {
		b, rerr := os.ReadFile(fp)
		if rerr != nil {
			t.Fatalf("missing new Go file %s: %v", fp, rerr)
		}
		txt := string(b)
		for _, bad := range []string{".luau", "lunepin", "perl"} {
			if strings.Contains(txt, bad) {
				t.Fatalf("%s must not reference %q", fp, bad)
			}
		}
	}

	// 4. Core contract symbols wired across touched packages.
	mustContain := map[string][]string{
		filepath.Join(goDir, "internal", "ideawork", "ideawork.go"): {
			"ClassifyIdeaState", "IsCaptured", "BasisDigest", "ReviewBasis",
			"SanitizeMarkdownLines", "ScopeChanged", "ApplyIdeaEdit",
			"ApplyIdeaChallenge", "ValidatePublishIdeaDoc", "PreserveScopeDecisions",
		},
		filepath.Join(goDir, "internal", "publish", "guard.go"):         {"ValidateIdeaDoc"},
		filepath.Join(goDir, "internal", "web", "web.go"):               {"/api/ideas/edit", "/api/ideas/challenge"},
		filepath.Join(goDir, "internal", "web", "actions.go"):           {"EditIdea", "ChallengeIdea", "Tributary"},
		filepath.Join(goDir, "internal", "web", "units.go"):             {"idea_stage"},
		filepath.Join(goDir, "internal", "trackerindex", "itemview.go"): {"doc_hash", "idea_stage", "captured"},
		filepath.Join(goDir, "internal", "trackerindex", "webviews.go"): {"idea_stage"},
		filepath.Join(goDir, "internal", "cmd", "idea", "cmd.go"):       {"--mature"},
		filepath.Join(goDir, "internal", "cmd", "land", "scope.go"):     {"IsQueuedIdea", "HasFreshHeadIdeaReview"},
		filepath.Join(goDir, "internal", "cmd", "trace", "trace.go"):    {"Scope decision ("},
		filepath.Join(goDir, "internal", "cmd", "work", "work.go"):      {"IdeaState"},
	}
	for fp, tokens := range mustContain {
		b, rerr := os.ReadFile(fp)
		if rerr != nil {
			t.Fatalf("read %s: %v", fp, rerr)
		}
		txt := string(b)
		for _, tok := range tokens {
			if !strings.Contains(txt, tok) {
				t.Fatalf("%s missing required contract token %q", fp, tok)
			}
		}
	}

	// 5. internal/ideawork must not be polluted with OpenLinesMature closing disputed:.
	if strings.Contains(string(iwBytes), "OpenLinesMature") {
		t.Fatalf("internal/ideawork must not define OpenLinesMature (2026-12-09 Scope decision keeps OpenLines pausing on disputed:)")
	}

	// 6. gofmt, go vet, and unit suites across touched Go packages.
	pkgs := []string{
		"./internal/ideawork",
		"./internal/publish",
		"./internal/boundcmd",
		"./internal/web",
		"./internal/livecmd",
		"./internal/trackerindex",
		"./internal/cmd/newcmd",
		"./internal/cmd/idea",
		"./internal/cmd/land",
		"./internal/cmd/trace",
		"./internal/cmd/work",
		"./internal/cmd/livefacts",
		"./internal/cmd/board",
	}
	fmtCmd := exec.Command("gofmt", "-l",
		"internal/ideawork",
		"internal/publish/guard.go",
		"internal/web",
		"internal/livecmd",
		"internal/trackerindex",
		"internal/cmd/idea",
		"internal/cmd/land",
		"internal/cmd/newcmd",
		"internal/cmd/trace",
		"internal/cmd/work",
	)
	fmtCmd.Dir = goDir
	if out, err := fmtCmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "" {
		t.Fatalf("gofmt -l failed (%v): %s", err, string(out))
	}
	vetCmd := exec.Command("go", append([]string{"vet"}, pkgs...)...)
	vetCmd.Dir = goDir
	if out, err := vetCmd.CombinedOutput(); err != nil {
		t.Fatalf("go vet failed (%v): %s", err, string(out))
	}
	testCmd := exec.Command("go", append([]string{"test", "-count=1"}, pkgs...)...)
	testCmd.Dir = goDir
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("go test failed (%v):\n%s", err, string(out))
	}
}
