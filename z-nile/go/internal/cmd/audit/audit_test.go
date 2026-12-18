package audit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeMinimalTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "z-nile/projects.toml"), `[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`)
	writeFile(t, filepath.Join(dir, ".trackers/next"), "issue 100 clear-sky\nraft 100 clear-sky\n")
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md"), `---
id: c0010
type: chore
slug: ok-item
status: new
---
# ok
`)
	return dir
}

func TestAuditCleanAndBroken(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("clean audit exit %d, stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "audit: 0 errors, 0 warnings" {
		t.Fatalf("unexpected stdout: %q", out.String())
	}

	// Break c0010 by removing slug and adding unhonoured shipped: no.
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md"), `---
id: c0010
type: defect
status: new
shipped: no
fixes: [c9999]
---
# broken
`)
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Env:    []string{"ZN_ABSOLUTE_PATHS=1", "PATH=" + os.Getenv("PATH")},
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("broken audit exit %d, want 1; stdout=%q", code, out.String())
	}
	got := out.String()
	for _, want := range []string{"no-slug", "unhonoured-shipped", "unknown-fixes", dir + "/.trackers/z-nile/issues/c0010:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in stdout:\n%s", want, got)
		}
	}
}

func TestProvenanceAndReworkRules(t *testing.T) {
	t.Parallel()
	good := "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | approved | human:phil | design=0123456789ab |\n"
	if probs := ProvenanceProblems(".trackers/z-nile/issues/c0010/provenance.md", good); len(probs) != 0 {
		t.Fatalf("expected no provenance problems, got %v", probs)
	}
	badHeader := "# Provenance: c0011\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	if probs := ProvenanceProblems(".trackers/z-nile/issues/c0010/provenance.md", badHeader); len(probs) != 1 {
		t.Fatalf("expected header mismatch, got %v", probs)
	}

	fm := map[string]string{"shipped": "no"}
	fenced := "```\nRuled (user, 2026-01-01), shipped: no: \"never shipped\"\n```\n"
	if IsRuled(fm, fenced) {
		t.Fatalf("fenced Ruled line must not be honoured")
	}
	real := "- Ruled (user, 2026-01-01), shipped: no: \"never shipped\"\n"
	if !IsRuled(fm, real) {
		t.Fatalf("valid Ruled line must be honoured")
	}
}

func TestAuditProvenanceDiagnosticUsesRelativeDisplayPath(t *testing.T) {
	t.Parallel()
	dir := makeMinimalTree(t)
	writeFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/provenance.md"), "# Provenance: c9999\nnot-empty\n")
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, nil, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 1 {
		t.Fatalf("expected exit 1 for malformed provenance.md, got %d (stdout=%q stderr=%q)", code, out.String(), errBuf.String())
	}
	want := "error provenance .trackers/z-nile/issues/c0010: ./.trackers/z-nile/issues/c0010/provenance.md: line 2 is not empty"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("missing %q in stdout:\n%s", want, out.String())
	}
	if strings.Contains(out.String(), dir) {
		t.Fatalf("provenance diagnostic leaked absolute checkout dir %q:\n%s", dir, out.String())
	}
}
