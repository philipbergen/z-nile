package f0339_acceptance_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func repoRootAC3(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		if _, err := os.Stat(filepath.Join(root, "z-nile", "go", "go.mod")); err == nil {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate repo root from %s", wd)
	return ""
}

func readRepoFileAC3(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func assertContainsAllAC3(t *testing.T, label, text string, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s missing required text %q", label, n)
		}
	}
}

func TestAC3_TemplateUsageDocsAndWatchCoverage(t *testing.T) {
	root := repoRootAC3(t)
	goRoot := filepath.Join(root, "z-nile", "go")

	// 1. Template exists and has the expected shape with zn-fill placeholders
	tmplPath := filepath.Join(root, "z-nile", "templates", "explainer.html")
	tmplBytes, err := os.ReadFile(tmplPath)
	if err != nil {
		t.Fatalf("missing template z-nile/templates/explainer.html: %v", err)
	}
	tmpl := string(tmplBytes)
	assertContainsAllAC3(t, "z-nile/templates/explainer.html", tmpl,
		`<meta name="zn-contract" content="0000000000000000000000000000000000000000000000000000000000000000">`,
		`id="idea"`,
		`id="before"`,
		`id="changes"`,
		`id="after"`,
		`id="choices"`,
		`class="choice"`,
		`class="pros"`,
		`class="cons"`,
		`zn-fill`,
		`<svg`,
	)

	// Build native Go zn and verify:
	// (a) template's ONLY problems against a real contract hash are zn-contract and class="zn-fill"
	// (b) ./zn --help lists explain beside approve
	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "zn")
	buildCmd := exec.Command("go", "build", "-buildvcs=false", "-o", znBin, "./cmd/zn")
	buildCmd.Dir = goRoot
	buildCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if bOut, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\n%s", err, string(bOut))
	}

	// Verify template via ./zn explain in an isolated fixture repository
	fxDir := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(fxDir, ".trackers", "z-nile", "issues", "c0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fxDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fxDir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	docText := "---\nid: c0001\ntype: chore\ntitle: Template check\nslug: template-check\nraft:\ndepends_on: []\ndesign: ready\ncreated: 2026-12-09\nstatus: prepared-amber-brisk-otter\n---\n\n# c0001: Template check\n\n## Problem\n- Test.\n\n## Solution\n- Test.\n\n## Design\n- Test.\n\n### Touched modules\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n"
	if err := os.WriteFile(filepath.Join(fxDir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), []byte(docText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fxDir, ".trackers", "z-nile", "issues", "c0001", "check.sh"), []byte("#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fxDir, ".trackers", "z-nile", "issues", "c0001", "explainer.html"), tmplBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	gitInit := exec.Command("git", "init", "-q", "-b", "main")
	gitInit.Dir = fxDir
	gitInitEnv := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "GIT_TERMINAL_PROMPT=0"}
	if realGit := os.Getenv("ZN_REAL_GIT"); realGit != "" {
		gitInitEnv = append(gitInitEnv, "ZN_REAL_GIT="+realGit)
	}
	gitInit.Env = gitInitEnv
	if out, err := gitInit.CombinedOutput(); err != nil {
		t.Fatalf("git init failed (%v): %s", err, string(out))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	expCmd := exec.CommandContext(ctx, znBin, "explain", "c0001")
	expCmd.Dir = fxDir
	expCmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + tmp,
		"GIT_TERMINAL_PROMPT=0",
		"ZN_LIVE=off",
	}
	var expStdout, expStderr bytes.Buffer
	expCmd.Stdout = &expStdout
	expCmd.Stderr = &expStderr
	err = expCmd.Run()
	if err == nil {
		t.Fatalf("expected ./zn explain c0001 on unfilled template to fail, got exit 0:\n%s", expStdout.String())
	}
	var problemLines []string
	for _, line := range strings.Split(expStdout.String(), "\n") {
		if strings.HasPrefix(line, "- ") {
			problemLines = append(problemLines, line)
		}
	}
	if len(problemLines) != 2 {
		t.Fatalf("template must have exactly 2 problems (zn-contract + zn-fill), got %d:\nstdout:\n%s\nstderr:\n%s",
			len(problemLines), expStdout.String(), expStderr.String())
	}
	joinedProbs := strings.Join(problemLines, "\n")
	if !strings.Contains(joinedProbs, "explains contract 000000000000") || !strings.Contains(joinedProbs, `class="zn-fill"`) {
		t.Fatalf("unexpected template problems:\n%s", joinedProbs)
	}

	// Verify ./zn --help lists explain beside approve
	helpCmd := exec.CommandContext(ctx, znBin, "--help")
	helpCmd.Dir = fxDir
	helpCmd.Env = expCmd.Env
	var helpStdout, helpStderr bytes.Buffer
	helpCmd.Stdout = &helpStdout
	helpCmd.Stderr = &helpStderr
	if err := helpCmd.Run(); err != nil {
		t.Fatalf("zn --help failed (%v): stderr=%s", err, helpStderr.String())
	}
	helpOut := helpStdout.String()
	assertContainsAllAC3(t, "zn --help", helpOut,
		"explain <issue-id>",
		"explainer page",
	)

	// 2. Skills and README text checks (while preserving existing c0369/c0467 pinned strings)
	assertAnyAC3 := func(label, text string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if strings.Contains(text, w) {
				return
			}
		}
		t.Errorf("%s missing any of %q", label, wants)
	}

	zDesign := readRepoFileAC3(t, root, "z-nile/skills/z-design/SKILL.md")
	assertContainsAllAC3(t, "z-nile/skills/z-design/SKILL.md", zDesign,
		"z-nile/templates/explainer.html",
		"zn-fill",
		"in a terminal of their own, from anywhere in the checkout: it finds this worktree, records the approval and pushes the branch",
	)
	assertAnyAC3("z-nile/skills/z-design/SKILL.md", zDesign, "./zn explain <id>", "zn explain <id>")
	assertAnyAC3("z-nile/skills/z-design/SKILL.md", zDesign,
		"When the open list is empty or ruled, set `design: ready` on the issue, **then run `./zn status <id> prepared`**",
		"When the open list is empty or ruled, set `design: ready` on the issue, **then run `zn status <id> prepared`**",
	)

	zzRules := readRepoFileAC3(t, root, "z-nile/skills/zz-rules/SKILL.md")
	assertContainsAllAC3(t, "z-nile/skills/zz-rules/SKILL.md", zzRules,
		"<ID>/explainer.html",
		"explainer.html",
		"open`/`xdg-open",
		"origin/main",
	)
	assertAnyAC3("z-nile/skills/zz-rules/SKILL.md", zzRules, "| explain | `./zn explain <issue-id>` |", "| explain | `zn explain <issue-id>` |")
	assertAnyAC3("z-nile/skills/zz-rules/SKILL.md", zzRules,
		"| approve | `./zn approve <issue-id> [--check\\|--publish]` | one command, with a terminal on stdin, and not while `ZN_DISPATCH` is set.",
		"| approve | `zn approve <issue-id> [--check\\|--publish]` | one command, with a terminal on stdin, and not while `ZN_DISPATCH` is set.",
	)

	zzReview := readRepoFileAC3(t, root, "z-nile/skills/zz-review/SKILL.md")
	assertContainsAllAC3(t, "z-nile/skills/zz-review/SKILL.md", zzReview,
		"13. **The explainer page**",
		"explainer.html",
	)

	zzExecute := readRepoFileAC3(t, root, "z-nile/skills/zz-execute/SKILL.md")
	assertContainsAllAC3(t, "z-nile/skills/zz-execute/SKILL.md", zzExecute,
		"explainer.html",
	)
	assertAnyAC3("z-nile/skills/zz-execute/SKILL.md", zzExecute, "./zn explain <id>", "zn explain <id>")
	assertAnyAC3("z-nile/skills/zz-execute/SKILL.md", zzExecute,
		"The human runs `./zn approve <id>` again when the contract changed, then `./zn done`.",
		"The human runs `zn approve <id>` again when the contract changed, then `zn done`.",
	)
	assertAnyAC3("z-nile/skills/zz-execute/SKILL.md", zzExecute,
		"runs `./zn approve <id>` for each member, from anywhere in the checkout (it records in the raft's worktree, on its top layer, and pushes that layer)",
		"runs `zn approve <id>` for each member, from anywhere in the checkout (it records in the raft's worktree, on its top layer, and pushes that layer)",
	)

	zReady := readRepoFileAC3(t, root, "z-nile/skills/z-ready/SKILL.md")
	assertContainsAllAC3(t, "z-nile/skills/z-ready/SKILL.md", zReady,
		"explainer.html",
		"run by the human in a terminal, from anywhere in the checkout",
	)
	assertAnyAC3("z-nile/skills/z-ready/SKILL.md", zReady, "./zn explain <id>", "zn explain <id>")

	znReadme := readRepoFileAC3(t, root, "z-nile/README.md")
	assertContainsAllAC3(t, "z-nile/README.md", znReadme,
		"A person approves a design with `./zn approve <id>`",
		"explainer.html",
		"y/n",
	)

	// 3. No-approval refusal text in Go names the explainer page while keeping existing wording
	foundRefusal := false
	err = filepath.WalkDir(filepath.Join(goRoot, "internal"), func(p string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return werr
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if strings.Contains(string(raw), "approving first needs the issue's explainer page") {
			foundRefusal = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal: %v", err)
	}
	if !foundRefusal {
		t.Errorf("no Go file under z-nile/go/internal/ appends %q to the no-approval refusal", "approving first needs the issue's explainer page")
	}

	// 4. TestLiveSpecsWatchEveryGoSource passes
	watchCmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-run", "^TestLiveSpecsWatchEveryGoSource$", "./cmd/znlive")
	watchCmd.Dir = goRoot
	if wOut, err := watchCmd.CombinedOutput(); err != nil {
		t.Fatalf("TestLiveSpecsWatchEveryGoSource failed (%v):\n%s", err, string(wOut))
	}
}
