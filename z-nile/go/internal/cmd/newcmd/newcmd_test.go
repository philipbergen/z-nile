package newcmd

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
)

func testCleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func testRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return gitx.PreferRealGit(rg)
	}
	for _, seg := range filepath.SplitList(testCleanPath()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	t.Fatal("git not found")
	return ""
}

func testEnv(t *testing.T, base string) []string {
	t.Helper()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{
		"PATH=" + testCleanPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(testRealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\nstderr: %s", args, err, errBuf.String())
	}
	return string(out)
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupRepoFixture(t *testing.T) (mainDir, wtDir string, env []string) {
	t.Helper()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir = filepath.Join(base, "main")
	wtDir = filepath.Join(base, "wt")
	env = testEnv(t, base)

	runGit(t, base, env, "init", "--bare", "-b", "main", bare)
	runGit(t, base, env, "clone", bare, mainDir)
	runGit(t, mainDir, env, "checkout", "-b", "main")

	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/issue/doc.md"), "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nraft: {{RAFT}}\ndepends_on: []\ntributary:\nemergent: {{EMERGENT}}\ndesign: draft\ncreated: {{DATE}}\n---\n\n# {{ID}}: {{TITLE}}\n\n## Problem\n<!-- desc -->\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/issue/check.sh"), "#!/usr/bin/env bash\n# {{ID}}\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/raft/doc.md"), "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ntributary:\ndesign: draft\ncreated: {{DATE}}\n---\n\n# {{ID}}: {{TITLE}}\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/templates/raft/check.sh"), "#!/usr/bin/env bash\n# {{ID}} {{PROJECT}}\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/next"), "issue 10 amber-otter-lynx\nraft 10 amber-otter-lynx\n")
	writeFile(t, filepath.Join(mainDir, "demo/README.md"), "demo\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")
	return mainDir, wtDir, env
}

func TestNewIssueAndNewRaftPublished(t *testing.T) {
	t.Parallel()
	mainDir, wtDir, env := setupRepoFixture(t)

	// An emergent issue is refused in the main checkout (f0618: a backlog one publishes from it).
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: mainDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"issue", "c", "blocked-main", "--raft", "R0010", "--project", "demo"})
	if code == 0 || !strings.Contains(errBuf.String(), "must run inside a worktree") {
		t.Fatalf("expected main-checkout refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Published backlog chore with --desc.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"issue", "c", "first-chore", "--project", "demo", "--desc", "Fix first thing"})
	if code != 0 {
		t.Fatalf("new issue failed: code=%d stderr=%q", code, errBuf.String())
	}
	wantPath := ".trackers/demo/issues/c0010/c0010.md"
	if strings.TrimSpace(out.String()) != wantPath {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
	raw, err := os.ReadFile(filepath.Join(wtDir, wantPath))
	if err != nil {
		t.Fatalf("read created doc: %v", err)
	}
	if !strings.Contains(string(raw), "Fix first thing") || !strings.Contains(string(raw), "idea: unchallenged") {
		t.Fatalf("doc missing desc or idea key:\n%s", string(raw))
	}

	// --fixes refused on chore, allowed on defect.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"issue", "c", "bad-fix", "--fixes", "c0010", "--project", "demo"})
	if code == 0 || !strings.Contains(errBuf.String(), "--fixes names what a defect fixes") {
		t.Fatalf("expected --fixes refusal on chore, code=%d stderr=%q", code, errBuf.String())
	}

	// Published new raft over c0010.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"raft", "chore", "bundle-one", "c0010", "--project", "demo"})
	if code != 0 {
		t.Fatalf("new raft failed: code=%d stderr=%q", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != ".trackers/demo/rafts/R0010/R0010.md" {
		t.Fatalf("unexpected raft path: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(wtDir, ".trackers/demo/issues/c0010/provenance.md")); err != nil {
		t.Fatalf("expected provenance.md for rafted issue: %v", err)
	}

	// Unknown subcommand prints usage.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{"bogus"})
	if code == 0 || !strings.Contains(errBuf.String(), "usage: zn <command>") {
		t.Fatalf("expected usage on unknown subcommand, code=%d stderr=%q", code, errBuf.String())
	}
}

func TestOwnerIdeaRefusesWithoutPublishingAndWithRaft(t *testing.T) {
	t.Parallel()
	mainDir, _, env := setupRepoFixture(t)
	noPubEnv := append(append([]string(nil), env...), "PICKMAN_PUBLISH=0")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: mainDir,
		Environ:  noPubEnv,
		Stdin:    strings.NewReader("Idea description"),
		Stdout:   &out,
		Stderr:   &errBuf,
		SkipBeat: true,
	}, []string{"issue", "f", "sample-idea", "--owner-idea", "--desc-stdin", "--project", "demo"})
	if code != 3 || !strings.Contains(errBuf.String(), "needs publishing") {
		t.Fatalf("owner-idea without publish = (%d, %q), want exit 3 naming needs publishing", code, errBuf.String())
	}
	if st := runGit(t, mainDir, env, "status", "--porcelain"); st != "" {
		t.Fatalf("main checkout must remain clean after refused --owner-idea; got:\n%s", st)
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: mainDir,
		Environ:  env,
		Stdin:    strings.NewReader("Idea description"),
		Stdout:   &out,
		Stderr:   &errBuf,
		SkipBeat: true,
	}, []string{"issue", "f", "sample-idea", "--owner-idea", "--desc-stdin", "--raft", "R0010", "--project", "demo"})
	if code != 2 || !strings.Contains(errBuf.String(), "--raft") {
		t.Fatalf("owner-idea with --raft = (%d, %q), want exit 2 naming --raft", code, errBuf.String())
	}
}

func TestNewIssueSlugRefusalAndNoOfflineHint(t *testing.T) {
	t.Parallel()
	mainDir, _, env := setupRepoFixture(t)
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/done/c0005/c0005.md"), "---\nid: c0005\ntype: chore\ntitle: Done\nslug: taken-slug\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-01-01\nstatus: done-a-b-c\n---\n# c0005\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/rafts/retired/R0005/R0005.md"), "---\nid: R0005\ntype: chore\ntitle: Ret\nslug: raft-only\nsingle: false\nissues: []\ndesign: draft\ncreated: 2026-01-01\nretired: R0001\nstatus: retired\n---\n# R0005\n")
	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "seed slug fixtures")
	runGit(t, mainDir, env, "push", "origin", "main")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: mainDir,
		Environ:  env,
		Stdout:   &out,
		Stderr:   &errBuf,
		SkipBeat: true,
	}, []string{"issue", "c", "taken-slug", "--project", "demo"})
	combined := out.String() + errBuf.String()
	if code == 0 {
		t.Fatalf("expected taken-slug refusal, got exit 0: %s", combined)
	}
	if !strings.Contains(combined, "c0005") || !strings.Contains(combined, ".trackers/demo/issues/done/c0005") {
		t.Fatalf("refusal missing owner/path: %s", combined)
	}
	if strings.Contains(combined, "PICKMAN_PUBLISH") {
		t.Fatalf("refusal must not suggest PICKMAN_PUBLISH=0: %s", combined)
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: mainDir,
		Environ:  env,
		Stdout:   &out,
		Stderr:   &errBuf,
		SkipBeat: true,
	}, []string{"issue", "c", "raft-only", "--project", "demo"})
	if code != 0 {
		t.Fatalf("expected cross-kind raft-only slug allowed, got %d: %s%s", code, out.String(), errBuf.String())
	}
}

