package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
