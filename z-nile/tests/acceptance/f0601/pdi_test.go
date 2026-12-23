package f0601_acceptance_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func znRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	out, err := exec.Command(gitBin(), "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func stripWrapperBin(pathEnv string) string {
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		slash := filepath.ToSlash(filepath.Clean(dir))
		if dir != "" && !strings.HasSuffix(slash, "/z-nile/bin") && slash != "z-nile/bin" {
			out = append(out, dir)
		}
	}
	if len(out) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func cleanBaseEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "ZN_") || strings.HasPrefix(k, "PICKMAN_") || strings.HasPrefix(k, "GIT_") {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+stripWrapperBin(v))
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_LIVE=off",
	)
	return out
}

func znBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		root := os.Getenv("ZN_ROOT")
		if root == "" {
			out, err := exec.Command(gitBin(), "rev-parse", "--show-toplevel").Output()
			if err != nil {
				buildErr = fmt.Errorf("cannot locate ZN_ROOT: %w", err)
				return
			}
			root = strings.TrimSpace(string(out))
		}
		dir := os.Getenv("TMPDIR")
		if dir == "" {
			dir = filepath.Join(root, "z-nile", ".cache")
		}
		bin := filepath.Join(dir, "f0601-zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		cmd.Env = append(cleanBaseEnv(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn failed: %v\n%s", err, string(out))
			return
		}
		builtBin = bin
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtBin
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitBin(), args...)
	cmd.Dir = dir
	cmd.Env = cleanBaseEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, base, rel, body string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func readFile(t *testing.T, base, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func runZN(t *testing.T, bin, cwd string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	env := append(cleanBaseEnv(), "PICKMAN_PUBLISH=0")
	env = append(env, extraEnv...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run zn %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

type fixture struct {
	origin string
	main   string
	wt     string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := znRoot(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	wtDir := filepath.Join(tmp, "wt")

	gitRun(t, tmp, "init", "--bare", "-b", "main", origin)
	gitRun(t, tmp, "init", "-b", "main", mainDir)
	gitRun(t, mainDir, "remote", "add", "origin", origin)

	writeFile(t, mainDir, "z-nile/projects.toml", strings.Join([]string{
		"[[project]]",
		`name = "z-nile"`,
		`root = ".trackers/z-nile"`,
		"",
		"[[project]]",
		`name = "pickman"`,
		`root = ".trackers/pickman"`,
		"",
	}, "\n"))
	writeFile(t, mainDir, ".trackers/next", "issue 10 alpha\nraft 10 beta\n")
	writeFile(t, mainDir, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"pipeline\"\npurpose = \"test\"\n")
	writeFile(t, mainDir, ".trackers/pickman/tributaries.toml", "[[tributary]]\nname = \"core\"\npurpose = \"test\"\n")
	writeFile(t, mainDir, ".trackers/z-nile/issues/c0001/c0001.md", "---\nid: c0001\ntype: chore\ntitle: Seed\nslug: seed\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-seed-one-two\n---\n\n# c0001: Seed\n\n## Problem\n- Seed issue.\n")

	for _, rel := range []string{
		"z-nile/templates/issue/doc.md",
		"z-nile/templates/issue/check.sh",
	} {
		writeFile(t, mainDir, rel, readFile(t, root, rel))
	}
	writeFile(t, mainDir, "README.md", "fixture\n")

	gitRun(t, mainDir, "add", "-A")
	gitRun(t, mainDir, "commit", "-m", "fixture seed")
	gitRun(t, mainDir, "push", "-u", "origin", "main")
	gitRun(t, mainDir, "worktree", "add", "-b", "pdi-test", wtDir, "origin/main")

	return fixture{origin: origin, main: mainDir, wt: wtDir}
}

func validReport(id string) string {
	return fmt.Sprintf(`# Report: %s

## Scope
Read-only investigation for %s. No repository code, configuration, or existing issue modified; only this PDI folder is written.

## Findings
### Measurements
Baseline scan took 12 ms.

### Code inspection
Checked z-nile/go/cmd/zn/commands.go.

### Logs
none — no error logs emitted.

### Web research & prior art
Reviewed RFC-style lightweight investigation docs.

## Recommendation
promote — concrete reproducible evidence warrants a z-idea issue.
`, id, id)
}

func frontVal(doc, key string) string {
	if !strings.HasPrefix(doc, "---\n") {
		return ""
	}
	rest := doc[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		if val, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimSpace(val)
		}
	}
	return ""
}

func TestAC1_RegistrationHelpAndSkill(t *testing.T) {
	root := znRoot(t)
	cmdsRaw := readFile(t, root, "z-nile/go/cmd/zn/commands.go")
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(cmdsRaw)
	if m == nil {
		t.Fatal("nativeGoCommands not found in z-nile/go/cmd/zn/commands.go")
	}
	var names []string
	seen := make(map[string]bool)
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		if seen[q[1]] {
			t.Fatalf("duplicate command %q in nativeGoCommands", q[1])
		}
		seen[q[1]] = true
		names = append(names, q[1])
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("nativeGoCommands is not sorted: %v", names)
	}
	if !seen["pdi"] {
		t.Fatalf("nativeGoCommands does not register \"pdi\"")
	}

	bin := znBinary(t)
	code, stdout, stderr := runZN(t, bin, root, nil, "pdi", "--help")
	if code != 0 {
		t.Fatalf("pdi --help exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, sub := range []string{"new", "list", "show", "report", "check", "promote", "close"} {
		if !strings.Contains(stdout, sub) {
			t.Errorf("pdi --help missing subcommand %q:\n%s", sub, stdout)
		}
	}

	skillPath := "z-nile/skills/z-pdi/SKILL.md"
	skill := readFile(t, root, skillPath)
	if !strings.Contains(skill, "name: z-pdi") {
		t.Errorf("%s missing frontmatter name: z-pdi", skillPath)
	}
	if strings.Contains(skill, "\n## Headless") {
		t.Errorf("%s must not contain a ## Headless heading (c0457)", skillPath)
	}
	wantLessons := "Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it."
	if !strings.Contains(skill, wantLessons) {
		t.Errorf("%s missing canonical ## Lessons pointer", skillPath)
	}

	code, stdout, stderr = runZN(t, bin, root, nil, "skills", "--check")
	if code != 0 {
		t.Fatalf("zn skills --check exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

func TestAC2_CreateListShowAndGuards(t *testing.T) {
	bin := znBinary(t)
	f := newFixture(t)
	nextBefore := readFile(t, f.wt, ".trackers/next")

	// Mutating call in main checkout with origin must be refused.
	if code, _, stderr := runZN(t, bin, f.main, nil, "pdi", "new", "blocked-main", "--project", "z-nile", "--hunch", "nope"); code == 0 {
		t.Fatalf("expected pdi new in main checkout to fail, stderr=%q", stderr)
	}

	// Invalid slug and unknown project refused.
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "new", "Bad_Slug", "--project", "z-nile", "--hunch", "x"); code == 0 {
		t.Fatal("expected invalid slug to fail")
	}
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "new", "ok-slug", "--project", "nonexistent", "--hunch", "x"); code == 0 {
		t.Fatal("expected unknown project to fail")
	}

	// First PDI in z-nile -> P0001.
	code, out1, err1 := runZN(t, bin, f.wt, nil, "pdi", "new", "slow-board", "--project", "z-nile", "--hunch", "Board feels slow on large trackers")
	if code != 0 {
		t.Fatalf("pdi new slow-board exit %d: out=%q err=%q", code, out1, err1)
	}
	rel1 := strings.TrimSpace(out1)
	if !strings.Contains(rel1, ".trackers/z-nile/pdis/P0001/P0001.md") {
		t.Fatalf("unexpected P0001 path: %q", rel1)
	}
	doc1 := readFile(t, f.wt, rel1)
	if frontVal(doc1, "id") != "P0001" || frontVal(doc1, "status") != "open" || frontVal(doc1, "project") != "z-nile" {
		t.Fatalf("unexpected P0001 frontmatter:\n%s", doc1)
	}
	if !strings.Contains(doc1, "Board feels slow on large trackers") {
		t.Fatalf("P0001 doc missing hunch:\n%s", doc1)
	}

	// Second PDI in pickman -> P0002 (unique across all roots).
	code, out2, err2 := runZN(t, bin, f.wt, nil, "pdi", "new", "ghost-turn", "--project", "pickman", "--hunch", "Ghost occasionally reverses at portal")
	if code != 0 {
		t.Fatalf("pdi new ghost-turn exit %d: out=%q err=%q", code, out2, err2)
	}
	rel2 := strings.TrimSpace(out2)
	if !strings.Contains(rel2, ".trackers/pickman/pdis/P0002/P0002.md") {
		t.Fatalf("unexpected P0002 path: %q", rel2)
	}

	// .trackers/next must stay unchanged.
	if got := readFile(t, f.wt, ".trackers/next"); got != nextBefore {
		t.Fatalf(".trackers/next changed: got %q want %q", got, nextBefore)
	}

	// Read-only list and show work in main checkout as well as worktree.
	code, listOut, listErr := runZN(t, bin, f.wt, nil, "pdi", "list")
	if code != 0 || !strings.Contains(listOut, "P0001") || !strings.Contains(listOut, "P0002") {
		t.Fatalf("pdi list exit %d out=%q err=%q", code, listOut, listErr)
	}
	code, showOut, showErr := runZN(t, bin, f.wt, nil, "pdi", "show", "P0001")
	if code != 0 || !strings.Contains(showOut, "P0001") || !strings.Contains(showOut, "Board feels slow") {
		t.Fatalf("pdi show P0001 exit %d out=%q err=%q", code, showOut, showErr)
	}
	if code, _, errMain := runZN(t, bin, f.main, nil, "pdi", "list"); code != 0 {
		t.Fatalf("pdi list in main checkout failed (exit %d): %s", code, errMain)
	}
}

func TestAC3_ReportTemplateAndValidation(t *testing.T) {
	bin := znBinary(t)
	f := newFixture(t)

	code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "new", "cache-miss", "--project", "z-nile", "--hunch", "Cache misses spike")
	if code != 0 {
		t.Fatalf("pdi new exit %d: %s", code, errOut)
	}

	// Scaffold template.
	code, _, errOut = runZN(t, bin, f.wt, nil, "pdi", "report", "P0001", "--template")
	if code != 0 {
		t.Fatalf("pdi report --template exit %d: %s", code, errOut)
	}
	reportPath := ".trackers/z-nile/pdis/P0001/report.md"
	tmpl := readFile(t, f.wt, reportPath)
	for _, heading := range []string{"## Scope", "## Findings", "### Measurements", "### Code inspection", "### Logs", "### Web research & prior art", "## Recommendation"} {
		if !strings.Contains(tmpl, heading) {
			t.Errorf("report template missing %q:\n%s", heading, tmpl)
		}
	}

	// Second --template must refuse overwrite.
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "report", "P0001", "--template"); code == 0 {
		t.Fatal("expected second --template to refuse overwriting existing report.md")
	}

	// Incomplete report file must be rejected.
	badFile := filepath.Join(t.TempDir(), "bad.md")
	if err := os.WriteFile(badFile, []byte("# Report: P0001\n\n## Findings\n### Measurements\n10ms\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "report", "P0001", "--file", badFile); code == 0 {
		t.Fatal("expected incomplete report to be rejected")
	}

	// Complete report transitions open -> reported.
	goodFile := filepath.Join(t.TempDir(), "good.md")
	if err := os.WriteFile(goodFile, []byte(validReport("P0001")), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut = runZN(t, bin, f.wt, nil, "pdi", "report", "P0001", "--file", goodFile); code != 0 {
		t.Fatalf("pdi report --file good exit %d: %s", code, errOut)
	}
	doc := readFile(t, f.wt, ".trackers/z-nile/pdis/P0001/P0001.md")
	if got := frontVal(doc, "status"); got != "reported" {
		t.Fatalf("expected status=reported, got %q", got)
	}

	// Closing makes report terminal; updating report after close must fail.
	if code, _, errOut = runZN(t, bin, f.wt, nil, "pdi", "close", "P0001", "--reason", "not needed"); code != 0 {
		t.Fatalf("pdi close exit %d: %s", code, errOut)
	}
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "report", "P0001", "--file", goodFile); code == 0 {
		t.Fatal("expected report update on closed PDI to fail")
	}
}

func TestAC4_CheckWriteIsolationAndSchema(t *testing.T) {
	bin := znBinary(t)
	f := newFixture(t)

	if code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "new", "iso-check", "--project", "z-nile", "--hunch", "Check isolation"); code != 0 {
		t.Fatalf("pdi new exit %d: %s", code, errOut)
	}
	writeFile(t, f.wt, ".trackers/z-nile/pdis/P0001/report.md", validReport("P0001"))
	if code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "report", "P0001"); code != 0 {
		t.Fatalf("pdi report exit %d: %s", code, errOut)
	}
	gitRun(t, f.wt, "add", ".trackers/z-nile/pdis/P0001")
	gitRun(t, f.wt, "commit", "-m", "pdi: P0001 iso-check")

	// Clean PDI-only branch must pass check.
	if code, stdout, stderr := runZN(t, bin, f.wt, nil, "pdi", "check", "P0001", "--base", "origin/main"); code != 0 {
		t.Fatalf("pdi check clean branch exit %d: out=%q err=%q", code, stdout, stderr)
	}

	// Touching a file outside P0001's folder must fail naming that path.
	writeFile(t, f.wt, "README.md", "dirty edit\n")
	code, stdout, stderr := runZN(t, bin, f.wt, nil, "pdi", "check", "P0001", "--base", "origin/main")
	if code == 0 || !strings.Contains(stdout+stderr, "README.md") {
		t.Fatalf("expected pdi check to reject README.md, exit=%d out=%q err=%q", code, stdout, stderr)
	}
	gitRun(t, f.wt, "checkout", "--", "README.md")

	// Corrupted status in frontmatter must fail check.
	pdiDoc := ".trackers/z-nile/pdis/P0001/P0001.md"
	origDoc := readFile(t, f.wt, pdiDoc)
	writeFile(t, f.wt, pdiDoc, strings.Replace(origDoc, "status: reported", "status: bogus", 1))
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "check", "P0001", "--base", "origin/main"); code == 0 {
		t.Fatal("expected pdi check to reject invalid status")
	}
}

