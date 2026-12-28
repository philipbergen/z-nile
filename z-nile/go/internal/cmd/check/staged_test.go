package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/stateutil"
)

func TestOwnFolderRefusesALiteralPath(t *testing.T) {
	t.Parallel()
	dir := ".trackers/z-nile/issues/c0663"
	for _, text := range []string{
		`test -d "$ZN_ROOT/.trackers/z-nile/issues/c0663/acceptance"`,
		`ls .trackers/z-nile/issues/c0663`,
		`cat '.trackers/z-nile/issues/c0663'`,
	} {
		err := ownFolder(text, dir)
		if err == nil || !strings.Contains(err.Error(), "$HERE") {
			t.Errorf("ownFolder(%q) = %v, want a refusal naming $HERE", text, err)
		}
	}
	for _, text := range []string{`A="$HERE/acceptance"`, `ls .trackers/z-nile/issues/c06630/x`} {
		if err := ownFolder(text, dir); err != nil {
			t.Errorf("ownFolder(%q) = %v, want none", text, err)
		}
	}
}

func TestStagedScriptSwapsTheBootstrapOnce(t *testing.T) {
	t.Parallel()
	text := "#!/usr/bin/env bash\n" + bootstrap + "\ncheck \"AC1\" true\n"
	got, err := stagedScript(text, "check.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, bootstrap) || strings.Count(got, stagedBootstrap) != 1 {
		t.Fatalf("stagedScript = %q", got)
	}
	for _, bad := range []string{"#!/usr/bin/env bash\n", text + bootstrap + "\n"} {
		if _, err := stagedScript(bad, "check.sh"); err == nil {
			t.Errorf("stagedScript(%q) took a check.sh without its bootstrap line exactly once", bad)
		}
	}
}

func TestOverlayLeavesTheStagedCopyOut(t *testing.T) {
	t.Parallel()
	from, dest := t.TempDir(), filepath.Join(t.TempDir(), "item")
	for name, body := range map[string]string{"check.sh": "a", ".check-staged.sh": "b", "acceptance/x.spec.luau": "c"} {
		p := filepath.Join(from, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := overlay(from, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, ".check-staged.sh")); !os.IsNotExist(err) {
		t.Errorf("overlay copied the stage's own .check-staged.sh: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(dest, "acceptance", "x.spec.luau")); err != nil || string(raw) != "c" {
		t.Errorf("overlay lost acceptance/x.spec.luau: %q %v", raw, err)
	}
	if err := os.Symlink(filepath.Join(from, "check.sh"), filepath.Join(from, "link")); err != nil {
		t.Fatal(err)
	}
	if err := overlay(from, dest); err == nil {
		t.Error("overlay copied a symlink")
	}
}

func TestTypedefsSetUpOnlyWhenMissing(t *testing.T) {
	t.Parallel()
	home, scratch := t.TempDir(), t.TempDir()
	var calls []string
	run := func(_ context.Context, dir string, env []string, args ...string) (string, error) {
		calls = append(calls, dir+" "+strings.Join(args, " "))
		if len(args) > 0 && args[0] == "setup" {
			if !slices.Contains(env, "HOME="+home) {
				t.Errorf("lune setup ran without the command's HOME: %v", env)
			}
			return "", os.MkdirAll(filepath.Join(home, ".lune", ".typedefs", "0.10.5"), 0o755)
		}
		return "lune 0.10.5\n", nil
	}
	environ := []string{"HOME=" + home}
	if err := luneTypedefs(context.Background(), environ, scratch, run); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1] != scratch+" setup" {
		t.Fatalf("a missing typedefs folder ran %q, want --version then setup in the scratch folder", calls)
	}
	calls = nil
	if err := luneTypedefs(context.Background(), environ, scratch, run); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("a present typedefs folder ran %q, want --version only", calls)
	}
	bad := func(context.Context, string, []string, ...string) (string, error) { return "nonsense", nil }
	if err := luneTypedefs(context.Background(), []string{"HOME=" + t.TempDir()}, scratch, bad); err == nil {
		t.Error("an unreadable lune --version passed")
	}
	failing := func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
		if args[0] == "setup" {
			return "", errors.New("no setup")
		}
		return "lune 0.10.5\n", nil
	}
	if err := luneTypedefs(context.Background(), []string{"HOME=" + t.TempDir()}, scratch, failing); err == nil {
		t.Error("a failed lune setup passed")
	}
}

func TestPromoteTempDirUsesCacheTmp(t *testing.T) {
	t.Parallel()
	mainRoot := t.TempDir()
	dir, err := promoteTempDir(stateutil.Staged{Main: mainRoot}, "c0182")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	wantParent := filepath.Join(mainRoot, ".cache", ".tmp")
	if filepath.Dir(dir) != wantParent {
		t.Fatalf("promoteTempDir parent = %q, want %q", filepath.Dir(dir), wantParent)
	}
	if !strings.HasPrefix(filepath.Base(dir), "zn-promote-check-c0182-") {
		t.Fatalf("promoteTempDir base = %q, want zn-promote-check-c0182-*", filepath.Base(dir))
	}
}

func TestWithoutOverlappingScratch(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	repo := filepath.Join(base, "tmp", "zn-promote-check-c0182-1", "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(base, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=/tmp/h", "ZN_SCRATCH_DIR=" + base}
	got := withoutOverlappingScratch(env, repo)
	if slices.Contains(got, "ZN_SCRATCH_DIR="+base) {
		t.Fatalf("expected overlapping ZN_SCRATCH_DIR to be stripped, got %v", got)
	}
	if !slices.Contains(got, "HOME=/tmp/h") {
		t.Fatalf("expected unrelated env var to be kept, got %v", got)
	}
	envOther := []string{"HOME=/tmp/h", "ZN_SCRATCH_DIR=" + other}
	gotOther := withoutOverlappingScratch(envOther, repo)
	if !slices.Contains(gotOther, "ZN_SCRATCH_DIR="+other) {
		t.Fatalf("expected non-overlapping ZN_SCRATCH_DIR to be kept, got %v", gotOther)
	}
}
