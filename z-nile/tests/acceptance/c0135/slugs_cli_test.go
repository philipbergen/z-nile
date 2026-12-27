package c0135_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func znRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "zn")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("cannot find repository root (set ZN_ROOT)")
		}
		dir = parent
	}
}

func cleanPATH(raw string) string {
	var parts []string
	for _, p := range filepath.SplitList(raw) {
		if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") || filepath.ToSlash(p) == "z-nile/bin" {
			continue
		}
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func realGitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func znBin(t *testing.T, root string) string {
	t.Helper()
	if b := os.Getenv("ZN_BIN"); b != "" {
		return b
	}
	if b := os.Getenv("ZN_GO_BIN"); b != "" {
		return b
	}
	cand := filepath.Join(root, ".cache/bin/zn")
	if info, err := os.Stat(cand); err == nil && !info.IsDir() {
		return cand
	}
	t.Fatalf("compiled zn binary not found at %s (set ZN_BIN or run ./zn --help first)", cand)
	return ""
}

type fixture struct {
	t      *testing.T
	base   string
	origin string
	main   string
	zn     string
	gitBin string
	root   string
	env    []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := znRoot(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + cleanPATH(os.Getenv("PATH")),
		"HOME=" + home,
		"TMPDIR=" + base,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=c0135",
		"GIT_AUTHOR_EMAIL=c0135@example.invalid",
		"GIT_COMMITTER_NAME=c0135",
		"GIT_COMMITTER_EMAIL=c0135@example.invalid",
		"ZN_DISPATCH=",
		"ZN_PUBLISH_BROKER=",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=",
	}
	f := &fixture{
		t:      t,
		base:   base,
		origin: filepath.Join(base, "origin.git"),
		main:   filepath.Join(base, "main"),
		zn:     znBin(t, root),
		gitBin: realGitBin(),
		root:   root,
		env:    env,
	}
	f.mustGit(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	f.mustGit(base, "clone", "-q", "origin.git", "main")
	f.mustGit(f.main, "config", "user.name", "c0135")
	f.mustGit(f.main, "config", "user.email", "c0135@example.invalid")

	f.write(f.main, ".gitignore", ".cache\n.worktree\n")
	f.write(f.main, "z-nile/projects.toml", strings.Join([]string{
		"[[project]]",
		`name = "z-nile"`,
		`root = ".trackers/z-nile"`,
		"",
		"[[project]]",
		`name = "pickman"`,
		`root = ".trackers/pickman"`,
		"",
		"[[project]]",
		`name = "arcade"`,
		`root = ".trackers/arcade"`,
		"",
	}, "\n"))
	f.write(f.main, ".trackers/next", "issue 100 clear-sky\nraft 100 clear-sky\n")
	f.write(f.main, "z-nile/templates/issue/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nraft: {{RAFT}}\ndepends_on: []\nemergent: {{EMERGENT}}\ndesign: draft\ncreated: {{DATE}}\nstatus: new-a-b-c\n---\n\n# {{ID}}: {{TITLE}}\n\n## Problem\n<!-- p -->\n\n## Solution\n<!-- s -->\n")
	f.write(f.main, "z-nile/templates/issue/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.write(f.main, "z-nile/templates/raft/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ndesign: draft\ncreated: {{DATE}}\nstatus: new-a-b-c\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n<!-- t -->\n\n## Order & dependencies\n<!-- o -->\n")
	f.write(f.main, "z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\nfinish\n")
	f.write(f.main, "z-nile/templates/prompt.md", "# Prompt {{RAFT_ID}}\n\n{{RAFT_TITLE}}\n{{ISSUES}}\n")
	f.write(f.main, "z-nile/lib/ac.sh", "check() { :; }\nfinish() { :; }\n")
	f.write(f.main, "z-nile/lib/fence.sh", "pickman_fence_all() { return 0; }\npickman_guarded() { echo unguarded; }\n")
	f.write(f.main, "z-nile/settings.toml", "[gate]\npre_code_approval = \"off\"\n")
	f.commitPush("seed")
	return f
}

func (f *fixture) write(dir, rel, text string) {
	f.t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if strings.HasSuffix(rel, ".sh") {
		mode = 0o755
	}
	if err := os.WriteFile(p, []byte(text), mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) mustGit(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.gitBin, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) commitPush(msg string) string {
	f.t.Helper()
	f.mustGit(f.main, "add", "-A")
	f.mustGit(f.main, "commit", "-q", "-m", msg)
	f.mustGit(f.main, "push", "-q", "origin", "HEAD:refs/heads/main")
	f.mustGit(f.main, "fetch", "-q", "origin", "main")
	return f.mustGit(f.origin, "rev-parse", "refs/heads/main")
}

func (f *fixture) worktree(name, ref string) string {
	f.t.Helper()
	wt := filepath.Join(f.base, "wt-"+name)
	if ref == "" {
		ref = "origin/main"
	}
	f.mustGit(f.main, "worktree", "add", "-q", "-b", name, wt, ref)
	return wt
}

func (f *fixture) runZN(dir string, extraEnv []string, args ...string) (code int, stdout, stderr string) {
	f.t.Helper()
	cmd := exec.Command(f.zn, args...)
	cmd.Dir = dir
	env := append(append([]string(nil), f.env...), "ZN_LAUNCHER_TOP="+dir)
	cmd.Env = append(env, extraEnv...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec zn %v: %v", args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func issueDoc(id, typ, slug, extra string) string {
	design := "draft"
	if strings.Contains(extra, "design: ready") {
		design = "ready"
		extra = strings.ReplaceAll(extra, "design: ready\n", "")
	}
	return "---\nid: " + id + "\ntype: " + typ + "\ntitle: " + id + "\nslug: " + slug + "\nraft: \ndepends_on: []\nemergent: false\ndesign: " + design + "\ncreated: 2026-12-26\n" + extra + "---\n\n# " + id + "\n"
}

func raftDoc(id, typ, slug, issues, extra string) string {
	return "---\nid: " + id + "\ntype: " + typ + "\ntitle: " + id + "\nslug: " + slug + "\nsingle: false\nissues: [" + issues + "]\ndesign: draft\ncreated: 2026-12-26\n" + extra + "---\n\n# " + id + "\n\n## Theme\nTheme.\n\n## Order & dependencies\n" + issues + "\n"
}

func TestC0135AC1(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, ".trackers/z-nile/issues/done/c0010/c0010.md", issueDoc("c0010", "chore", "done-slug", "status: done-a-b-c\n"))
	f.write(f.main, ".trackers/pickman/issues/c0011/c0011.md", issueDoc("c0011", "chore", "other-root-slug", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/arcade/issues/c0012/c0012.md", issueDoc("c0012", "chore", "third-root-slug", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0013/c0013.md", issueDoc("c0013", "chore", "closed-slug", "status: closed-a-b-c\nwont_do: dup\n"))
	f.write(f.main, ".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "chore", "raft-only-slug", "", "status: new-a-b-c\n"))
	// Active raft for emergent --raft test.
	f.write(f.main, ".trackers/z-nile/rafts/active/R0020/R0020.md", raftDoc("R0020", "chore", "active-raft", "c0020", "status: active-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/active/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: c0020\nslug: active-member\nraft: R0020\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# c0020\n")
	f.commitPush("seed ac1 items")

	// Cut layer branch worktree before adding origin-only padded issue.
	layerWT := f.worktree("R0020/1/c0020", "origin/main")
	f.write(layerWT, ".trackers/z-nile/issues/active/c0021/c0021.md", issueDoc("c0021", "chore", "branch-local-slug", "status: active-a-b-c\n"))
	f.mustGit(layerWT, "add", "-A")
	f.mustGit(layerWT, "commit", "-q", "-m", "branch local issue")

	// Add origin-only issue with padded slug.
	f.write(f.main, ".trackers/z-nile/issues/c0014/c0014.md", "---\nid: c0014\ntype: chore\ntitle: c0014\nslug:   padded-origin-slug   \nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-26\nstatus: new-a-b-c\n---\n\n# c0014\n")
	originBefore := f.commitPush("origin-only padded slug")

	// Backlog publish refusals (no PICKMAN_PUBLISH hint, origin unchanged).
	for _, tc := range []struct {
		slug, owner, path string
	}{
		{"done-slug", "c0010", ".trackers/z-nile/issues/done/c0010"},
		{"other-root-slug", "c0011", ".trackers/pickman/issues/c0011"},
		{"third-root-slug", "c0012", ".trackers/arcade/issues/c0012"},
		{"closed-slug", "c0013", ".trackers/z-nile/issues/c0013"},
		{"padded-origin-slug", "c0014", ".trackers/z-nile/issues/c0014"},
	} {
		code, out, errOut := f.runZN(f.main, nil, "new", "issue", "c", tc.slug, "--project", "z-nile")
		combined := out + errOut
		if code == 0 {
			t.Errorf("new issue %s unexpectedly succeeded:\n%s", tc.slug, combined)
			continue
		}
		if !strings.Contains(combined, tc.owner) || !strings.Contains(combined, tc.path) {
			t.Errorf("new issue %s refusal missing owner %s / path %s:\n%s", tc.slug, tc.owner, tc.path, combined)
		}
		if strings.Contains(combined, "PICKMAN_PUBLISH") {
			t.Errorf("new issue %s refusal must not suggest PICKMAN_PUBLISH=0:\n%s", tc.slug, combined)
		}
		if got := f.mustGit(f.origin, "rev-parse", "refs/heads/main"); got != originBefore {
			t.Fatalf("refused new issue %s modified origin/main: %s -> %s", tc.slug, originBefore, got)
		}
	}

	// Emergent --raft refuses origin-only and local-only issue slugs without advancing counter.
	for _, slug := range []string{"padded-origin-slug", "branch-local-slug"} {
		code, out, errOut := f.runZN(layerWT, nil, "new", "issue", "c", slug, "--raft", "R0020")
		if code == 0 {
			t.Errorf("emergent new issue %s unexpectedly succeeded:\n%s", slug, out+errOut)
		}
		if got := f.mustGit(f.origin, "rev-parse", "refs/heads/main"); got != originBefore {
			t.Fatalf("refused emergent new issue %s modified origin/main", slug)
		}
	}

	// Offline path refuses done, third-root, and closed slugs and creates no folder.
	offWT := f.worktree("capture-offline", "origin/main")
	for _, slug := range []string{"done-slug", "third-root-slug", "closed-slug"} {
		code, out, errOut := f.runZN(offWT, []string{"PICKMAN_PUBLISH=0"}, "new", "issue", "c", slug, "--project", "z-nile")
		if code == 0 {
			t.Errorf("offline new issue %s unexpectedly succeeded:\n%s", slug, out+errOut)
		}
		if st := f.mustGit(offWT, "status", "--porcelain"); st != "" {
			t.Errorf("refused offline new issue %s wrote files:\n%s", slug, st)
		}
	}

	// Cross-kind allowed: issue may take a slug only a raft uses.
	code, out, errOut := f.runZN(f.main, nil, "new", "issue", "c", "raft-only-slug", "--project", "z-nile")
	if code != 0 {
		t.Fatalf("new issue raft-only-slug should succeed across kinds, got exit %d:\n%s%s", code, out, errOut)
	}
}

func TestC0135AC2(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc("c0010", "chore", "issue-only-slug", "design: ready\nstatus: prepared-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.write(f.main, ".trackers/z-nile/issues/c0011/c0011.md", issueDoc("c0011", "chore", "pair-one", "design: ready\ncohort: pair-c\nstatus: prepared-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0011/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.write(f.main, ".trackers/z-nile/issues/c0012/c0012.md", issueDoc("c0012", "chore", "pair-two", "design: ready\ncohort: pair-c\nstatus: prepared-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0012/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.write(f.main, ".trackers/z-nile/issues/c0013/c0013.md", issueDoc("c0013", "chore", "solo-re-ready", "risk: easy\ndesign: ready\nstatus: prepared-a-b-c\n")+"\n## Design\n### Short note\n- Problem: p\n- Change: c\n- Files: `x`\n- Test: `tests/unit/a.spec.luau`\n- Risk: low\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n### Checked\n- AC1: `tests/unit/a.spec.luau`\n")
	f.write(f.main, ".trackers/z-nile/issues/c0013/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	// Live and retired rafts taking slugs.
	f.write(f.main, ".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "chore", "live-raft-slug", "", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/rafts/done/R0011/R0011.md", raftDoc("R0011", "chore", "coupled-c0011-2", "", "status: done-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/rafts/retired/R0012/R0012.md", raftDoc("R0012", "chore", "coupled-c0011", "", "retired: R0011\nstatus: retired\n"))
	f.write(f.main, ".trackers/z-nile/rafts/retired/R0013/R0013.md", raftDoc("R0013", "chore", "solo-re-ready", "", "retired: R0011\nstatus: retired\n"))
	// Issue-only slug matching another couple stays plain.
	f.write(f.main, ".trackers/z-nile/issues/c0014/c0014.md", issueDoc("c0014", "chore", "coupled-c0015", "design: ready\nstatus: prepared-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0015/c0015.md", issueDoc("c0015", "chore", "other-one", "design: ready\ncohort: pair-d\nstatus: prepared-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0016/c0016.md", issueDoc("c0016", "chore", "other-two", "design: ready\ncohort: pair-d\nstatus: prepared-a-b-c\n"))
	f.commitPush("seed ac2 items")

	// Add retired-only raft on origin after cutting offline worktree.
	offWT := f.worktree("raft-offline", "origin/main")
	f.write(f.main, ".trackers/z-nile/rafts/retired/R0014/R0014.md", raftDoc("R0014", "chore", "origin-retired-raft", "", "retired: R0011\nstatus: retired\n"))
	originBefore := f.commitPush("origin retired raft")

	// Publishing new raft refuses live and origin-retired raft slugs.
	for _, slug := range []string{"live-raft-slug", "origin-retired-raft"} {
		code, out, errOut := f.runZN(f.main, nil, "new", "raft", "chore", slug, "c0010", "--project", "z-nile")
		if code == 0 {
			t.Errorf("new raft %s unexpectedly succeeded:\n%s%s", slug, out, errOut)
		}
		if got := f.mustGit(f.origin, "rev-parse", "refs/heads/main"); got != originBefore {
			t.Fatalf("refused new raft %s modified origin/main", slug)
		}
	}

	// Offline new raft refuses live and retired raft slugs and writes nothing.
	for _, slug := range []string{"live-raft-slug", "coupled-c0011"} {
		code, out, errOut := f.runZN(offWT, []string{"PICKMAN_PUBLISH=0"}, "new", "raft", "chore", slug, "c0010", "--project", "z-nile")
		if code == 0 {
			t.Errorf("offline new raft %s unexpectedly succeeded:\n%s%s", slug, out, errOut)
		}
		if st := f.mustGit(offWT, "status", "--porcelain"); st != "" {
			t.Errorf("refused offline new raft %s wrote files:\n%s", slug, st)
		}
	}

	// raft-plan picks coupled-c0011-3 (skipping retired and done) and keeps coupled-c0015 plain (issue slug ignored).
	code, out, errOut := f.runZN(f.main, nil, "raft-plan")
	if code != 0 {
		t.Fatalf("raft-plan failed (%d):\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "coupled-c0011-3") {
		t.Errorf("raft-plan should propose coupled-c0011-3, got:\n%s", out)
	}
	if !strings.Contains(out, "new raft chore coupled-c0015 ") {
		t.Errorf("raft-plan should keep coupled-c0015 plain when only an issue has it, got:\n%s", out)
	}

	// Cross-kind allowed: new raft may take an issue-only slug.
	code, out, errOut = f.runZN(f.main, nil, "new", "raft", "chore", "issue-only-slug", "c0010", "--project", "z-nile")
	if code != 0 {
		t.Fatalf("new raft issue-only-slug should succeed across kinds (%d):\n%s%s", code, out, errOut)
	}

	// zn ready <issue> chooses solo-re-ready-2 when retired raft R0013 holds solo-re-ready.
	code, out, errOut = f.runZN(f.main, nil, "ready", "c0013")
	if code != 0 {
		t.Fatalf("ready c0013 failed (%d):\n%s%s", code, out, errOut)
	}
	raftPath := f.mustGit(f.main, "ls-files", ".trackers/z-nile/rafts/active/*/R*.md")
	if raftPath == "" {
		t.Fatalf("ready c0013 created no active raft doc")
	}
	raw, err := os.ReadFile(filepath.Join(f.main, raftPath))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "slug: solo-re-ready-2\n") {
		t.Errorf("ready c0013 single raft should use slug solo-re-ready-2, got:\n%s", string(raw))
	}
}

func TestC0135AC3(t *testing.T) {
	f := newFixture(t)
	f.write(f.main, ".trackers/z-nile/issues/c0010/c0010.md", issueDoc("c0010", "chore", "dup-issue", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/pickman/issues/c0011/c0011.md", issueDoc("c0011", "chore", "dup-issue", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "chore", "dup-raft", "", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/rafts/retired/R0011/R0011.md", raftDoc("R0011", "chore", "dup-raft", "", "retired: R0010\nstatus: retired\n"))
	// Cross-kind share (allowed).
	f.write(f.main, ".trackers/z-nile/issues/c0020/c0020.md", issueDoc("c0020", "chore", "cross-kind", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/rafts/R0020/R0020.md", raftDoc("R0020", "chore", "cross-kind", "", "status: new-a-b-c\n"))
	// Same id in two folders (duplicate id, NOT slug-duplicate).
	f.write(f.main, ".trackers/z-nile/issues/c0030/c0030.md", issueDoc("c0030", "chore", "same-id", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/done/c0030/c0030.md", issueDoc("c0030", "chore", "same-id", "status: done-a-b-c\n"))
	f.commitPush("seed ac3 clashes")

	code, out, errOut := f.runZN(f.main, nil, "audit")
	if code != 1 {
		t.Fatalf("audit exit %d, want 1:\n%s%s", code, out, errOut)
	}
	if n := strings.Count(out, "error slug-duplicate"); n != 2 {
		t.Errorf("expected exactly 2 slug-duplicate errors, got %d:\n%s", n, out)
	}
	if !strings.Contains(out, "issue dup-issue: c0010, c0011") || !strings.Contains(out, "edit slug: in all but one; branch and worktree names need not follow") {
		t.Errorf("audit missing issue slug-duplicate line or hint:\n%s", out)
	}
	if !strings.Contains(out, "raft dup-raft: R0010, R0011") || !strings.Contains(out, "one cut before layer branches") {
		t.Errorf("audit missing raft slug-duplicate line or hint:\n%s", out)
	}
	if strings.Contains(out, "cross-kind") || strings.Contains(out, "same-id") {
		t.Errorf("audit falsely flagged cross-kind or same-id copy:\n%s", out)
	}

	// list keeps working (prints items, does not report slug-duplicate).
	_, listOut, listErr := f.runZN(f.main, nil, "list")
	if !strings.Contains(listOut, "c0010") || !strings.Contains(listOut, "c0011") {
		t.Errorf("list should still print items with slug clash:\n%s%s", listOut, listErr)
	}
	if strings.Contains(listErr, "slug-duplicate") {
		t.Errorf("list should not fail on slug-duplicate:\n%s", listErr)
	}

	// compact refuses specifically on slug-duplicate (remove duplicate-id c0030 on origin/main first so HEAD == origin/main).
	if err := os.RemoveAll(filepath.Join(f.main, ".trackers/z-nile/issues/done/c0030")); err != nil {
		t.Fatal(err)
	}
	f.commitPush("drop duplicate id copy")
	compactWT := f.worktree("compact-check", "origin/main")
	cCode, cOut, cErr := f.runZN(compactWT, nil, "compact")
	if cCode == 0 || !strings.Contains(cOut+cErr, "slug-duplicate") {
		t.Errorf("compact should refuse on slug-duplicate (exit %d):\n%s%s", cCode, cOut, cErr)
	}
}

func TestC0135AC4(t *testing.T) {
	f := newFixture(t)
	gate := func(mode string, code int, body string) {
		f.write(f.base, mode, strconv.Itoa(code)+"\n"+body)
	}
	f.write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\nfile=\""+f.base+"/${1#--}\"\ntail -n +2 \"$file\"\nexit \"$(head -n 1 \"$file\")\"\n")
	f.write(f.main, "z-nile/tests/a.spec.luau", "")
	f.write(f.main, "z-nile/tests/a.watch.txt", "z-nile/lib/old.luau\n")
	f.write(f.main, "z-nile/lib/old.luau", "")
	// Seed closed/done items for all three watch-net slugs, plus a raft holding slow-tier-red-3 (must NOT block issue).
	f.write(f.main, ".trackers/z-nile/issues/d0001/d0001.md", issueDoc("d0001", "defect", "slow-tier-red", "status: closed-a-b-c\nwont_do: old\n"))
	f.write(f.main, ".trackers/z-nile/issues/done/d0002/d0002.md", issueDoc("d0002", "defect", "slow-tier-red-2", "status: done-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/rafts/R0003/R0003.md", raftDoc("R0003", "defect", "slow-tier-red-3", "", "status: new-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/d0010/d0010.md", issueDoc("d0010", "defect", "suite-red", "status: closed-a-b-c\nwont_do: old\n"))
	f.write(f.main, ".trackers/z-nile/issues/done/d0011/d0011.md", issueDoc("d0011", "defect", "suite-red-2", "status: done-a-b-c\n"))
	f.write(f.main, ".trackers/z-nile/issues/c0020/c0020.md", issueDoc("c0020", "chore", "watch-map-miss", "status: closed-a-b-c\nwont_do: old\n"))
	f.write(f.main, ".trackers/z-nile/issues/done/c0021/c0021.md", issueDoc("c0021", "chore", "watch-map-miss-2", "status: done-a-b-c\n"))
	f.commitPush("seed watch-net history")

	// 1. slow-tier-red -> slow-tier-red-3 (ignores raft R0003), then already open on rerun.
	gate("full", 0, "")
	gate("slow", 1, "FAIL tests/slow.spec.luau :: it\n")
	code, out, errOut := f.runZN(f.main, nil, "watch-net")
	if code != 0 || !strings.Contains(out+errOut, "(slow-tier-red-3)") {
		t.Fatalf("watch-net slow tier should file slow-tier-red-3 (exit %d):\n%s%s", code, out, errOut)
	}
	f.mustGit(f.main, "pull", "-q", "--rebase", "origin", "main")
	f.write(f.main, "z-nile/lib/old.luau", "-- change 1\n")
	f.commitPush("change 1")
	code, out, errOut = f.runZN(f.main, nil, "watch-net")
	if code != 0 || !strings.Contains(out+errOut, "already open") {
		t.Errorf("watch-net slow tier rerun should detect open slow-tier-red-3 (exit %d):\n%s%s", code, out, errOut)
	}

	// 2. watch-map-miss -> watch-map-miss-3 (when new source breaks un-watched spec), then already open on rerun.
	gate("slow", 0, "")
	gate("full", 1, "FAIL tests/a.spec.luau :: it\n")
	f.write(f.main, "z-nile/lib/new1.luau", "-- new 1\n")
	f.mustGit(f.main, "pull", "-q", "--rebase", "origin", "main")
	f.commitPush("new 1")
	code, out, errOut = f.runZN(f.main, nil, "watch-net")
	if code != 0 || !strings.Contains(out+errOut, "(watch-map-miss-3)") {
		t.Fatalf("watch-net map miss should file watch-map-miss-3 (exit %d):\n%s%s", code, out, errOut)
	}

	// 3. suite-red -> suite-red-3 (same failure again now that map covers new1), then already open on rerun.
	code, out, errOut = f.runZN(f.main, nil, "watch-net")
	if code != 0 || !strings.Contains(out+errOut, "(suite-red-3)") {
		t.Fatalf("watch-net suite red should file suite-red-3 (exit %d):\n%s%s", code, out, errOut)
	}
	code, out, errOut = f.runZN(f.main, nil, "watch-net")
	if code != 0 || !strings.Contains(out+errOut, "already open") {
		t.Errorf("watch-net suite red rerun should detect open suite-red-3 (exit %d):\n%s%s", code, out, errOut)
	}

	// Verify open watch-map-miss-3 also suppresses filing another chore.
	f.write(f.main, "z-nile/lib/new2.luau", "-- new 2\n")
	f.mustGit(f.main, "pull", "-q", "--rebase", "origin", "main")
	f.commitPush("new 2")
	code, out, errOut = f.runZN(f.main, nil, "watch-net")
	if code != 0 || !strings.Contains(out+errOut, "already open") || strings.Contains(out+errOut, "captured ") {
		t.Errorf("watch-net should detect open watch-map-miss-3 (exit %d):\n%s%s", code, out, errOut)
	}
}

func TestC0135AC6(t *testing.T) {
	root := znRoot(t)
	rulesRaw, err := os.ReadFile(filepath.Join(root, "z-nile/skills/zz-rules/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	rules := string(rulesRaw)
	for _, anchor := range []string{"**Slugs**", "slug-duplicate", "retired rafts", "share one", "two copies of one id"} {
		if !strings.Contains(strings.ToLower(rules), strings.ToLower(anchor)) {
			t.Errorf("zz-rules/SKILL.md missing slug rule anchor %q", anchor)
		}
	}
	ideaRaw, err := os.ReadFile(filepath.Join(root, "z-nile/skills/z-idea/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	idea := strings.ToLower(string(ideaRaw))
	for _, anchor := range []string{"refuses", "slug", "duplicate", "step 5", "choose another slug"} {
		if !strings.Contains(idea, anchor) {
			t.Errorf("z-idea/SKILL.md missing taken-slug guidance anchor %q", anchor)
		}
	}
}