func TestAC5_PromoteLinksReportAndRejectsInvalidStates(t *testing.T) {
	bin := znBinary(t)
	f := newFixture(t)

	if code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "new", "prom-case", "--project", "z-nile", "--hunch", "Promote hunch"); code != 0 {
		t.Fatalf("pdi new exit %d: %s", code, errOut)
	}

	// Cannot promote while still open (no validated report).
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "promote", "P0001", "--type", "f"); code == 0 {
		t.Fatal("expected promoting open PDI without report to fail")
	}

	writeFile(t, f.wt, ".trackers/z-nile/pdis/P0001/report.md", validReport("P0001"))
	if code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "report", "P0001"); code != 0 {
		t.Fatalf("pdi report exit %d: %s", code, errOut)
	}

	// Promote creates a new issue referencing P0001 and its report.md.
	code, stdout, stderr := runZN(t, bin, f.wt, nil, "pdi", "promote", "P0001", "--type", "f", "--slug", "prom-feature")
	if code != 0 {
		t.Fatalf("pdi promote exit %d: out=%q err=%q", code, stdout, stderr)
	}
	idRe := regexp.MustCompile(`f[0-9]{4}`)
	newID := idRe.FindString(stdout)
	if newID == "" {
		t.Fatalf("pdi promote output did not name new issue id:\n%s", stdout)
	}
	issueDoc := readFile(t, f.wt, fmt.Sprintf(".trackers/z-nile/issues/%s/%s.md", newID, newID))
	if !strings.Contains(issueDoc, "P0001") || !strings.Contains(issueDoc, ".trackers/z-nile/pdis/P0001/report.md") {
		t.Fatalf("promoted issue %s does not link P0001 and report.md:\n%s", newID, issueDoc)
	}
	pdiDoc := readFile(t, f.wt, ".trackers/z-nile/pdis/P0001/P0001.md")
	if frontVal(pdiDoc, "status") != "promoted" || frontVal(pdiDoc, "promoted_issue") != newID {
		t.Fatalf("unexpected promoted PDI frontmatter:\n%s", pdiDoc)
	}

	// Second promote must fail (terminal state).
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "promote", "P0001", "--type", "f"); code == 0 {
		t.Fatal("expected promoting already-promoted PDI to fail")
	}
}