func TestNewIssueLocalTributaryAndOwnerUnknownTributary(t *testing.T) {
	t.Parallel()
	mainDir, wt, env := setupRepoFixture(t)
	tribBody := "[[tributary]]\nname = \"ui\"\npurpose = \"UI work\"\n"
	writeFile(t, filepath.Join(mainDir, ".trackers", "demo", "tributaries.toml"), tribBody)
	writeFile(t, filepath.Join(wt, ".trackers", "demo", "tributaries.toml"), tribBody)
	runGit(t, mainDir, env, "add", ".trackers/demo/tributaries.toml")
	runGit(t, mainDir, env, "commit", "-qm", "add tributaries")
	runGit(t, mainDir, env, "push", "-q", "origin", "main")

	localEnv := append(append([]string(nil), env...), "PICKMAN_PUBLISH=0")
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: wt, Environ: localEnv, Stdout: &out, Stderr: &errBuf, SkipBeat: true,
	}, []string{"issue", "f", "local-bad-trib", "--project", "demo", "--tributary", "nope"})
	if code == 0 || !strings.Contains(errBuf.String(), "unknown tributary") {
		t.Fatalf("expected local unknown tributary refusal, got code=%d err=%q", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: wt, Environ: localEnv, Stdout: &out, Stderr: &errBuf, SkipBeat: true,
	}, []string{"issue", "f", "local-good-trib", "--project", "demo", "--tributary", "ui"})
	if code != 0 {
		t.Fatalf("expected local valid tributary ok, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	docPath := strings.TrimSpace(out.String())
	b, err := os.ReadFile(filepath.Join(wt, docPath))
	if err != nil {
		t.Fatalf("read %s: %v", docPath, err)
	}
	if !strings.Contains(string(b), "tributary: ui\n") {
		t.Fatalf("local issue missing tributary: ui:\n%s", b)
	}

	// Publishing --owner-idea with unknown tributary exits with code 2 (mapped to HTTP 400).
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: mainDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true,
	}, []string{"issue", "f", "owner-bad-trib", "--project", "demo", "--owner-idea", "--tributary", "nope"})
	if code != 2 || !strings.Contains(errBuf.String(), "unknown tributary") {
		t.Fatalf("expected --owner-idea unknown tributary exit 2, got code=%d err=%q", code, errBuf.String())
	}
}
