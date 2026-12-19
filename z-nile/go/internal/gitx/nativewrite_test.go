package gitx_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/gitx"
)

// looseObjects lists a repository's loose objects with their file modes.
func looseObjects(t *testing.T, repo string) []string {
	t.Helper()
	var out []string
	objects := filepath.Join(repo, ".git", "objects")
	err := filepath.WalkDir(objects, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(objects, p)
		if len(rel) != 41 || rel[2] != '/' {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, rel+" "+info.Mode().String())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// The plumbing writes the native writer makes (blobs, trees, the verifying tree diff, commits, a ref) are git's: the
// same objects, ids, modes and refs as a twin repository where every write is git's own (f0643).
func TestNativeWritesAsGitDoes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t, "GIT_AUTHOR_DATE=1700000000 +0100", "GIT_COMMITTER_DATE=@1700000100 -0230")
	gitEnv := append(append([]string{}, env...), "GIT_TRACE=0") // the native writer declines: every write is git's
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	na, gi := filepath.Join(base, "native"), filepath.Join(base, "git")
	for _, d := range []string{na, gi} {
		gittest.Run(t, base, env, "init", "-q", "-b", "main", d)
	}
	both := func(what string, f func(dir string, env []string) (string, error)) string {
		t.Helper()
		got, gotErr := f(na, env)
		want, wantErr := f(gi, gitEnv)
		if got != want || (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("%s: native %q %v; git %q %v", what, got, gotErr, want, wantErr)
		}
		return got
	}

	both("one blob", func(d string, e []string) (string, error) { return gitx.HashObjectEnv(ctx, d, e, []byte("x\n")) })
	both("blobs", func(d string, e []string) (string, error) {
		oids, err := gitx.HashObjectsEnv(ctx, d, e, [][]byte{[]byte("a\n"), []byte("b\x00\r\n"), []byte("a\n"), {}})
		return strings.Join(oids, " "), err
	})
	if oids, ok := gitx.NativeBlobs(na, env, [][]byte{[]byte("x\n"), []byte("new\n")}); !ok || len(oids) != 2 {
		t.Fatalf("NativeBlobs declined: %v %v", oids, ok)
	}
	if err := os.WriteFile(filepath.Join(base, "new"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, gi, env, "hash-object", "-w", "--no-filters", filepath.Join(base, "new")) // keeps the stores alike

	t1 := both("a tree from nothing", func(d string, e []string) (string, error) {
		return gitx.BuildTreeEnv(ctx, d, e, "", []gitx.TreeChange{{Path: "a.txt", Content: []byte("a\n")},
			{Path: "d/e/f.txt", Content: []byte("f\n")}, {Path: "d/g.sh", Content: []byte("g\n"), Mode: "100755"},
			{Path: "d.txt", Content: []byte("d\n")}, {Path: "z", Content: []byte{}}})
	})
	t2 := both("a tree from a tree", func(d string, e []string) (string, error) {
		return gitx.BuildTreeEnv(ctx, d, e, t1, []gitx.TreeChange{{Path: "d/e/f.txt", Delete: true},
			{Path: "a.txt", Content: []byte("a2\n")}, {Path: "d/e2/h", Content: []byte("h\n")}})
	})
	both("the empty tree", func(d string, e []string) (string, error) {
		return gitx.BuildTreeEnv(ctx, d, e, t2, []gitx.TreeChange{{Path: "a.txt", Delete: true}, {Path: "d", Delete: true},
			{Path: "d.txt", Delete: true}, {Path: "z", Delete: true}})
	})
	for _, pair := range [][2]string{{t1, t2}, {t2, t1}, {"", t1}, {t1, "4b825dc642cb6eb9a060e54bf8d69288fbee4904"}} {
		got, ok := gitx.NativeTreeDiff(na, env, pair[0], pair[1])
		from := pair[0]
		if from == "" {
			from = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
		}
		want, _, err := gitx.RunEnv(ctx, gi, gitEnv, nil, "diff-tree", "-r", "--no-renames", "-z", "--name-only", from, pair[1])
		if !ok || err != nil || got != want {
			t.Errorf("tree diff %s %s: native %q %v; git %q %v", pair[0], pair[1], got, ok, want, err)
		}
	}
	blob := gittest.Run(t, gi, env, "rev-parse", t1+":a.txt")
	entries := [][3]string{{"100644", "a", blob}, {"160000", "m", "1111111111111111111111111111111111111111"}, {"40000", "t", t1}}
	oid, ok := gitx.NativeMktree(na, env, entries)
	var in strings.Builder
	for _, e := range entries {
		mode, typ := e[0], map[string]string{"100644": "blob", "160000": "commit", "40000": "tree"}[e[0]]
		if mode == "40000" {
			mode = "040000"
		}
		in.WriteString(mode + " " + typ + " " + e[2] + "\t" + e[1] + "\n")
	}
	if want, _, err := gitx.RunEnv(ctx, gi, gitEnv, []byte(in.String()), "mktree"); !ok || err != nil || oid != strings.TrimSpace(want) {
		t.Errorf("mktree: native %s %v; git %q %v", oid, ok, want, err)
	}
	if _, ok := gitx.NativeMktree(na, env, [][3]string{{"100644", "a", t1}}); ok {
		t.Error("NativeMktree wrote a tree whose blob entry names a tree; mktree refuses it")
	}

	c1 := both("a root commit", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, t1, nil, "one\n\nbody\n", gitx.CommitIdentity{})
	})
	who := gitx.CommitIdentity{AuthorName: "A B", AuthorEmail: "a@b.example", AuthorDate: "@1700000200 +0000",
		CommitterName: "C D", CommitterEmail: "c@d.example", CommitterDate: "1700000300 +1345"}
	c2 := both("a commit with overrides", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, t2, []string{c1}, "two", who)
	})
	both("a merge", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, t2, []string{c2, c1}, "merge\n", gitx.CommitIdentity{})
	})
	both("a tree from a commit", func(d string, e []string) (string, error) {
		return gitx.BuildTreeEnv(ctx, d, e, c2, []gitx.TreeChange{{Path: "n/o", Content: []byte("o\n")}})
	})
	// final-review-001 F3: inputs git normalizes (one parent named twice, upper-case object names, a -0000 zone) give
	// git's commit
	both("one parent named twice", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, t2, []string{c1, c1}, "twice\n", gitx.CommitIdentity{})
	})
	both("an upper-case tree", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, strings.ToUpper(t2), []string{c1}, "upper\n", gitx.CommitIdentity{})
	})
	both("an upper-case parent", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, t2, []string{strings.ToUpper(c1)}, "upper\n", gitx.CommitIdentity{})
	})
	both("a -0000 zone", func(d string, e []string) (string, error) {
		return gitx.CommitTreeParentsEnv(ctx, d, e, t2, []string{c1}, "zone\n", gitx.CommitIdentity{AuthorDate: "@1700000000 -0000"})
	})
	if _, ok := gitx.NativeCommit(na, env, t1, []string{c1}, "m\n", gitx.CommitIdentity{}); !ok {
		t.Error("NativeCommit declined a plain commit")
	}
	gittest.Run(t, gi, env, "commit-tree", t1, "-p", c1, "-m", "m")
	for _, odd := range []gitx.CommitIdentity{{AuthorName: " padded"}, {AuthorEmail: "x>y"}, {AuthorDate: "2023-11-14"},
		{CommitterDate: "1700000000 +2400"}, {AuthorDate: "17000000 +0000"}} {
		if _, ok := gitx.NativeCommit(na, env, t1, nil, "m\n", odd); ok {
			t.Errorf("NativeCommit wrote a commit for %+v, which git writes its own way", odd)
		}
	}

	refs := func(d string, e []string) (string, error) {
		out, _, err := gitx.RunEnv(ctx, d, e, nil, "for-each-ref", "--format=%(refname) %(objectname)")
		return out, err
	}
	update := func(ref, newOID, oldOID string) {
		t.Helper()
		both("update-ref "+ref+" "+newOID+" "+oldOID, func(d string, e []string) (string, error) {
			return "", gitx.UpdateRefEnv(ctx, d, e, ref, newOID, oldOID)
		})
		both("the refs after "+ref, refs)
	}
	update("refs/zn/state/x", c1, gitx.ZeroOID)
	update("refs/zn/state/x", c2, gitx.ZeroOID)
	update("refs/zn/state/x", c2, c2)
	update("refs/zn/state/x", c2, c1)
	update("refs/zn/state/x", c1, "")
	update("refs/zn/state/x/y", c1, "")
	update("refs/zn/state", c1, "")
	update("refs/heads/topic", c2, "")
	update("refs/zn/tree", t1, "")
	if !gitx.NativeUpdateRef(na, env, "refs/zn/n", c2, gitx.ZeroOID) {
		t.Error("NativeUpdateRef declined a new ref")
	}
	gittest.Run(t, gi, env, "update-ref", "refs/zn/n", c2, gitx.ZeroOID)
	if err := os.WriteFile(filepath.Join(na, ".git", "refs", "zn", "lock.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if gitx.NativeUpdateRef(na, env, "refs/zn/lock", c2, "") {
		t.Error("NativeUpdateRef wrote a ref whose lock another holds")
	}
	if err := os.Remove(filepath.Join(na, ".git", "refs", "zn", "lock.lock")); err != nil {
		t.Fatal(err)
	}
	if gitx.NativeUpdateRef(na, env, "refs/heads/main", c2, "") {
		t.Error("NativeUpdateRef wrote a branch, which git logs")
	}
	refDirs := func(d string, _ []string) (string, error) {
		var out []string
		err := filepath.WalkDir(filepath.Join(d, ".git", "refs"), func(p string, e os.DirEntry, err error) error {
			out = append(out, strings.TrimPrefix(p, d))
			return err
		})
		return strings.Join(out, "\n"), err
	}
	run := func(args ...string) {
		t.Helper()
		both(strings.Join(args, " "), func(d string, e []string) (string, error) {
			out, errOut, err := gitx.RunEnv(ctx, d, e, nil, args...)
			return out + errOut, err
		})
		both("the refs after "+strings.Join(args, " "), refs)
		both("the ref folders after "+strings.Join(args, " "), refDirs)
	}
	for _, name := range []string{"a/main", "a/other", "b/main", "c/main", "d/e/main"} {
		run("update-ref", "refs/zn-dispatch/run-"+name, c1)
	}
	run("update-ref", "-d", "refs/zn-dispatch/run-a/main")
	run("update-ref", "-d", "refs/zn-dispatch/run-a/other", c2)
	run("update-ref", "-d", "refs/zn-dispatch/run-a/other", c1)
	run("update-ref", "-d", "refs/zn-dispatch/run-d/e/main")
	if !gitx.DeleteRefs(na, env, []string{"refs/zn-dispatch/run-b/main", "refs/zn-dispatch/run-c/main"}) {
		t.Error("DeleteRefs declined two loose refs")
	}
	_, _, _ = gitx.RunEnv(ctx, gi, gitEnv, []byte("delete refs/zn-dispatch/run-b/main\ndelete refs/zn-dispatch/run-c/main\n"), "update-ref", "--stdin")
	both("the ref folders after a transaction", refDirs)
	if _, _, _, _, ok := gitx.NativeWrite(na, env, []string{"update-ref", "-d", "refs/zn/nothere"}); ok {
		t.Error("NativeWrite deleted a ref that is not there; git's answer is its own")
	}
	both("the refs at the end", refs)

	if got, want := looseObjects(t, na), looseObjects(t, gi); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the object stores differ:\nnative %v\ngit    %v", got, want)
	}
	gittest.Run(t, na, env, "fsck", "--strict", "--no-dangling")
}

