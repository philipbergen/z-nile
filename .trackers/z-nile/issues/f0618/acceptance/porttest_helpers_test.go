// f0618: the helpers every f0618 porttest probe shares. SEQUESTERED. check.sh copies z-nile/go into .cache and
// puts this file and the probes into the copy's internal/porttest, so they drive the zn built from this tree in
// porttest's fixtures (a bare origin, a main checkout, a second clone, a fake gh and fake model CLIs) under
// <checkout>/.cache/port.
package porttest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// f18Fx is a fresh porttest fixture for one f0618 case, driving the zn built from this tree.
func f18Fx(t *testing.T, name string) *fx { return newFx(t, portCase{name: "f0618/" + name}, "") }

// f18Zn runs one command and returns its exit code and the record of it.
func f18Zn(f *fx, s step) (int, string) {
	before := f.out.Len()
	code := f.zn(s)
	return code, f.out.String()[before:]
}

// f18Show is a file of rev in the fixture's origin, and whether it is there.
func f18Show(f *fx, rev, path string) (string, bool) {
	cmd := exec.Command(portGit(f.t), "show", rev+":"+path)
	cmd.Dir, cmd.Env = f.origin, f.env(nil)
	out, err := cmd.Output()
	return string(out), err == nil
}

// f18Ref is where ref points in dir, "" when it is absent.
func f18Ref(f *fx, dir, ref string) string {
	cmd := exec.Command(portGit(f.t), "rev-parse", "-q", "--verify", ref)
	cmd.Dir, cmd.Env = dir, f.env(nil)
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

// f18Expect stops the case with the record so far when cond is false.
func f18Expect(f *fx, cond bool, format string, args ...any) {
	f.t.Helper()
	if !cond {
		f.t.Fatalf(format+"\n--- record\n%s", append(args, f.out.String())...)
	}
}

// f18NoWorktree fails when what made a worktree, or left the main checkout dirty or behind origin's main.
func f18NoWorktree(f *fx, what string) {
	f.t.Helper()
	if ents, err := os.ReadDir(filepath.Join(f.main, ".worktree")); err == nil && len(ents) > 0 {
		names := []string{}
		for _, e := range ents {
			names = append(names, e.Name())
		}
		f18Expect(f, false, "%s made .worktree/%v", what, names)
	}
	list := f.git(f.main, "worktree", "list", "--porcelain")
	f18Expect(f, strings.Count(list, "worktree ") == 1, "%s grew git worktree list:\n%s", what, list)
	st := f.git(f.main, "status", "--porcelain", "--untracked-files=all")
	f18Expect(f, st == "", "%s left the main checkout dirty:\n%s", what, st)
}

// f18Current fails when the main checkout does not stand on origin's main.
func f18Current(f *fx, what string) {
	f.t.Helper()
	head, main := f.git(f.main, "rev-parse", "HEAD"), f.git(f.origin, "rev-parse", "main")
	f18Expect(f, head == main, "%s left the main checkout at %s, origin's main is %s", what, head, main)
}
