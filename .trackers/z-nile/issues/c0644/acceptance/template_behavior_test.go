// c0644 AC2: behavioral tests for porttest's once-built template, OS tree copy, git-config rewrite,
// template leak audit, and stdlib Darwin real-git helper. Copied into a scratch z-nile/go/internal/porttest
// under z-nile/.cache/ by c0644's check.sh and run with `go test -race -count=1`.
package porttest

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestC0644TemplateBuiltOnceAndIsolated(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	fxs := make([]*fx, 2)
	names := []string{"c0644/copy-a", "c0644/copy-b"}
	for i, name := range names {
		wg.Add(1)
		go func(idx int, caseName string) {
			defer wg.Done()
			fxs[idx] = newFx(t, portCase{name: caseName}, "")
		}(i, name)
	}
	wg.Wait()

	if portTplDir == "" {
		t.Fatal("portTplDir is empty after newFx: template was not built")
	}
	if _, err := os.Stat(portTplDir); err != nil {
		t.Fatalf("portTplDir %s does not exist during test run: %v", portTplDir, err)
	}
	realTpl, _ := filepath.EvalSymlinks(portTplDir)

	for i, f := range fxs {
		if f.base == portTplDir {
			t.Fatalf("copy %d shares portTplDir %s instead of getting its own copy", i, portTplDir)
		}
		for _, rel := range portTplRewrites {
			raw, err := os.ReadFile(filepath.Join(f.base, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("copy %d missing %s: %v", i, rel, err)
			}
			text := string(raw)
			if strings.Contains(text, portTplDir) || (realTpl != "" && strings.Contains(text, realTpl)) {
				t.Errorf("copy %d %s still contains template path %s:\n%s", i, rel, portTplDir, text)
			}
			if !strings.Contains(text, f.base) {
				t.Errorf("copy %d %s was not rewritten to copy path %s:\n%s", i, rel, f.base, text)
			}
		}
	}

	// Mutating copy 0 (writing a file, committing, pushing to its origin) must not affect portTplDir or copy 1.
	fxs[0].seed(map[string]string{"c0644-isolation.txt": "mutated\n"})
	if _, err := os.Stat(filepath.Join(portTplDir, "main", "c0644-isolation.txt")); !os.IsNotExist(err) {
		t.Errorf("mutation in copy 0 leaked into portTplDir")
	}
	if _, err := os.Stat(filepath.Join(fxs[1].main, "c0644-isolation.txt")); !os.IsNotExist(err) {
		t.Errorf("mutation in copy 0 leaked into copy 1")
	}
	head0 := fxs[0].git(fxs[0].origin, "rev-parse", "main")
	head1 := fxs[1].git(fxs[1].origin, "rev-parse", "main")
	if head0 == head1 {
		t.Errorf("push in copy 0 changed copy 1's origin main (both %s)", head0)
	}
}

func TestC0644TemplateAuditAndCopyTree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "f.txt"), []byte("orig\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// portCopyTree refuses an existing destination.
	existing := filepath.Join(dir, "existing")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := portCopyTree(src, existing); err == nil {
		t.Errorf("portCopyTree must refuse an existing destination")
	}

	// portCopyTree makes an independent writable copy.
	dst := filepath.Join(dir, "dst")
	if err := portCopyTree(src, dst); err != nil {
		t.Fatalf("portCopyTree failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dst, "f.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatalf("copy is not writable: %v", err)
	}
	gotSrc, err := os.ReadFile(filepath.Join(src, "f.txt"))
	if err != nil || string(gotSrc) != "orig\n" {
		t.Errorf("writing copy mutated source: got %q, err %v", string(gotSrc), err)
	}

	// portAuditTemplate catches unlisted regular files and symlinks that embed the template path.
	tpl := filepath.Join(dir, "tpl")
	for _, rel := range portTplRewrites {
		p := filepath.Join(tpl, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("url = "+tpl+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := portAuditTemplate(tpl); err != nil {
		t.Errorf("clean template failed portAuditTemplate: %v", err)
	}

	leak := filepath.Join(tpl, "main", "unlisted.txt")
	if err := os.WriteFile(leak, []byte("path="+tpl+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := portAuditTemplate(tpl); err == nil || !strings.Contains(err.Error(), "main/unlisted.txt") {
		t.Errorf("portAuditTemplate must catch unlisted file leaking template path, got: %v", err)
	}
	_ = os.Remove(leak)

	link := filepath.Join(tpl, "main", "badlink")
	if err := os.Symlink(filepath.Join(tpl, "origin.git"), link); err != nil {
		t.Fatal(err)
	}
	if err := portAuditTemplate(tpl); err == nil || !strings.Contains(err.Error(), "main/badlink") {
		t.Errorf("portAuditTemplate must catch symlink leaking template path, got: %v", err)
	}
}

func TestC0644PreferRealGitStdlib(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	shim1 := filepath.Join(tmp, "shim1")
	shim2 := filepath.Join(tmp, "shim2")
	oversize := filepath.Join(tmp, "oversize")
	plain := filepath.Join(tmp, "plain")

	if err := os.WriteFile(shim1, []byte("#!/bin/sh\n# /usr/lib/libxcselect.dylib\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shim2, []byte("#!/bin/sh\n# com.apple.dt.xcode_select.tool-shim\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	head := "#!/bin/sh\n# libxcselect.dylib\n"
	big := append([]byte(head), make([]byte, 1048577-len(head))...)
	if err := os.WriteFile(oversize, big, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte("#!/bin/sh\necho real\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if !portIsXcrunGitShim(shim1) {
		t.Errorf("portIsXcrunGitShim(libxcselect.dylib) = false, want true")
	}
	if !portIsXcrunGitShim(shim2) {
		t.Errorf("portIsXcrunGitShim(xcode_select.tool-shim) = false, want true")
	}
	if portIsXcrunGitShim(oversize) {
		t.Errorf("portIsXcrunGitShim(>1 MiB) = true, want false")
	}
	if portIsXcrunGitShim(plain) {
		t.Errorf("portIsXcrunGitShim(plain) = true, want false")
	}
	if got := portPreferRealGitPath("/tmp/only:/bin"); got != "/tmp/only:/bin" {
		t.Errorf("portPreferRealGitPath without /usr/bin = %q, want unchanged", got)
	}
}
