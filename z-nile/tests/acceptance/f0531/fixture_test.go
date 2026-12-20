package f0531_acceptance_test

// Shared fixture for f0531's acceptance tests: a built zn and a throwaway tracker repository with its own bare origin, both under the
// test's temporary folder (check.sh points TMPDIR into z-nile/.cache). Nothing here reads or writes the real repository except the
// read-only file reads of repoFile.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtZn   string
	buildErr  string
)

// goModuleRoot finds z-nile/go from ZN_ROOT or from the working directory (check.sh runs the tests from z-nile/go).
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

// repoRoot is the checkout's top (z-nile/go's grandparent).
func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(filepath.Dir(goModuleRoot(t)))
}

// repoFile reads a file of the checkout, read only.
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
		dir, err := os.MkdirTemp("", "f0531-zn-")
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

type fixture struct {
	t     *testing.T
	tmp   string
	main  string
	zn    string
	stubs string
}

// cleanEnv is the environment every command of the fixture runs in: no agent, dispatch, live, fence or git override of the caller,
// git fenced at the fixture's folder, no network transport, and the fixture's zn.
func (f *fixture) cleanEnv(extra ...string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true, "CURSOR_AGENT": true, "GROK_SESSION_ID": true,
		"KIMI_SESSION_ID": true, "KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_APPROVE_SESSION": true, "ZN_HEADLESS": true, "ZN_WORKER": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true, "ZN_AGENT_TOKEN_FILE": true,
		"GH_TOKEN": true, "GITHUB_TOKEN": true, "GH_CONFIG_DIR": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true,
		"ZN_LIVE_BIN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true, "ZN_TOP": true, "ZN_CWD": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "PICKMAN_PUBLISH": true, "PICKMAN_TEST_FENCE": true,
		"PICKMAN_LAND_GATE": true, "PICKMAN_WATCH_NET": true, "AC_LIST": true,
	}
	out := make([]string, 0, 64)
	path := ""
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") || strings.HasPrefix(k, "GIT_CONFIG_") ||
			strings.HasPrefix(k, "PICKMAN_FENCE_") {
			continue
		}
		if k == "PATH" {
			kept := make([]string, 0)
			for _, p := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
					continue
				}
				kept = append(kept, p)
			}
			path = strings.Join(kept, string(os.PathListSeparator))
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"PATH="+f.stubs+string(os.PathListSeparator)+path,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES="+f.tmp,
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_GO_BIN="+f.zn,
		"ZN_PREBUILT_ZN="+f.zn,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
	)
	return append(out, extra...)
}

// run runs name in dir with the fixture's environment and returns stdout, stderr and the exit code.
func (f *fixture) run(dir string, extra []string, name string, args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if name == "zn" {
		name = f.zn
	} else if name == "git" {
		if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
			name = rg
		} else {
			for _, p := range filepath.SplitList(os.Getenv("PATH")) {
				if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
					continue
				}
				cand := filepath.Join(p, "git")
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					name = cand
					break
				}
			}
		}
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(extra...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			f.t.Fatalf("%s %v: %v", name, args, err)
		}
		code = ee.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// must runs a command that has to succeed and returns its trimmed stdout.
