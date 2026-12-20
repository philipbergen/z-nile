package eval

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRule5_ParseArgsAndUsage(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	env := guardutil.Env{Stdout: &out, Stderr: &errOut, Stdin: strings.NewReader("")}

	if code := Run(context.Background(), env, []string{"--help"}); code != exitOK || !strings.Contains(out.String(), "usage: zn eval <target>") {
		t.Fatalf("--help got code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	bads := [][]string{
		{},
		{"demo", "extra"},
		{"demo", "--trials", "0"},
		{"demo", "--trials", "21"},
		{"demo", "--parallel", "9"},
		{"demo", "--model", "mega"},
		{"demo", "--model", "heavy", "--model", "heavy"},
		{"demo", "--relock"},
		{"demo", "--reason", "why"},
		{"demo", "--relock", "--reason", "why", "--trials", "1"},
		{"demo", "--set-baseline", "r.json", "--holdout"},
	}
	for _, args := range bads {
		out.Reset()
		errOut.Reset()
		if code := Run(context.Background(), env, args); code != exitUsage || !strings.Contains(errOut.String(), "usage: zn eval") {
			t.Fatalf("args %v: got code=%d err=%q", args, code, errOut.String())
		}
	}
}

func TestRule9_ResolveWorkRootCheckRun(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	repo := filepath.Join(root, ".cache", "fx", "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	// Inside a check run, unset work root refuses.
	env := guardutil.Env{RepoRoot: repo, Environ: []string{"HOME=" + root}}
	if _, err := resolveWorkRoot(context.Background(), env, true); err == nil || !strings.Contains(err.Error(), "ZN_EVAL_WORK_ROOT") {
		t.Fatalf("expected unset check-run work root refusal, got %v", err)
	}
	// Inside a check run, work root outside .cache refuses.
	env.Environ = []string{"ZN_EVAL_WORK_ROOT=" + filepath.Join(root, "outside")}
	if _, err := resolveWorkRoot(context.Background(), env, true); err == nil || !strings.Contains(err.Error(), "inside a check run") {
		t.Fatalf("expected outside-.cache refusal, got %v", err)
	}
	// Inside a check run, work root under outermost .cache succeeds.
	good := filepath.Join(root, ".cache", "work")
	env.Environ = []string{"ZN_EVAL_WORK_ROOT=" + good}
	got, err := resolveWorkRoot(context.Background(), env, true)
	if err != nil || got != good {
		t.Fatalf("expected %s, got %s err=%v", good, got, err)
	}
}
