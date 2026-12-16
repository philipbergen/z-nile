// f0618 AC5 (staged checks): `zn check` and `zn promote-check` of an issue prepared in its stage run the real tooling
// with the main checkout's .cache/.git fence sentinel in place. The staged check.sh finds ac.sh and its own staged
// acceptance folder; a clean staged spec passes promote-check and one that names a banned variable fails it; a staged
// check.sh that names its own folder by literal path is refused, naming $HERE; and the main checkout gains no file.
// SEQUESTERED: check.sh runs it as a command-line test from z-nile/go with F0618_TOP set to the checkout. It clones the
// whole tree (a bare origin sharing the checkout's objects and its main checkout) under z-nile/.cache.
package f0618_staged_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type staged struct {
	t    *testing.T
	base string
	main string
	zn   string
	env  []string
}

func (s *staged) run(dir, name string, args ...string) (string, bool) {
	s.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, s.env
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

func (s *staged) must(dir, name string, args ...string) string {
	s.t.Helper()
	out, ok := s.run(dir, name, args...)
	if !ok {
		s.t.Fatalf("%s %v: %s", name, args, out)
	}
	return out
}

func (s *staged) write(path, text string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *staged) read(path string) string {
	s.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		s.t.Fatal(err)
	}
	return string(b)
}

const cleanSpec = "--!strict\nlocal t = require(\"@tests/lib/t\")\n\nreturn t.spec(\"staged\", function(it)\n\tit(\"holds\", function()\n\t\tt.expect(1 + 1).toBe(2)\n\tend)\nend)\n"

// bannedSpec reaches for the real repository through a variable repo-fence bans (spelled in two parts here, so this
// file itself names no banned variable).
var bannedSpec = "--!strict\nlocal process = require(\"@lune/process\")\nlocal t = require(\"@tests/lib/t\")\n\nreturn t.spec(\"banned\", function(it)\n\tit(\"reaches out\", function()\n\t\tlocal r = process.exec(\"git\", { \"status\" }, { env = { " + "GIT_" + "DIR = \"../.git\" } })\n\t\tt.expect(r.ok).toBe(true)\n\tend)\nend)\n"

func TestF0618AC5_StagedCheckAndPromoteCheck(t *testing.T) {
	top := os.Getenv("F0618_TOP")
	if top == "" {
		t.Fatal("F0618_TOP is not set (check.sh sets it to the checkout)")
	}
	if err := os.MkdirAll(filepath.Join(top, "z-nile", ".cache"), 0o755); err != nil {
		t.Fatal(err)
	}
	base, err := os.MkdirTemp(filepath.Join(top, "z-nile", ".cache"), "f0618-staged-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !t.Failed() {
			os.RemoveAll(base)
		}
	})
	s := &staged{t: t, base: base, main: filepath.Join(base, "main"), zn: filepath.Join(base, "zn")}
	s.env = append(os.Environ(), "HOME="+filepath.Join(base, "home"), "ZN_TOP="+s.main, "ZN_CWD=", "ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off", "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=f0618", "GIT_AUTHOR_EMAIL=f0618@example.invalid",
		"GIT_COMMITTER_NAME=f0618", "GIT_COMMITTER_EMAIL=f0618@example.invalid")
	s.must(filepath.Join(top, "z-nile", "go"), "go", "build", "-buildvcs=false", "-o", s.zn, "./cmd/zn")
	origin := filepath.Join(base, "origin.git")
	s.must(base, "git", "clone", "-q", "--bare", "--shared", top, origin)
	s.must(base, "git", "-C", origin, "branch", "-f", "main", "HEAD")
	s.must(base, "git", "clone", "-q", "-b", "main", origin, s.main)
	s.write(filepath.Join(s.main, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n") // the fence's sentinel, as ac.sh leaves it

	out := s.must(s.main, s.zn, "new", "issue", "c", "staged-check-proof", "--project", "z-nile", "--desc", "a staged check")
	m := regexp.MustCompile(`issues/(c\d{4})/`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("zn new issue named no document:\n%s", out)
	}
	id := m[1]
	s.must(s.main, "git", "pull", "-q", "--ff-only")
	doc := filepath.Join(s.main, ".trackers/z-nile/issues", id, id+".md")
	s.write(doc, strings.Replace(s.read(doc), "idea: unchallenged", "idea: challenged", 1))
	s.must(s.main, "git", "commit", "-qam", "tracker: challenge "+id)
	s.must(s.main, "git", "push", "-q", "origin", "main")
	s.must(s.main, s.zn, "status", id, "preparing")
	s.must(s.main, s.zn, "stage", id, "--kind", "prep")

	dir := filepath.Join(s.main, ".cache/plumbing", id, ".trackers/z-nile/issues", id)
	s.write(filepath.Join(dir, "acceptance", "clean.spec.luau"), cleanSpec)
	line := "check \"AC1: the staged spec holds\" lune run tests/run -- \"$A/clean.spec.luau\"\n"
	check := s.read(filepath.Join(dir, "check.sh"))
	if at := strings.LastIndex(check, "\nfinish"); at >= 0 {
		check = check[:at+1] + line + check[at+1:]
	} else {
		check += line + "finish\n"
	}
	s.write(filepath.Join(dir, "check.sh"), check)

	if out, ok := s.run(s.main, s.zn, "check", id); !ok || !strings.Contains(out, "PASS") {
		t.Fatalf("zn check of the staged item did not pass past the .cache/.git sentinel:\n%s", out)
	}
	if out, ok := s.run(s.main, s.zn, "promote-check", id); !ok {
		t.Fatalf("zn promote-check refused a clean staged spec:\n%s", out)
	}
	if st := s.must(s.main, "git", "status", "--porcelain", "--untracked-files=all"); st != "" {
		t.Fatalf("the staged checks left the main checkout dirty:\n%s", st)
	}
	if _, err := os.Stat(filepath.Join(s.main, "z-nile/tests/acceptance", id)); !os.IsNotExist(err) {
		t.Fatal("promote-check wrote the staged specs into the main checkout")
	}

	s.write(filepath.Join(dir, "acceptance", "banned.spec.luau"), bannedSpec)
	if out, ok := s.run(s.main, s.zn, "promote-check", id); ok {
		t.Fatalf("zn promote-check passed a staged spec that names a banned variable:\n%s", out)
	}
	if err := os.Remove(filepath.Join(dir, "acceptance", "banned.spec.luau")); err != nil {
		t.Fatal(err)
	}

	s.write(filepath.Join(dir, "check.sh"), check+"check \"AC2: literal\" test -d \"$ZN_ROOT/.trackers/z-nile/issues/"+id+"/acceptance\"\n")
	if out, ok := s.run(s.main, s.zn, "check", id); ok || !strings.Contains(out, "$HERE") {
		t.Fatalf("zn check took a staged check.sh that names its own folder by literal path, or did not name $HERE:\n%s", out)
	}
}
