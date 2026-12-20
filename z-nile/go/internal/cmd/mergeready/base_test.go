package mergeready

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

const testProjectsTOML = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"

type baseFixture struct {
	t    *testing.T
	repo string
}

func newBaseFixture(t *testing.T) *baseFixture {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	f := &baseFixture{t: t, repo: repo}
	f.mustGit(tmp, "init", "-q", "--bare", "-b", "main", origin)
	f.mustGit(tmp, "clone", "-q", origin, repo)
	f.mustGit(repo, "checkout", "-q", "-B", "main")
	f.mustGit(repo, "config", "user.name", "mergeready-test")
	f.mustGit(repo, "config", "user.email", "mergeready-test@example.invalid")
	f.writeFile("z-nile/projects.toml", testProjectsTOML)
	f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit |\n")
	f.writeFile(".trackers/z-nile/issues/c0002/spend.md", "| when | commit |\n")
	f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 1 }\n")
	f.commitAll("seed")
	f.mustGit(repo, "push", "-q", "-u", "origin", "main")
	return f
}

func (f *baseFixture) writeFile(rel, content string) {
	f.t.Helper()
	full := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", rel, err)
	}
}

func (f *baseFixture) commitAll(msg string) string {
	f.t.Helper()
	f.mustGit(f.repo, "add", "-A")
	f.mustGit(f.repo, "commit", "-q", "-m", msg)
	return f.mustGit(f.repo, "rev-parse", "HEAD")
}

func (f *baseFixture) mustGit(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv(os.Environ())
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %s: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), err, out.String(), errBuf.String())
	}
	return strings.TrimSpace(out.String())
}

func realGitPath() string {
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
			continue
		}
		cand := filepath.Join(p, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return "git"
}

func (f *baseFixture) run(args ...string) (stdout, stderr string, code int) {
	f.t.Helper()
	var outBuf, errBuf bytes.Buffer
	env := guardutil.Env{
		RepoRoot: f.repo,
		Environ:  append(cleanEnv(os.Environ()), "ZN_LIVE=off"),
		Stdout:   &outBuf,
		Stderr:   &errBuf,
	}
	code = Run(context.Background(), env, args)
	return outBuf.String(), errBuf.String(), code
}

func cleanEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "ZN_LAUNCHER_TOP", "ZN_TOP", "ZN_CWD", "ZN_SPEC_TRACE", "ZN_DISPATCH", "ZN_PUBLISH_BROKER", "ZN_REAL_GIT", "ZN_REAL_GH":
			continue
		case "PATH":
			kept := make([]string, 0)
			for _, p := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
					continue
				}
				kept = append(kept, p)
			}
			out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
			continue
		}
		if strings.HasPrefix(k, "GIT_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func TestBaseAheadOfPRBase(t *testing.T) {
	t.Parallel()

	t.Run("base equals mainSHA after code commit on main is refused", func(t *testing.T) {
		t.Parallel()
		f := newBaseFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile("src/other.go", "package app\n")
		m1 := f.commitAll("code on main")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.run("--head", head, "--base", m1)
		if code != 1 || !strings.Contains(out+errOut, "src/other.go") {
			t.Fatalf("expected exit 1 naming src/other.go, got code=%d stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("base ahead of prBase by code commit then tracker-only commit is refused", func(t *testing.T) {
		t.Parallel()
		f := newBaseFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile("src/other.go", "package app\n")
		m1 := f.commitAll("code on main")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit |\n| 1 | a |\n")
		f.commitAll("tracker: spend c0001")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.run("--head", head, "--base", m1)
		if code != 1 || !strings.Contains(out+errOut, "src/other.go") {
			t.Fatalf("expected exit 1 naming src/other.go, got code=%d stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("base ahead of prBase by disjoint tracker-only commit then another is allowed", func(t *testing.T) {
		t.Parallel()
		f := newBaseFixture(t)
		f.mustGit(f.repo, "checkout", "-q", "-b", "feat")
		f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 2 }\n")
		head := f.commitAll("feat change")

		f.mustGit(f.repo, "checkout", "-q", "main")
		f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit |\n| 1 | a |\n")
		m1 := f.commitAll("tracker: spend c0001")
		f.writeFile(".trackers/z-nile/issues/c0002/spend.md", "| when | commit |\n| 2 | b |\n")
		f.commitAll("tracker: spend c0002")
		f.mustGit(f.repo, "push", "-q", "origin", "main")

		out, errOut, code := f.run("--head", head, "--base", m1)
		if code != 0 {
			t.Fatalf("expected exit 0, got code=%d stdout=%q stderr=%q", code, out, errOut)
		}
		if !strings.Contains(out, "2 tracker-only commit(s)") {
			t.Fatalf("expected 2 tracker-only commits checked, got stdout=%q stderr=%q", out, errOut)
		}
	})
}
