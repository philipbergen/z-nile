package c0895_acceptance_test

// Black-box acceptance test for c0895 (one test for AC1):
// copies z-nile/go and z-nile/tests/acceptance/f0619/fixture_test.go into a scratch directory
// under t.TempDir() and runs a probe against the real startDaemon function with a fake znlive
// binary that records the ZN_HEAVY_TEST_SLOTS value passed to `znlive serve`.

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(filepath.Dir(goModuleRoot(t)))
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copyDir(%s, %s): %v", src, dst, err)
	}
}

const fakeZnLiveScript = `#!/usr/bin/env bash
set -euo pipefail
op="${1:-}"
shift || true
dir=""
while (($# > 0)); do
  if [[ "$1" == "--dir" ]]; then
    dir="${2:-}"
    shift 2
  else
    shift
  fi
done
case "$op" in
  serve)
    mkdir -p "$dir"
    if [[ -n "${ZN_C0895_CAPTURE:-}" ]]; then
      printf '%s\n' "${ZN_HEAVY_TEST_SLOTS-<UNSET>}" > "$ZN_C0895_CAPTURE"
    fi
    : > "$dir/ready"
    trap 'exit 0' TERM INT
    for _ in $(seq 1 600); do
      [[ -f "$dir/stop" ]] && exit 0
      sleep 0.05
    done
    exit 1
    ;;
  status)
    [[ -f "$dir/ready" ]]
    ;;
  shutdown)
    mkdir -p "$dir"
    : > "$dir/stop"
    exit 0
    ;;
  *)
    exit 0
    ;;
esac
`

const probeTestSrc = `package f0619accept

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestC0895Probe(t *testing.T) {
	cases := []struct {
		name     string
		rootMain bool
		outer    string
		env      []string
		want     string
	}{
		{name: "default_nil_env", rootMain: true, env: nil, want: "4"},
		{name: "default_overrides_inherited_env", rootMain: true, outer: "9", env: nil, want: "4"},
		{name: "default_with_empty_root_and_other_env", rootMain: false, env: []string{"ZN_LIVE_ROOT=unused"}, want: "4"},
		{name: "caller_override_1", rootMain: true, env: []string{"ZN_HEAVY_TEST_SLOTS=1"}, want: "1"},
		{name: "caller_override_2", rootMain: true, env: []string{"ZN_HEAVY_TEST_SLOTS=2"}, want: "2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capFile := filepath.Join(t.TempDir(), "slots.txt")
			t.Setenv("ZN_C0895_CAPTURE", capFile)
			if tc.outer != "" {
				t.Setenv("ZN_HEAVY_TEST_SLOTS", tc.outer)
			}
			f := newFixture(t)
			root := ""
			if tc.rootMain {
				root = f.main
			}
			_ = f.startDaemon(root, tc.env)
			raw, err := os.ReadFile(capFile)
			if err != nil {
				t.Fatalf("read captured ZN_HEAVY_TEST_SLOTS: %v", err)
			}
			got := strings.TrimSpace(string(raw))
			if got != tc.want {
				t.Fatalf("startDaemon passed ZN_HEAVY_TEST_SLOTS=%q, want %q", got, tc.want)
			}
		})
	}
}
`

// AC1: startDaemon in z-nile/tests/acceptance/f0619/fixture_test.go sets ZN_HEAVY_TEST_SLOTS=4
// by default (including over inherited values and unrelated env entries) before applying caller
// env overrides, so explicit caller values win.
func TestC0895AC1StartDaemonSetsHeavyTestSlotsWithOverride(t *testing.T) {
	scratch := t.TempDir()
	goScratch := filepath.Join(scratch, "go")
	copyDir(t, goModuleRoot(t), goScratch)

	fixtureDir := os.Getenv("ZN_C0895_FIXTURE_DIR")
	if fixtureDir == "" {
		fixtureDir = filepath.Join(repoRoot(t), "z-nile", "tests", "acceptance", "f0619")
	}
	rawFixture, err := os.ReadFile(filepath.Join(fixtureDir, "fixture_test.go"))
	if err != nil {
		t.Fatalf("read fixture_test.go: %v", err)
	}

	pkgDir := filepath.Join(goScratch, "internal", "f0619accept")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "fixture_test.go"), rawFixture, 0o644); err != nil {
		t.Fatal(err)
	}
	// fixture_test.go references forbiddenForDaemon and subcommand defined in ac1_landing_test.go.
	ac1Path := filepath.Join(repoRoot(t), "z-nile", "tests", "acceptance", "f0619", "ac1_landing_test.go")
	rawAC1, err := os.ReadFile(ac1Path)
	if err != nil {
		t.Fatalf("read ac1_landing_test.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "ac1_landing_test.go"), rawAC1, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "c0895_probe_test.go"), []byte(probeTestSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	fakeBin := filepath.Join(scratch, "fake-znlive")
	if err := os.WriteFile(fakeBin, []byte(fakeZnLiveScript), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "test", "-count=1", "-timeout", "120s", "-v", "-run", "^TestC0895Probe$", "./internal/f0619accept")
	cmd.Dir = goScratch
	cmd.Env = append(os.Environ(), "F0619_ZNLIVE="+fakeBin, "GOTELEMETRY=off")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("startDaemon probe failed: %v\n%s", err, out.String())
	}
}