func TestAC6_CloseOutsideBacklogAndGoPurity(t *testing.T) {
	bin := znBinary(t)
	f := newFixture(t)

	if code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "new", "drop-case", "--project", "z-nile", "--hunch", "Drop this hunch"); code != 0 {
		t.Fatalf("pdi new exit %d: %s", code, errOut)
	}
	// Empty and multi-line reasons rejected.
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "close", "P0001", "--reason", "   "); code == 0 {
		t.Fatal("expected blank close reason to fail")
	}
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "close", "P0001", "--reason", "line1\nline2"); code == 0 {
		t.Fatal("expected multi-line close reason to fail")
	}

	if code, _, errOut := runZN(t, bin, f.wt, nil, "pdi", "close", "P0001", "--reason", "out of scope after inspection"); code != 0 {
		t.Fatalf("pdi close exit %d: %s", code, errOut)
	}
	doc := readFile(t, f.wt, ".trackers/z-nile/pdis/P0001/P0001.md")
	if frontVal(doc, "status") != "closed" || frontVal(doc, "close_reason") != "out of scope after inspection" {
		t.Fatalf("unexpected closed PDI frontmatter:\n%s", doc)
	}
	// Second close fails.
	if code, _, _ := runZN(t, bin, f.wt, nil, "pdi", "close", "P0001", "--reason", "again"); code == 0 {
		t.Fatal("expected closing already-closed PDI to fail")
	}

	// Backlog list and audit ignore PDIs completely.
	code, listOut, listErr := runZN(t, bin, f.wt, nil, "list")
	if code != 0 || strings.Contains(listOut, "P0001") {
		t.Fatalf("zn list must exclude PDI P0001: exit=%d out=%q err=%q", code, listOut, listErr)
	}
	code, auditOut, auditErr := runZN(t, bin, f.wt, nil, "audit")
	if code != 0 {
		t.Fatalf("zn audit failed with PDI present: exit=%d out=%q err=%q", code, auditOut, auditErr)
	}

	// Pure core package check: no os, os/exec, io/fs, net, syscall imports; gofmt and go vet clean.
	goDir := filepath.Join(znRoot(t), "z-nile", "go")
	impCmd := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", "./internal/pdi")
	impCmd.Dir = goDir
	impCmd.Env = append(cleanBaseEnv(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	impOut, err := impCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list ./internal/pdi failed: %v\n%s", err, string(impOut))
	}
	for _, imp := range strings.Split(strings.TrimSpace(string(impOut)), "\n") {
		switch imp {
		case "os", "os/exec", "io/fs", "net", "syscall":
			t.Errorf("internal/pdi must be pure; found forbidden import %q", imp)
		}
	}
	fmtCmd := exec.Command("gofmt", "-l", "internal/pdi", "internal/cmd/pdi")
	fmtCmd.Dir = goDir
	fmtOut, err := fmtCmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(fmtOut)) != "" {
		t.Fatalf("gofmt -l failed: err=%v out=%s", err, string(fmtOut))
	}
	vetCmd := exec.Command("go", "vet", "./internal/pdi", "./internal/cmd/pdi")
	vetCmd.Dir = goDir
	if vetOut, err := vetCmd.CombinedOutput(); err != nil {
		t.Fatalf("go vet failed: %v\n%s", err, string(vetOut))
	}
}
