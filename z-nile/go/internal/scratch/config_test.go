package scratch_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/scratch"
)

func mapEnv(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestConfigPath(t *testing.T) {
	t.Parallel()
	if got := scratch.ConfigPath(mapEnv(map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/home/u"})); got != "/xdg/zn/config.toml" {
		t.Fatalf("XDG_CONFIG_HOME: got %q", got)
	}
	if got := scratch.ConfigPath(mapEnv(map[string]string{"HOME": "/home/u"})); got != "/home/u/.config/zn/config.toml" {
		t.Fatalf("HOME fallback: got %q", got)
	}
	if got := scratch.ConfigPath(mapEnv(map[string]string{})); got != "" {
		t.Fatalf("empty env: got %q, want empty", got)
	}
}

func TestParseConfig(t *testing.T) {
	t.Parallel()
	valid := []struct {
		name string
		text string
		want string
	}{
		{"empty", "", ""},
		{"comments only", "# hello\n\n  # world\n", ""},
		{"double quoted", "# header\n[scratch]\ndir = \"/Volumes/zn-scratch\" # inline\n", "/Volumes/zn-scratch"},
		{"single quoted", "[scratch] # sec\ndir = '/Volumes/zn-scratch'\n", "/Volumes/zn-scratch"},
		{"empty dir", "[scratch]\ndir = \"\"\n", ""},
		{"crlf", "[scratch]\r\ndir = \"/tmp/s\"\r\n", "/tmp/s"},
		{"valid escapes", "[scratch]\ndir = \"/tmp/a\\\\b\\\"c\"\n", `/tmp/a\b"c`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := scratch.ParseConfig(tc.text, "/cfg/config.toml")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Dir != tc.want {
				t.Fatalf("Dir = %q, want %q", cfg.Dir, tc.want)
			}
		})
	}

	invalid := []struct {
		name    string
		text    string
		wantSub string
	}{
		{"unknown section", "[other]\ndir = \"/tmp\"\n", ":1:"},
		{"key before section", "dir = \"/tmp\"\n", ":1:"},
		{"unknown key", "[scratch]\nfoo = \"bar\"\n", ":2:"},
		{"duplicate dir", "[scratch]\ndir = \"/a\"\ndir = \"/b\"\n", ":3:"},
		{"unquoted value", "[scratch]\ndir = /tmp\n", ":2:"},
		{"unclosed double quote", "[scratch]\ndir = \"/tmp\n", ":2:"},
		{"unclosed single quote", "[scratch]\ndir = '/tmp\n", ":2:"},
		{"trailing garbage", "[scratch]\ndir = \"/tmp\" extra\n", ":2:"},
		{"malformed section", "[scratch\n", ":1:"},
		{"hex escape rejected", "[scratch]\ndir = \"/tmp/\\x41\"\n", ":2:"},
		{"unicode escape rejected", "[scratch]\ndir = \"/tmp/\\u0041\"\n", ":2:"},
		{"backspace escape rejected", "[scratch]\ndir = \"/tmp/\\b\"\n", ":2:"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := scratch.ParseConfig(tc.text, "/cfg/config.toml")
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if !strings.Contains(err.Error(), "/cfg/config.toml") || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("err = %q, want path and %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestLoadWriteAndResolveDir(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	xdg := filepath.Join(base, "xdg")
	home := filepath.Join(base, "home")

	// Missing config -> unset, no error.
	dir, src, err := scratch.ResolveDir(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg, "HOME": home}))
	if err != nil || dir != "" || src != "unset" {
		t.Fatalf("missing: dir=%q src=%q err=%v", dir, src, err)
	}

	// WriteConfig + LoadConfig roundtrip.
	written, err := scratch.WriteConfig(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg}), scratch.Config{Dir: "/Volumes/zn-scratch"})
	if err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}
	if written != filepath.Join(xdg, "zn", "config.toml") {
		t.Fatalf("written = %q", written)
	}
	cfg, _, err := scratch.LoadConfig(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg}))
	if err != nil || cfg.Dir != "/Volumes/zn-scratch" {
		t.Fatalf("LoadConfig: cfg=%+v err=%v", cfg, err)
	}

	// Precedence R5:
	// 1. config fallback
	dir, src, err = scratch.ResolveDir(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg}))
	if err != nil || dir != "/Volumes/zn-scratch" || src != "config" {
		t.Fatalf("config fallback: dir=%q src=%q err=%v", dir, src, err)
	}
	// 2. ZN_SCRATCH_DIR non-empty overrides config
	dir, src, err = scratch.ResolveDir(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg, "ZN_SCRATCH_DIR": "/env/scratch"}))
	if err != nil || dir != "/env/scratch" || src != "env" {
		t.Fatalf("env override: dir=%q src=%q err=%v", dir, src, err)
	}
	// 3. ZN_SCRATCH_DIR="" explicitly disables config
	dir, src, err = scratch.ResolveDir(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg, "ZN_SCRATCH_DIR": ""}))
	if err != nil || dir != "" || src != "unset" {
		t.Fatalf("empty env disable: dir=%q src=%q err=%v", dir, src, err)
	}
	// 4. PICKMAN_TEST_JAIL skips config
	dir, src, err = scratch.ResolveDir(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg, "PICKMAN_TEST_JAIL": "sandbox-exec"}))
	if err != nil || dir != "" || src != "unset" {
		t.Fatalf("PICKMAN_TEST_JAIL: dir=%q src=%q err=%v", dir, src, err)
	}
	// 5. PICKMAN_FENCE_SPECS=1 skips config
	dir, src, err = scratch.ResolveDir(mapEnv(map[string]string{"XDG_CONFIG_HOME": xdg, "PICKMAN_FENCE_SPECS": "1"}))
	if err != nil || dir != "" || src != "unset" {
		t.Fatalf("PICKMAN_FENCE_SPECS: dir=%q src=%q err=%v", dir, src, err)
	}

	// Symlinked config.toml refused by LoadConfig and WriteConfig.
	symXDG := filepath.Join(base, "sym-xdg")
	if err := os.MkdirAll(filepath.Join(symXDG, "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(written, filepath.Join(symXDG, "zn", "config.toml")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := scratch.LoadConfig(mapEnv(map[string]string{"XDG_CONFIG_HOME": symXDG})); err == nil {
		t.Fatal("LoadConfig should refuse symlinked config.toml")
	}
	if _, err := scratch.WriteConfig(mapEnv(map[string]string{"XDG_CONFIG_HOME": symXDG}), scratch.Config{Dir: "/tmp"}); err == nil {
		t.Fatal("WriteConfig should refuse symlinked config.toml")
	}

	// Symlinked zn/ directory refused by LoadConfig and WriteConfig.
	symDirXDG := filepath.Join(base, "sym-dir-xdg")
	if err := os.MkdirAll(symDirXDG, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(xdg, "zn"), filepath.Join(symDirXDG, "zn")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := scratch.LoadConfig(mapEnv(map[string]string{"XDG_CONFIG_HOME": symDirXDG})); err == nil {
		t.Fatal("LoadConfig should refuse symlinked zn dir")
	}
	if _, err := scratch.WriteConfig(mapEnv(map[string]string{"XDG_CONFIG_HOME": symDirXDG}), scratch.Config{Dir: "/tmp"}); err == nil {
		t.Fatal("WriteConfig should refuse symlinked zn dir")
	}
}
