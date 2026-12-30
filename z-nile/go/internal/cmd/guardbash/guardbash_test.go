package guardbash

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRunReadsTheCheckoutItIsTold(t *testing.T) {
	t.Parallel()
	checkout := t.TempDir()
	if err := os.MkdirAll(filepath.Join(checkout, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "retired = []\n\n[[project]]\nname = \"snake\"\nroot = \".trackers/snake\"\n"
	if err := os.WriteFile(filepath.Join(checkout, "z-nile", "projects.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	call := func(command, cwd string) string {
		return `{"tool_name":"Bash","cwd":"` + cwd + `","tool_input":{"command":"` + command + `"}}`
	}
	for name, c := range map[string]struct {
		stdin, checkout string
		code            int
		says            string
	}{
		"a registered home's runner passes":       {call("lune run snake/tests/run", checkout), checkout, 0, ""},
		"the same from another folder is refused": {call("lune run snake/tests/run", "/tmp"), checkout, 2, "Run it as `" + checkout + "/zn run"},
		"without a checkout the home is unknown":  {call("lune run snake/tests/run", checkout), "", 2, "Run it as `zn run"},
		"a call with no command passes":           {`{"tool_name":"Bash","tool_input":{}}`, checkout, 0, ""},
		"an empty stdin passes":                   {"", checkout, 0, ""},
		"a list passes":                           {"[1]", checkout, 0, ""},
	} {
		var out, errOut bytes.Buffer
		env := guardutil.Env{Stdin: strings.NewReader(c.stdin), Stdout: &out, Stderr: &errOut, Environ: []string{"ZN_CHECKOUT=" + c.checkout}}
		code := Run(context.Background(), env, nil)
		if code != c.code || out.Len() != 0 || !strings.Contains(errOut.String(), c.says) || (c.says == "" && errOut.Len() != 0) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out.String(), errOut.String())
		}
	}
}

func TestBareZnApproveRefusedAndWaitAllowed(t *testing.T) {
	t.Parallel()
	checkout := t.TempDir()
	call := func(command string) string {
		return `{"tool_name":"Bash","cwd":"` + checkout + `","tool_input":{"command":"` + command + `"}}`
	}
	var out, errOut bytes.Buffer
	env := guardutil.Env{Stdin: strings.NewReader(call("zn approve c0010")), Stdout: &out, Stderr: &errOut, Environ: []string{"ZN_CHECKOUT=" + checkout}}
	if code := Run(context.Background(), env, nil); code != 2 {
		t.Fatalf("expected bare zn approve refused (exit 2), got %d stderr=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	env = guardutil.Env{Stdin: strings.NewReader(call("zn approve --wait --until 9999999999 c0010")), Stdout: &out, Stderr: &errOut, Environ: []string{"ZN_CHECKOUT=" + checkout}}
	if code := Run(context.Background(), env, nil); code != 0 {
		t.Fatalf("expected bare zn approve --wait allowed (exit 0), got %d stderr=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	env = guardutil.Env{Stdin: strings.NewReader(call("zn approve --dry-run c0010")), Stdout: &out, Stderr: &errOut, Environ: []string{"ZN_CHECKOUT=" + checkout}}
	if code := Run(context.Background(), env, nil); code != 0 {
		t.Fatalf("expected bare zn approve --dry-run allowed (exit 0), got %d stderr=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	env = guardutil.Env{Stdin: strings.NewReader(call("zn approve --dry-run --publish c0010")), Stdout: &out, Stderr: &errOut, Environ: []string{"ZN_CHECKOUT=" + checkout}}
	if code := Run(context.Background(), env, nil); code != 2 {
		t.Fatalf("expected zn approve --dry-run --publish refused (exit 2), got %d stderr=%q", code, errOut.String())
	}
}