// final-review-001 F4: native ref reads and deletes keep git's order against a concurrent `git pack-refs` (another
// worker's gc): a ref packed between two lookups of one repository is still found, a listing holds every ref when the
// refs are packed between its loose walk and its packed read, and a delete while packed-refs.lock is held is left to
// git and changes nothing.
func TestNativeRefsAgainstPackRefs(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := func(args ...string) string { return gittest.Run(t, dir, env, args...) }
	g("init", "-q", "-b", "main", ".")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g("add", "-A")
	g("commit", "-q", "-m", "one")
	head := g("rev-parse", "HEAD")
	g("update-ref", "refs/zn/a", head)
	g("update-ref", "refs/zn/b", head)

	lookup, list, ok := gitx.NativeRefLookup(dir, env)
	if !ok {
		t.Fatal("NativeRefLookup declined a plain repository")
	}
	if oid, found, okA := lookup("refs/zn/a"); !okA || !found || oid != head {
		t.Fatalf("refs/zn/a before packing: %q %v %v", oid, found, okA)
	}
	if _, found, okNo := lookup("refs/zn/nope"); !okNo || found { // packed-refs read (absent) and cached here
		t.Fatalf("refs/zn/nope: found %v ok %v", found, okNo)
	}
	g("pack-refs", "--all") // packs and removes the loose files
	if oid, found, okB := lookup("refs/zn/b"); okB && (!found || oid != head) {
		t.Errorf("refs/zn/b packed after the repository's first packed read: %q found %v", oid, found)
	}

	g("update-ref", "refs/zn/c", head)                                                             // loose again
	stop := gitx.AfterFirstRefRead(filepath.Join(dir, ".git"), func() { g("pack-refs", "--all") }) // between the two reads, whichever is first
	refs, okList := list()
	stop()
	if okList {
		for _, name := range []string{"refs/heads/main", "refs/zn/a", "refs/zn/b", "refs/zn/c"} {
			if refs[name] != head {
				t.Errorf("the listing made while the refs were packed lacks %s: %v", name, refs)
			}
		}
	}

	g("update-ref", "refs/zn/d", head)
	lock := filepath.Join(dir, ".git", "packed-refs.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, okDel := gitx.NativeWrite(dir, env, []string{"update-ref", "-d", "refs/zn/d"}); okDel {
		t.Error("NativeWrite deleted a ref while packed-refs.lock was held")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if got := g("rev-parse", "--verify", "-q", "refs/zn/d"); got != head {
		t.Errorf("refs/zn/d after the declined delete: %q", got)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git", "refs", "zn", "d.lock")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the declined delete left its ref lock: %v", err)
	}
	if _, _, _, _, okDel := gitx.NativeWrite(dir, env, []string{"update-ref", "-d", "refs/zn/d"}); !okDel {
		t.Error("NativeWrite declined a plain delete")
	}
	if _, err := os.Lstat(lock); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the delete left packed-refs.lock: %v", err)
	}
}
