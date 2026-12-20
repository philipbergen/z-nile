package c0152_acceptance_test

// Shared fixture for c0152's acceptance tests: builds ./cmd/zn once per test binary and creates throwaway git repositories under
// t.TempDir() (check.sh points TMPDIR into z-nile/.cache). Nothing writes to the real repository; repoFile reads it read-only.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testProjectsTOML = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"

var (
	buildOnce sync.Once
	builtZn   string
	buildErr  string
)

// goModuleRoot finds z-nile/go from ZN_ROOT or from the working directory (check.sh runs from z-nile/go).
func goModuleRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

// repoRoot returns the repository root (z-nile/go's grandparent).
func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(filepath.Dir(goModuleRoot(t)))
}

// repoFile reads a file from the real checkout, read-only.
func repoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

// buildZn builds ./cmd/zn once per test binary into a temporary folder.
func buildZn(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "c0152-zn-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		bin := filepath.Join(dir, "zn-bin")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = goModuleRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			buildErr = "go build ./cmd/zn: " + err.Error() + "\n" + out.String()
			return
		}
		builtZn = bin
	})
	if buildErr != "" {
		t.Fatal(buildErr)
	}
	return builtZn
}

// mrFixture holds a bare origin, a main clone, and an optional fake gh bin dir under t.TempDir().
type mrFixture struct {
	t      *testing.T
	tmp    string
	origin string
	repo   string
	binDir string
	ghLog  string
	zn     string
}

func newMRFixture(t *testing.T) *mrFixture {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	f := &mrFixture{
		t:      t,
		tmp:    tmp,
		origin: origin,
		repo:   repo,
		binDir: binDir,
		ghLog:  filepath.Join(tmp, "gh.log"),
		zn:     buildZn(t),
	}
	f.mustGit(tmp, "init", "-q", "--bare", "-b", "main", origin)
	f.mustGit(tmp, "clone", "-q", origin, repo)
	f.mustGit(repo, "checkout", "-q", "-B", "main")
	f.mustGit(repo, "config", "user.name", "c0152-test")
	f.mustGit(repo, "config", "user.email", "c0152-test@example.invalid")
	f.writeFile("z-nile/projects.toml", testProjectsTOML)
	f.writeFile(".trackers/next", "issue 10 alpha-beta-gamma\nraft 1 delta-epsilon-zeta\n")
	f.writeFile(".trackers/z-nile/issues/c0001/c0001.md", "---\nid: c0001\ntype: chore\ntitle: First\nslug: first\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-10-25\nstatus: new-a-b-c\n---\n\n# c0001\n")
	f.writeFile(".trackers/z-nile/issues/c0001/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n")
	f.writeFile(".trackers/z-nile/issues/c0002/c0002.md", "---\nid: c0002\ntype: chore\ntitle: Second\nslug: second\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-10-25\nstatus: new-d-e-f\n---\n\n# c0002\n")
	f.writeFile(".trackers/z-nile/issues/c0002/spend.md", "| when | commit | + | - | min | who | phase | tokens |\n")
	f.writeFile(".trackers/z-nile/issues/c0002/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n")
	f.writeFile("src/app.go", "package app\n\nfunc Value() int { return 1 }\n")
	f.commitAll("seed")
	f.mustGit(repo, "push", "-q", "-u", "origin", "main")
	return f
}

func (f *mrFixture) writeFile(rel, content string) {
	f.t.Helper()
	full := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", rel, err)
	}
}

func (f *mrFixture) writeSymlink(rel, target string) {
	f.t.Helper()
	full := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.Symlink(target, full); err != nil {
		f.t.Fatalf("symlink %s -> %s: %v", rel, target, err)
	}
}

func (f *mrFixture) removeFile(rel string) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.repo, filepath.FromSlash(rel))); err != nil {
		f.t.Fatalf("remove %s: %v", rel, err)
	}
}

func (f *mrFixture) commitAll(msg string) string {
	f.t.Helper()
	f.mustGit(f.repo, "add", "-A")
	f.mustGit(f.repo, "commit", "-q", "-m", msg)
	return f.mustGit(f.repo, "rev-parse", "HEAD")
}

func (f *mrFixture) mustGit(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = cleanTestEnv(os.Environ())
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %s in %s: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), dir, err, out.String(), errBuf.String())
	}
	return strings.TrimSpace(out.String())
}

// realGitPath finds git on PATH while skipping any z-nile/bin dispatch wrapper directory.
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

// installFakeGH writes an executable gh stub into f.binDir that logs each call to f.ghLog and executes body.
func (f *mrFixture) installFakeGH(body string) {
	f.t.Helper()
	script := fmt.Sprintf("#!/usr/bin/env bash\nprintf '%%s\\n' \"$*\" >> %q\n%s\n", f.ghLog, body)
	p := filepath.Join(f.binDir, "gh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		f.t.Fatalf("write fake gh: %v", err)
	}
}

func (f *mrFixture) ghCalls() string {
	raw, err := os.ReadFile(f.ghLog)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (f *mrFixture) runZn(args ...string) (stdout, stderr string, code int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.zn, args...)
	cmd.Dir = f.repo
	env := cleanTestEnv(os.Environ())
	env = prependPath(env, f.binDir)
	env = append(env, "ZN_LIVE=off")
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return outBuf.String(), errBuf.String(), exitErr.ExitCode()
		}
		f.t.Fatalf("run zn %v: %v", args, err)
	}
	return outBuf.String(), errBuf.String(), 0
}

func prependPath(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			out = append(out, "PATH="+dir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
			found = true
			continue
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, "PATH="+dir)
	}
	return out
}

func cleanTestEnv(env []string) []string {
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
