package kzone

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFlagsAndOutput(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	zp := filepath.Join(bin, "zprint")
	if err := os.WriteFile(zp, []byte("#!/bin/sh\necho \"data.kalloc.1024 1024 0K 0K 0 0 5500000 0K 0\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin}

	// --help exits 0 with usage on stdout.
	var out, errBuf bytes.Buffer
	if code := Run(context.Background(), []string{"--help"}, Options{Environ: env, Stdout: &out, Stderr: &errBuf}); code != 0 || !strings.Contains(out.String(), "usage: zn kzone") {
		t.Fatalf("--help code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Conflicting flags exit 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"--json", "--guard"}, Options{Environ: env, Stdout: &out, Stderr: &errBuf}); code != 2 || errBuf.Len() == 0 {
		t.Fatalf("--json --guard code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Unknown flag exits 2.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"--bogus"}, Options{Environ: env, Stdout: &out, Stderr: &errBuf}); code != 2 || errBuf.Len() == 0 {
		t.Fatalf("--bogus code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// --json emits valid JSON status.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"--json"}, Options{Environ: env, Stdout: &out, Stderr: &errBuf}); code != 0 || errBuf.Len() != 0 {
		t.Fatalf("--json code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["state"] != "warn" {
		t.Fatalf("--json invalid: %q err=%v", out.String(), err)
	}

	// --guard warns on stderr, exits 0.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), []string{"--guard"}, Options{Environ: env, Stdout: &out, Stderr: &errBuf}); code != 0 || out.Len() != 0 || !strings.Contains(errBuf.String(), "a reboot is due") {
		t.Fatalf("--guard warn code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// --guard refuses on stderr, exits 1.
	out.Reset()
	errBuf.Reset()
	refEnv := []string{"PATH=" + bin, "ZN_KZONE_REFUSE=5500000"}
	if code := Run(context.Background(), []string{"--guard"}, Options{Environ: refEnv, Stdout: &out, Stderr: &errBuf}); code != 1 || out.Len() != 0 || !strings.Contains(errBuf.String(), "not started") {
		t.Fatalf("--guard refuse code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Default prints single line on stdout.
	out.Reset()
	errBuf.Reset()
	if code := Run(context.Background(), nil, Options{Environ: env, Stdout: &out, Stderr: &errBuf}); code != 0 || !strings.Contains(out.String(), "data.kalloc.1024: 5500000 (warn 5000000, refuse 10000000)") {
		t.Fatalf("default code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