func (f *fixture) must(dir, name string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.run(dir, nil, name, args...)
	if code != 0 {
		f.t.Fatalf("%s %v exited %d:\n%s\n%s", name, args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func (f *fixture) write(dir, rel, content string, mode os.FileMode) {
	f.t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		f.t.Fatal(err)
	}
}

const (
	acSh = "#!/usr/bin/env bash\nset -euo pipefail\nZN_ROOT=\"$(git rev-parse --show-toplevel)\"\ncd \"$ZN_ROOT/z-nile\"\n_f=0\n" +
		"check() { local l=\"$1\"; shift; if \"$@\"; then echo \"PASS  $l\"; else echo \"FAIL  $l\"; _f=1; fi; }\nfinish() { exit $_f; }\n"
	issueCheck = "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\n" +
		"source \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: demo holds\" true\nfinish\n"
)

// newFixture seeds a tracker repository (projects.toml, the counter, the stubs the engine reads) and pushes it to its own bare origin.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, tmp: t.TempDir(), zn: buildZn(t)}
	f.stubs = filepath.Join(f.tmp, "stubs")
	for _, name := range []string{"open", "xdg-open"} {
		f.write(f.stubs, name, "#!/bin/sh\nexit 0\n", 0o755)
	}
	origin := filepath.Join(f.tmp, "origin.git")
	f.main = filepath.Join(f.tmp, "main")
	f.must(f.tmp, "git", "init", "-q", "--bare", "-b", "main", origin)
	f.must(f.tmp, "git", "clone", "-q", origin, f.main)
	f.must(f.main, "git", "config", "user.name", "f0531-test")
	f.must(f.main, "git", "config", "user.email", "f0531-test@example.invalid")
	f.write(f.main, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	f.write(f.main, ".trackers/next", "issue 100 quiet-copper-falcon\nraft 100 quiet-copper-falcon\n", 0o644)
	f.write(f.main, ".trackers/z-nile/rafts/.gitkeep", "", 0o644)
	f.write(f.main, "z-nile/lib/fence.sh", "#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n", 0o755)
	f.write(f.main, "z-nile/lib/ac.sh", acSh, 0o755)
	f.write(f.main, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	f.write(f.main, "zn", "#!/usr/bin/env bash\nexec \"$ZN_GO_BIN\" \"$@\"\n", 0o755)
	f.write(f.main, "z-nile/templates/issue/doc.md", "---\nid: {{ID}}\n---\n", 0o644)
	f.write(f.main, "z-nile/templates/issue/check.sh", "#!/usr/bin/env bash\n", 0o755)
	f.write(f.main, "z-nile/templates/raft/doc.md", "---\nid: {{ID}}\n---\n", 0o644)
	f.write(f.main, "z-nile/templates/raft/check.sh", "#!/usr/bin/env bash\n", 0o755)
	f.write(f.main, "z-nile/templates/prompt.md", "# Prompt {{RAFT_ID}}\n", 0o644)
	f.write(f.main, "z-nile/demo.txt", "base\n", 0o644)
	f.write(f.main, ".gitignore", ".cache/\n", 0o644)
	f.must(f.main, "git", "add", "-A")
	f.must(f.main, "git", "commit", "-q", "-m", "seed fixture")
	f.must(f.main, "git", "push", "-q", "-u", "origin", "main")
	return f
}

// itemDoc renders a minimal document of item id whose body is the text between its title and "## Open to the human".
func itemDoc(id, body string) string {
	return "---\nid: " + id + "\ntype: feature\ntitle: Demo " + id + "\nslug: demo-" + strings.ToLower(id) + "\nraft: \ndepends_on: []\n" +
		"tributary:\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-11-01\nidea: challenged\nstatus: new-quiet-copper-falcon\n---\n\n" +
		"# " + id + ": Demo " + id + "\n\n" + body + "\n\n## Open to the human\nnone\n"
}

// seedItem writes the document of item id in the folder rel (relative to the fixture's main, e.g. ".trackers/z-nile/issues/f0101"),
// and a check.sh beside an issue's.
func (f *fixture) seedItem(rel, id, body string) {
	f.t.Helper()
	f.write(f.main, rel+"/"+id+".md", itemDoc(id, body), 0o644)
	if !strings.HasPrefix(id, "R") {
		f.write(f.main, rel+"/check.sh", issueCheck, 0o755)
	}
}

// commitPush commits everything in the fixture's main and pushes it to origin/main.
func (f *fixture) commitPush(msg string) {
	f.t.Helper()
	f.must(f.main, "git", "add", "-A")
	f.must(f.main, "git", "commit", "-q", "-m", msg)
	f.must(f.main, "git", "push", "-q", "origin", "main")
}

// originMain is the commit origin's main names.
func (f *fixture) originMain() string {
	f.t.Helper()
	return f.must(f.main, "git", "--git-dir", filepath.Join(f.tmp, "origin.git"), "rev-parse", "main")
}

// tree lists every file under the fixture's main outside .git, with its size and content, so a run that writes anything shows.
func (f *fixture) tree() string {
	f.t.Helper()
	var b strings.Builder
	err := filepath.Walk(f.main, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(f.main, p)
		if info.IsDir() && rel == ".git" {
			return filepath.SkipDir
		}
		if !info.IsDir() {
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			b.WriteString(rel + "\t" + info.Mode().String() + "\t" + string(raw) + "\n\x00")
		} else {
			b.WriteString(rel + "/\n\x00")
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return b.String()
}

// runStdin is run with stdin given.
func (f *fixture) runStdin(dir string, extra []string, stdin, name string, args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if name == "zn" {
		name = f.zn
	} else if name == "git" {
		if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
			name = rg
		} else {
			for _, p := range filepath.SplitList(os.Getenv("PATH")) {
				if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
					continue
				}
				cand := filepath.Join(p, "git")
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					name = cand
					break
				}
			}
		}
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = f.cleanEnv(extra...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			f.t.Fatalf("%s %v: %v", name, args, err)
		}
		code = ee.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// commentRe matches an HTML comment, across lines.
var commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
