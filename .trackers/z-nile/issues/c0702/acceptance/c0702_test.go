package stagegate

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

	"znile/internal/cmd/audit"
	"znile/internal/projects"
	"znile/internal/trackerstate"
)

func c0702Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v in %s failed: %s (%v)", args, dir, errBuf.String(), err)
	}
	return strings.TrimSpace(out.String())
}

func c0702Write(t *testing.T, repo, rel, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func c0702Commit(t *testing.T, repo, msg string) string {
	t.Helper()
	c0702Git(t, repo, "add", "-A")
	c0702Git(t, repo, "commit", "-q", "-m", msg)
	return c0702Git(t, repo, "rev-parse", "HEAD")
}

func c0702SeedRepo(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	repo := t.TempDir()
	c0702Git(t, repo, "init", "-q", "-b", "main")
	base := map[string]string{
		"z-nile/projects.toml":                   "retired = [\"tracker\"]\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":                         "issue 100 clear-sky\nraft 100 clear-sky\n",
		"tracker/next":                           "moved to .trackers/next\n",
		".trackers/z-nile/issues/c0010/c0010.md": "---\nid: c0010\ntype: chore\nslug: base-item\nraft:\nstatus: new\n---\n# c0010\n",
	}
	for k, v := range base {
		c0702Write(t, repo, k, v)
	}
	for k, v := range files {
		c0702Write(t, repo, k, v)
	}
	sha := c0702Commit(t, repo, "seed")
	return repo, sha
}

func c0702EnvWithPATH(shimDir string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return env
}

func c0702WriteSpy(t *testing.T, dir, name, realBin, logPath string) {
	t.Helper()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	script := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> " + quote(logPath) + "\nexec " + quote(realBin) + " \"$@\"\n"
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatalf("write spy %s: %v", name, err)
	}
}

func c0702FirstSubcmd(line string) string {
	fields := strings.Fields(line)
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "-C" || f == "-c" || f == "--git-dir" || f == "--work-tree" {
			i++
			continue
		}
		if strings.HasPrefix(f, "-") {
			continue
		}
		return f
	}
	return ""
}

func c0702ExportTree(t *testing.T, repo, rev string, roots []string) string {
	t.Helper()
	out := t.TempDir()
	paths := append([]string{"z-nile/projects.toml", trackerstate.Counter}, trackerstate.LegacyCounters()...)
	paths = append(paths, roots...)
	var here []string
	for _, p := range paths {
		cmd := exec.Command("git", "cat-file", "-e", rev+":"+p)
		cmd.Dir = repo
		if cmd.Run() == nil {
			here = append(here, p)
		}
	}
	if len(here) == 0 {
		return out
	}
	tarPath := filepath.Join(t.TempDir(), "ref.tar")
	args := append([]string{"archive", "--format=tar", "-o", tarPath, rev, "--"}, here...)
	c0702Git(t, repo, args...)
	cmd := exec.Command("tar", "-xf", tarPath, "-C", out)
	if err := cmd.Run(); err != nil {
		t.Fatalf("tar -xf failed: %v", err)
	}
	return out
}

func c0702ExportAudit(t *testing.T, repo, rev string, roots []string) (string, []string) {
	t.Helper()
	out := c0702ExportTree(t, repo, rev, roots)
	var errs []string
	for _, p := range audit.RunAudit(context.Background(), out, os.Environ()) {
		if p.Level == "error" {
			errs = append(errs, audit.Format(p))
		}
	}
	return out, errs
}

