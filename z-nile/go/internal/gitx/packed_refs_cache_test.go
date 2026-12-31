package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPackedRefsCacheHitAndInvalidation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := os.Environ()
	gitBin, err := LookGitInEnv(dir, env)
	if err != nil {
		t.Fatal(err)
	}
	gitRun := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun("init", "-q", "-b", "main")
	gitRun("add", "a.txt")
	gitRun("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	gitRun("pack-refs", "--all")
	oid1 := gitRun("rev-parse", "refs/heads/main")

	r1, ok := openNative(dir, "")
	if !ok {
		t.Fatal("openNative r1 failed")
	}
	m1, ok1 := r1.packedRefs()
	if !ok1 || m1["refs/heads/main"] != oid1 {
		t.Fatalf("r1.packedRefs: ok=%v got=%q want=%q", ok1, m1["refs/heads/main"], oid1)
	}

	r2, ok := openNative(dir, "")
	if !ok {
		t.Fatal("openNative r2 failed")
	}
	m2, ok2 := r2.packedRefs()
	if !ok2 || m2["refs/heads/main"] != oid1 {
		t.Fatalf("r2.packedRefs: ok=%v got=%q want=%q", ok2, m2["refs/heads/main"], oid1)
	}
	if reflect.ValueOf(m1).Pointer() != reflect.ValueOf(m2).Pointer() {
		t.Fatal("expected packedRefsCache hit to reuse the same map across openNative instances")
	}

	// Update main and rewrite packed-refs; next openNative must invalidate and see oid2.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun("add", "a.txt")
	gitRun("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "two")
	gitRun("pack-refs", "--all")
	oid2 := gitRun("rev-parse", "refs/heads/main")
	if oid2 == oid1 {
		t.Fatal("expected second commit OID to differ")
	}

	r3, ok := openNative(dir, "")
	if !ok {
		t.Fatal("openNative r3 failed")
	}
	m3, ok3 := r3.packedRefs()
	if !ok3 || m3["refs/heads/main"] != oid2 {
		t.Fatalf("r3.packedRefs after pack-refs rewrite: ok=%v got=%q want=%q", ok3, m3["refs/heads/main"], oid2)
	}
	if reflect.ValueOf(m1).Pointer() == reflect.ValueOf(m3).Pointer() {
		t.Fatal("expected packedRefsCache invalidation after packed-refs rewrite")
	}
}
