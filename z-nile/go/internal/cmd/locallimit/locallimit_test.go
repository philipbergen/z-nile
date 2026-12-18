package locallimit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestLocalLimitCount(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"":                                 0,
		"local a = 1\nlocal\tb = 2\n":      2,
		"  local a = 1\n\tlocal b = 2\n":   0, // only column 0 takes a register of the file's own function
		"locals = 1\nlocal_x = 2\nlocal":   0,
		"x = 1\nlocal function f() end\n":  1,
		"local a = 1\r\nlocal b = 2\r\n":   2,
		"-- local a\nreturn 'local x = 1'": 0,
	} {
		if got := Count(text); got != want {
			t.Errorf("Count(%q) = %d, want %d", text, got, want)
		}
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "lib", "m.luau"), []byte(strings.Repeat("local a = 1\n", 3)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{"--dir", "lib", "--max", "3"}, 0, ""}, // the limit itself is allowed, and --dir is the caller's folder
		{[]string{"--dir", "lib", "--max", "2"}, 1, "lib/m.luau: 3 lines start with local (limit 2)\n"},
		{[]string{"--dir", "lib", "--max", "0"}, 2, "local-limit: bad --max value: 0\n"},
		{[]string{"--dir", "lib", "--max", "+2"}, 2, "local-limit: bad --max value: +2\n"},
		{[]string{"--max"}, 2, "local-limit: missing value for --max\n"},
		{[]string{"--dir", "none"}, 2, "local-limit: no .luau files under none\n"},
		{[]string{"--dir", "lib/m.luau"}, 2, "local-limit: no .luau files under lib/m.luau\n"},
		{[]string{"--dir", "empty"}, 2, "local-limit: no .luau files under empty\n"},
	} {
		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: root, RelCwd: "sub", Environ: []string{}, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut}
		if code := Run(context.Background(), env, c.args); code != c.code || errOut.String() != c.says || out.Len() > 0 {
			t.Errorf("local-limit %v: exit %d, stderr %q, stdout %q; want %d, %q", c.args, code, errOut.String(), out.String(), c.code, c.says)
		}
	}
}