func TestC0702AC1_NoArchiveTarInitAddOrTempDir(t *testing.T) {
	t.Parallel()
	repo, mainSHA := c0702SeedRepo(t, nil)
	c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: added-item\nraft:\nstatus: new\n---\n# c0011\n")
	mergedSHA := c0702Commit(t, repo, "add c0011")

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	realTar, err := exec.LookPath("tar")
	if err != nil {
		t.Fatalf("lookpath tar: %v", err)
	}
	shimDir := t.TempDir()
	gitLog := filepath.Join(shimDir, "git.log")
	tarLog := filepath.Join(shimDir, "tar.log")
	c0702WriteSpy(t, shimDir, "git", realGit, gitLog)
	c0702WriteSpy(t, shimDir, "tar", realTar, tarLog)

	home := t.TempDir()
	env := c0702EnvWithPATH(shimDir)
	why, err := Audit(context.Background(), repo, env, home, mainSHA, mergedSHA, []string{".trackers/z-nile"}, nil, "")
	if err != nil {
		t.Fatalf("Audit returned error: %v", err)
	}
	if why != "" {
		t.Fatalf("Audit unexpectedly refused clean change: %s", why)
	}

	rawGit, err := os.ReadFile(gitLog)
	if err != nil {
		t.Fatalf("expected git spy log: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(rawGit)), "\n") {
		if line == "" {
			continue
		}
		sub := c0702FirstSubcmd(line)
		if sub == "archive" || sub == "init" || sub == "add" {
			t.Errorf("forbidden git subcommand %q invoked during Audit: git %s", sub, line)
		}
	}
	if rawTar, err := os.ReadFile(tarLog); err == nil && len(bytes.TrimSpace(rawTar)) > 0 {
		t.Errorf("tar must not be invoked during Audit; saw:\n%s", string(rawTar))
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatalf("readdir home: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("Audit must not create temp directories in home; found %d entries", len(entries))
	}
}

func TestC0702AC2_ParityWithExportedAuditAndFailClosed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		seed      map[string]string
		modify    func(t *testing.T, repo string)
		rafts     []string
		issueDoc  string
		wantSub   string
		wantClean bool
	}{
		{
			name: "clean addition",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: ok\nstatus: new\n---\n")
			},
			wantClean: true,
		},
		{
			name: "pre-existing error on main does not block",
			seed: map[string]string{
				".trackers/z-nile/issues/c0010/c0010.md": "---\nid: c0010\ntype: chore\nstatus: new\n---\n",
			},
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: ok\nstatus: new\n---\n")
			},
			wantClean: true,
		},
		{
			name: "new missing slug refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nstatus: new\n---\n")
			},
			wantSub: "no-slug",
		},
		{
			name: "new invalid risk refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: bad-risk\nrisk: extreme\nstatus: new\n---\n")
			},
			wantSub: "risk",
		},
		{
			name: "new malformed provenance refused with relative path",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: prov\nstatus: new\n---\n")
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/provenance.md", "# Provenance: c9999\nnot-empty\n")
			},
			wantSub: "./.trackers/z-nile/issues/c0011/provenance.md",
		},
		{
			name: "duplicate id refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: dup\nstatus: active-a-b-c\n---\n")
			},
			wantSub: "duplicate",
		},
		{
			name: "closed mismatch refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: cm\nstatus: new\nwont_do: nope\n---\n")
			},
			wantSub: "closed-mismatch",
		},
		{
			name: "dead raft refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: dr\nraft: R9999\nstatus: new\n---\n")
			},
			wantSub: "dead-raft",
		},
		{
			name: "fenced Ruled line does not honour shipped: no",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/d0011/d0011.md", "---\nid: d0011\ntype: defect\nslug: fenced\nshipped: no\nstatus: new\n---\n```\nRuled (user, 2026-01-01), shipped: no: \"no\"\n```\n")
			},
			wantSub: "unhonoured-shipped",
		},
		{
			name: "unfenced Ruled line honours shipped: no",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/d0011/d0011.md", "---\nid: d0011\ntype: defect\nslug: ruled\nshipped: no\nstatus: new\n---\n- Ruled (user, 2026-01-01), shipped: no: \"never shipped\"\n")
			},
			wantClean: true,
		},
		{
			name: "done acceptance spec triggers spec-not-promoted",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/done/c0020/c0020.md", "---\nid: c0020\ntype: chore\nslug: done-spec\nstatus: done\n---\n")
				c0702Write(t, repo, ".trackers/z-nile/issues/done/c0020/acceptance/a.spec.luau", "--!strict\n")
			},
			wantSub: "spec-not-promoted",
		},
		{
			name: "deleted counter refused",
			modify: func(t *testing.T, repo string) {
				if err := os.Remove(filepath.Join(repo, ".trackers/next")); err != nil {
					t.Fatal(err)
				}
			},
			wantSub: "next-missing",
		},
		{
			name: "malformed counter refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/next", "not a counter\n")
			},
			wantSub: "next-malformed",
		},
		{
			name: "deleted projects.toml refused",
			modify: func(t *testing.T, repo string) {
				if err := os.Remove(filepath.Join(repo, "z-nile/projects.toml")); err != nil {
					t.Fatal(err)
				}
			},
			wantSub: "registry",
		},
		{
			name: "special filename with spaces and quotes handled",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: special\nstatus: new\n---\n")
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/notes \"a b\".md", "hello\n")
			},
			wantClean: true,
		},
		{
			name: "issueDoc raft membership mismatch refused",
			seed: map[string]string{
				".trackers/z-nile/rafts/R0010/R0010.md": "---\nid: R0010\ntype: chore\nslug: raft-one\nissues: []\nstatus: new\n---\n",
			},
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: mem\nraft: R0010\nstatus: new\n---\n")
			},
			issueDoc: ".trackers/z-nile/issues/c0011/c0011.md",
			wantSub:  "carried raft inconsistent",
		},
		{
			name: "carried raft membership match passes",
			seed: map[string]string{
				".trackers/z-nile/rafts/R0010/R0010.md": "---\nid: R0010\ntype: chore\nslug: raft-one\nissues: [c0011]\nstatus: new\n---\n",
			},
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: mem\nraft: R0010\nstatus: new\n---\n")
			},
			issueDoc:  ".trackers/z-nile/issues/c0011/c0011.md",
			wantClean: true,
		},
		{
			name: "explicit rafts slice membership mismatch refused",
			seed: map[string]string{
				".trackers/z-nile/rafts/R0010/R0010.md": "---\nid: R0010\ntype: chore\nslug: raft-one\nissues: []\nstatus: new\n---\n",
			},
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: mem\nraft: R0010\nstatus: new\n---\n")
			},
			rafts:   []string{"R0010"},
			wantSub: "carried raft inconsistent",
		},
		{
			name: "explicit rafts slice membership match passes",
			seed: map[string]string{
				".trackers/z-nile/rafts/R0010/R0010.md": "---\nid: R0010\ntype: chore\nslug: raft-one\nissues: [c0011]\nstatus: new\n---\n",
			},
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nslug: mem\nraft: R0010\nstatus: new\n---\n")
			},
			rafts:     []string{"R0010"},
			wantClean: true,
		},
		{
			name: "legacy-name doc refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011-old.md", "---\nid: c0011\ntype: chore\nslug: old\nstatus: new\n---\n")
			},
			wantSub: "legacy-name",
		},
		{
			name: "no-document item refused",
			modify: func(t *testing.T, repo string) {
				c0702Write(t, repo, ".trackers/z-nile/issues/c0011/notes.md", "orphan note\n")
			},
			wantSub: "no-document",
		},
		{
			name: "deleting sole file in item dir removes dir cleanly",
			modify: func(t *testing.T, repo string) {
				if err := os.Remove(filepath.Join(repo, ".trackers/z-nile/issues/c0010/c0010.md")); err != nil {
					t.Fatal(err)
				}
			},
			wantClean: true,
		},
		{
			name: "typechange regular doc to dangling symlink refused as no-document",
			modify: func(t *testing.T, repo string) {
				doc := filepath.Join(repo, ".trackers/z-nile/issues/c0010/c0010.md")
				if err := os.Remove(doc); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("does-not-exist", doc); err != nil {
					t.Fatal(err)
				}
			},
			wantSub: "no-document",
		},
	}

	roots := []string{".trackers/z-nile"}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, mainSHA := c0702SeedRepo(t, tc.seed)
			tc.modify(t, repo)
			mergedSHA := c0702Commit(t, repo, tc.name)

			_, before := c0702ExportAudit(t, repo, mainSHA, roots)
			mergedDir, after := c0702ExportAudit(t, repo, mergedSHA, roots)
			refWhy := ""
			for _, p := range after {
				found := false
				for _, b := range before {
					if b == p {
						found = true
						break
					}
				}
				if !found {
					refWhy = "its merge would add an audit error: " + p
					break
				}
			}
			if refWhy == "" {
				refRafts := tc.rafts
				if tc.issueDoc != "" {
					if raw, err := os.ReadFile(filepath.Join(mergedDir, filepath.FromSlash(tc.issueDoc))); err == nil {
						if r := audit.Front(string(raw))["raft"]; r != "" {
							refRafts = append(append([]string(nil), refRafts...), r)
						}
					}
				}
				if bad, err := audit.Membership(mergedDir, refRafts); err != nil {
					t.Fatalf("reference Membership error: %v", err)
				} else if len(bad) > 0 {
					refWhy = "its merge would leave a carried raft inconsistent: " + bad[0]
				}
			}

			why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, mergedSHA, roots, tc.rafts, tc.issueDoc)
			if err != nil {
				t.Fatalf("Audit returned error: %v", err)
			}
			if tc.wantClean && why != "" {
				t.Fatalf("expected clean Audit, got %q", why)
			}
			if tc.wantSub != "" && !strings.Contains(why, tc.wantSub) {
				t.Fatalf("Audit = %q, want substring %q", why, tc.wantSub)
			}
			norm := regexp.MustCompile(`(no z-nile/projects\.toml in )[^:]+(:)`).ReplaceAllString
			if norm(why, "${1}<DIR>${2}") != norm(refWhy, "${1}<DIR>${2}") {
				t.Fatalf("Audit parity mismatch:\n  got:  %q\n  want: %q", why, refWhy)
			}
		})
	}

	t.Run("empty main with no matching paths fails closed", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		c0702Git(t, repo, "init", "-q", "-b", "main")
		c0702Write(t, repo, "README.md", "empty tracker\n")
		emptyMain := c0702Commit(t, repo, "no tracker files")
		why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), emptyMain, emptyMain, roots, nil, "")
		if err != nil {
			t.Fatalf("Audit returned error: %v", err)
		}
		if !strings.Contains(why, "the main tree could not be prepared for the audit") {
			t.Fatalf("Audit = %q, want empty-main fail-closed refusal", why)
		}
	})

	t.Run("same commit and tree SHAs work identically", func(t *testing.T) {
		t.Parallel()
		repo, mainSHA := c0702SeedRepo(t, nil)
		c0702Write(t, repo, ".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\nstatus: new\n---\n")
		mergedSHA := c0702Commit(t, repo, "bad")
		if why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, mainSHA, roots, nil, ""); err != nil || why != "" {
			t.Fatalf("same commit: why=%q err=%v", why, err)
		}
		mainTree := c0702Git(t, repo, "rev-parse", mainSHA+"^{tree}")
		mergedTree := c0702Git(t, repo, "rev-parse", mergedSHA+"^{tree}")
		why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainTree, mergedTree, roots, nil, "")
		if err != nil || !strings.Contains(why, "no-slug") {
			t.Fatalf("tree SHAs: why=%q err=%v, want no-slug", why, err)
		}
	})

	t.Run("missing revision fails closed", func(t *testing.T) {
		t.Parallel()
		repo, mainSHA := c0702SeedRepo(t, nil)
		badRev := strings.Repeat("0", 40)
		if why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), badRev, mainSHA, roots, nil, ""); err == nil && why == "" {
			t.Fatalf("missing main rev unexpectedly passed")
		}
		if why, err := Audit(context.Background(), repo, os.Environ(), t.TempDir(), mainSHA, badRev, roots, nil, ""); err == nil && why == "" {
			t.Fatalf("missing merged rev unexpectedly passed")
		}
	})
}

