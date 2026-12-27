package d0799_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type d0799Fixture struct {
	znBin   string
	realGit string
	origin  string
	mainDir string
	wtDir   string
	baseEnv []string
}

func d0799FindRealGit(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("find git: %v", err)
	}
	return p
}

func d0799Run(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run %s %v: %v", name, args, err)
		}
	}
	return code, out.String(), errb.String()
}

func d0799CleanEnv(home, tmpDir, realGit string) []string {
	return []string{
		"PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin",
		"HOME=" + home,
		"TMPDIR=" + tmpDir,
		"GOTELEMETRY=off",
		"GIT_PAGER=cat",
		"MANPAGER=cat",
		"PAGER=cat",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=d0799",
		"GIT_AUTHOR_EMAIL=d0799@example.invalid",
		"GIT_COMMITTER_NAME=d0799",
		"GIT_COMMITTER_EMAIL=d0799@example.invalid",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
	}
}

func newD0799Fixture(t *testing.T) d0799Fixture {
	t.Helper()
	znBin := os.Getenv("D0799_ZN_BIN")
	if znBin == "" {
		t.Fatal("D0799_ZN_BIN is not set")
	}
	realGit := d0799FindRealGit(t)
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	workTmp := filepath.Join(tmp, "tmp")
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	wtDir := filepath.Join(tmp, "wt")
	for _, d := range []string{home, workTmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := d0799CleanEnv(home, workTmp, realGit)

	mustGit := func(dir string, args ...string) {
		t.Helper()
		code, stdout, stderr := d0799Run(t, dir, env, realGit, args...)
		if code != 0 {
			t.Fatalf("git %v in %s failed (code=%d): stdout=%s stderr=%s", args, dir, code, stdout, stderr)
		}
	}

	mustGit(tmp, "init", "--bare", "-q", "-b", "main", origin)
	mustGit(tmp, "init", "-q", "-b", "main", mainDir)
	mustGit(mainDir, "remote", "add", "origin", origin)

	writeFile := func(rel, content string) {
		t.Helper()
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/next", "issue 20 alpha-beta-gamma\nraft 20 delta-echo-foxtrot\n")
	writeFile("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; return 0; }\n")
	writeFile(".gitignore", ".cache/\n.worktree/\n")
	writeFile(".models.toml", `[clis.claude]
xlight = { model = "claude-haiku-4-5" }
light = { model = "claude-sonnet-4-6" }
heavy = { model = "claude-opus-4-6", effort = "high" }
ultra = { model = "claude-opus-4-6", effort = "max" }

[activities.idea]
all = "light"
max_tokens = 100000
[activities.idea-challenge]
all = "light"
max_tokens = 100000
[activities.design]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.design-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.raft]
all = "heavy"
max_tokens = 100000
[activities.raft-review]
all = "heavy"
max_tokens = 100000
[activities.code]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.code-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.final-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.approve]
all = "light"
max_tokens = 100000
`)
	writeFile(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Member One\nslug: member-one\nraft: R0010\ndepends_on: []\nrisk: normal\ncreated: 2026-12-20\nstatus: prepared-a-b-c\n---\n# c0010\n")
	writeFile(".trackers/z-nile/issues/c0010/spend.d/host-00000001.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"+
			"2026-12-21 10:00\tprep\t12\t2\tprep\t500\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai\n")
	writeFile(".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Member Two\nslug: member-two\nraft: R0010\ndepends_on: []\nrisk: normal\ncreated: 2026-12-20\nstatus: prepared-a-b-c\n---\n# c0011\n")
	writeFile(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Sample Raft\nslug: sample-raft\nissues: [c0010, c0011]\nstatus: prepared-a-b-c\n---\n# R0010\n")

	mustGit(mainDir, "add", "-A")
	mustGit(mainDir, "commit", "-qm", "seed d0799 fixture")
	mustGit(mainDir, "push", "-q", "-u", "origin", "main")
	mustGit(mainDir, "worktree", "add", "-q", "-b", "prep-r0010", wtDir, "origin/main")

	return d0799Fixture{
		znBin:   znBin,
		realGit: realGit,
		origin:  origin,
		mainDir: mainDir,
		wtDir:   wtDir,
		baseEnv: env,
	}
}

func TestD0799AC1_ModelRaftReviewFindsMemberPrepWriter(t *testing.T) {
	f := newD0799Fixture(t)
	code, stdout, stderr := d0799Run(t, f.mainDir, f.baseEnv, f.znBin, "model", "raft-review", "--for", "R0010", "--cli", "claude")
	if code != 0 {
		t.Fatalf("zn model raft-review failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "activity=raft-review ") || !strings.Contains(stdout, "same-model=yes") {
		t.Fatalf("expected raft-review line with same-model=yes from member prep spend row; got stdout=%q stderr=%q", stdout, stderr)
	}
	if strings.Contains(stderr, "has no prep spend row with a model") {
		t.Fatalf("unexpected missing prep writer warning: stderr=%q", stderr)
	}
}

func TestD0799AC2_SpendRaftDesignReviewRecordsSameModelNote(t *testing.T) {
	f := newD0799Fixture(t)
	code, stdout, stderr := d0799Run(t, f.wtDir, f.baseEnv, f.znBin, "spend", "R0010", "--phase", "design-review", "--model", "claude-opus-4-6")
	if code != 0 {
		t.Fatalf("zn spend R0010 --phase design-review failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	lcode, treeOut, lerr := d0799Run(t, f.wtDir, f.baseEnv, f.realGit, "ls-tree", "-r", "--name-only", "refs/zn/state/spend")
	if lcode != 0 || strings.TrimSpace(treeOut) == "" {
		t.Fatalf("refs/zn/state/spend missing or empty: code=%d out=%q err=%q", lcode, treeOut, lerr)
	}
	wantNote := "(same-model: reviewed on claude-opus-4-6's model, which wrote the text)"
	foundNote := false
	for _, entry := range strings.Split(strings.TrimSpace(treeOut), "\n") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		scode, body, _ := d0799Run(t, f.wtDir, f.baseEnv, f.realGit, "show", "refs/zn/state/spend:"+entry)
		if scode == 0 && strings.Contains(body, "design-review") && strings.Contains(body, wantNote) {
			foundNote = true
			break
		}
	}
	if !foundNote {
		t.Fatalf("expected refs/zn/state/spend design-review row to carry %q; files=%q", wantNote, treeOut)
	}
}

func parseGoFile(t *testing.T, rel string) *ast.File {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	return file
}

func findFuncDecl(file *ast.File, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

func hasSelector(node ast.Node, pkg, sel string) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found {
			return false
		}
		se, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := se.X.(*ast.Ident)
		if ok && id.Name == pkg && se.Sel.Name == sel {
			found = true
			return false
		}
		return true
	})
	return found
}

func TestD0799AC3_SingleCanonicalSpendWritersReader(t *testing.T) {
	goDir := os.Getenv("D0799_GO_DIR")
	if goDir == "" {
		t.Fatal("D0799_GO_DIR is not set")
	}
	recFile := parseGoFile(t, filepath.Join(goDir, "internal", "cmd", "deliveryutil", "recording.go"))
	reviewNote := findFuncDecl(recFile, "ReviewNoteFor")
	if reviewNote == nil {
		t.Fatal("deliveryutil.ReviewNoteFor not found")
	}
	if !hasSelector(reviewNote.Body, "spendutil", "ReviewRecNoteFor") && !hasSelector(reviewNote.Body, "spendutil", "SpendWriters") {
		t.Fatal("deliveryutil.ReviewNoteFor must delegate to spendutil.ReviewRecNoteFor or spendutil.SpendWriters")
	}
	if hasSelector(reviewNote.Body, "spendutil", "RowsForItem") || hasSelector(reviewNote.Body, "tracker", "Members") {
		t.Fatal("deliveryutil.ReviewNoteFor must not duplicate member spend-row iteration")
	}

	modelFile := parseGoFile(t, filepath.Join(goDir, "internal", "cmd", "model", "model.go"))
	authorsOf := findFuncDecl(modelFile, "authorsOf")
	if authorsOf == nil {
		t.Fatal("model.authorsOf not found")
	}
	if !hasSelector(authorsOf.Body, "spendutil", "SpendWriters") || !hasSelector(authorsOf.Body, "spendutil", "WriterPhase") {
		t.Fatal("model.authorsOf must delegate to spendutil.SpendWriters and spendutil.WriterPhase")
	}
	if hasSelector(authorsOf.Body, "spendutil", "RowsForItem") || hasSelector(authorsOf.Body, "tracker", "Members") {
		t.Fatal("model.authorsOf must not duplicate member spend-row iteration")
	}
	for _, decl := range modelFile.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range vs.Names {
				if name.Name == "writerPhase" {
					t.Fatal("model/model.go must not redeclare writerPhase; use spendutil.WriterPhase")
				}
			}
		}
	}
}
