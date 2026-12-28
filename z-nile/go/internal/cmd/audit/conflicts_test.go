package audit

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"znile/internal/cmd/conflicts"
	"znile/internal/cmd/query"
)

func TestRunConflictsInGitAndNonGit(t *testing.T) {
	t.Parallel()
	// Non-git minimal tree skips conflict scanning cleanly.
	plain := makeMinimalTree(t)
	writeFile(t, plain+"/.trackers/z-nile/issues/c0010/bad.md", "<<<<<<< HEAD\nours\n>>>>>>> theirs\n")
	if probs := RunConflicts(context.Background(), plain, nil); len(probs) != 0 {
		t.Fatalf("expected no conflict problems in non-git tree, got %+v", probs)
	}

	// Git repo reports committed whole conflict as error conflict-markers.
	dir := makeMinimalTree(t)
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE":
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit("init", "-q", "-b", "main")
	runGit("config", "user.email", "audit-conflicts@example.invalid")
	runGit("config", "user.name", "Audit Conflicts")
	writeFile(t, dir+"/.trackers/z-nile/issues/c0010/bad.md", "one\ntwo\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> other\n")
	runGit("add", ".")
	runGit("commit", "-q", "-m", "commit conflict")

	probs := RunConflicts(context.Background(), dir, env)
	if len(probs) != 1 {
		t.Fatalf("expected 1 conflict problem, got %+v", probs)
	}
	p := probs[0]
	if p.Level != "error" || p.Code != "conflict-markers" || p.Path != ".trackers/z-nile/issues/c0010/bad.md" {
		t.Fatalf("unexpected problem: %+v", p)
	}
	if !strings.Contains(p.Message, "line 3") || !strings.Contains(p.Message, conflicts.Recovery) {
		t.Fatalf("unexpected message: %q", p.Message)
	}

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Env:    env,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 || !strings.Contains(out.String(), "error conflict-markers .trackers/z-nile/issues/c0010/bad.md") {
		t.Fatalf("audit.Run exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}