func TestC0702AC3_RealRepoUnder5s(t *testing.T) {
	t.Parallel()
	top := os.Getenv("C0702_TOP")
	if top == "" {
		t.Fatalf("C0702_TOP must point to the repository root")
	}
	ctx := context.Background()
	env := os.Environ()
	mainSHA := c0702Git(t, top, "rev-parse", "HEAD~1")
	mergedSHA := c0702Git(t, top, "rev-parse", "HEAD")
	reg, err := projects.AtEnv(ctx, top, env, mainSHA)
	if err != nil {
		t.Fatalf("projects.AtEnv: %v", err)
	}
	roots := reg.Roots()
	home := t.TempDir()

	checkWhy := func(stage, why string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s Audit returned error: %v", stage, err)
		}
		if why == "" {
			return
		}
		allowed := strings.HasPrefix(why, "its merge would add an audit error: ") &&
			!strings.Contains(why, "error registry") &&
			!strings.Contains(why, "next-missing")
		if !allowed {
			t.Fatalf("%s Audit returned disallowed refusal: %s", stage, why)
		}
	}

	// Warm OS page cache once so the measurement reflects steady-state landing speed without flake.
	warmWhy, err := Audit(ctx, top, env, home, mainSHA, mergedSHA, roots, nil, "")
	checkWhy("warmup", warmWhy, err)

	start := time.Now()
	why, err := Audit(ctx, top, env, home, mainSHA, mergedSHA, roots, nil, "")
	elapsed := time.Since(start)
	t.Logf("stagegate.Audit real repo: %s (%d ms), why=%q", elapsed, elapsed.Milliseconds(), why)
	checkWhy("timed", why, err)
	if elapsed >= 5*time.Second {
		t.Fatalf("Audit took %s (>= 5s bound)", elapsed)
	}
	if sameWhy, err := Audit(ctx, top, env, home, mergedSHA, mergedSHA, roots, nil, ""); err != nil || sameWhy != "" {
		t.Fatalf("same-commit real-repo Audit: why=%q err=%v, want empty", sameWhy, err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatalf("readdir home: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("Audit left %d entries in home", len(entries))
	}
}
