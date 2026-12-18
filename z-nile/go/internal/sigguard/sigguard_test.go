package sigguard_test

import (
	"os"
	"path/filepath"
	"testing"

	"znile/internal/sigguard"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func countRule(vs []sigguard.Violation, rule string) int {
	n := 0
	for _, v := range vs {
		if v.Rule == rule {
			n++
		}
	}
	return n
}

func TestCheckFileUnguardedSyscallKill(t *testing.T) {
	t.Parallel()
	src := loadFixture(t, "bad_syscall_kill.txt")
	vs, err := sigguard.CheckFile("internal/foo/bad.go", src)
	if err != nil {
		t.Fatalf("CheckFile error: %v", err)
	}
	// Expect: sc.Kill ref, sc.Kill call, Syscall, Syscall6, RawSyscall, RawSyscall6, os.FindProcess, os.Process{}, proc.StopOwnGroup = 9
	if got := countRule(vs, "unguarded-syscall-kill"); got < 9 {
		t.Fatalf("expected >= 9 unguarded-syscall-kill violations, got %d: %+v", got, vs)
	}

	// proc.StopOwnGroup() is allowed in cmd/zn/main.go
	mainSrc := []byte("package main\nimport \"znile/internal/proc\"\nfunc stopOwnGroup() { _ = proc.StopOwnGroup() }\n")
	mainVs, err := sigguard.CheckFile("cmd/zn/main.go", mainSrc)
	if err != nil {
		t.Fatalf("CheckFile main.go error: %v", err)
	}
	if len(mainVs) != 0 {
		t.Fatalf("cmd/zn/main.go proc.StopOwnGroup() unexpectedly rejected: %+v", mainVs)
	}
}

func TestCheckFileUnguardedShellGroupKill(t *testing.T) {
	t.Parallel()
	src := loadFixture(t, "bad_shell_group.txt")
	vs, err := sigguard.CheckFile("internal/foo/shell.go", src)
	if err != nil {
		t.Fatalf("CheckFile error: %v", err)
	}
	// 6 const strings + fmt.Sprintf + concat + 4 exec.Command* = 12
	if got := countRule(vs, "unguarded-shell-group-kill"); got < 12 {
		t.Fatalf("expected >= 12 unguarded-shell-group-kill violations, got %d: %+v", got, vs)
	}

	// Inside internal/proc/signal.go, zero target or missing -gt 1 guard is still rejected
	sigSrc := loadFixture(t, "bad_signal_go.txt")
	sigVs, err := sigguard.CheckFile("internal/proc/signal.go", sigSrc)
	if err != nil {
		t.Fatalf("CheckFile signal.go error: %v", err)
	}
	if got := countRule(sigVs, "unguarded-shell-group-kill"); got != 2 {
		t.Fatalf("expected 2 violations in bad internal/proc/signal.go, got %d: %+v", got, sigVs)
	}
}

func TestCheckFileUnsafeTargetsAndNilOrRealFn(t *testing.T) {
	t.Parallel()
	src := loadFixture(t, "bad_unsafe_targets.txt")
	vs, err := sigguard.CheckFile("internal/modelstep/modelstep_test.go", src)
	if err != nil {
		t.Fatalf("CheckFile error: %v", err)
	}
	if got := countRule(vs, "unsafe-target-without-injected-signal"); got < 11 {
		t.Fatalf("expected >= 11 unsafe-target-without-injected-signal violations, got %d: %+v", got, vs)
	}

	nilSrc := loadFixture(t, "bad_nil_or_real.txt")
	nilVs, err := sigguard.CheckFile("internal/proc/bad_test.go", nilSrc)
	if err != nil {
		t.Fatalf("CheckFile nil/real error: %v", err)
	}
	if got := countRule(nilVs, "nil-or-real-signal-fn"); got < 6 {
		t.Fatalf("expected >= 6 nil-or-real-signal-fn violations, got %d: %+v", got, nilVs)
	}
}

func TestCheckFileAcceptsPatchedCodeAndSkillIdentifiers(t *testing.T) {
	t.Parallel()
	src := loadFixture(t, "good_patched.txt")
	vs, err := sigguard.CheckFile("internal/modelstep/good_test.go", src)
	if err != nil {
		t.Fatalf("CheckFile error: %v", err)
	}
	if len(vs) != 0 {
		t.Fatalf("expected 0 violations on good_patched.txt, got %+v", vs)
	}
}

func TestCheckDirWalksAndSkipsTestdataAndHidden(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mustWrite := func(rel string, data []byte) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bad := loadFixture(t, "bad_unsafe_targets.txt")
	mustWrite("a/bad_test.go", bad)
	mustWrite("testdata/ignored.go", bad)
	mustWrite(".hidden/ignored.go", bad)
	mustWrite("b/good_test.go", loadFixture(t, "good_patched.txt"))

	vs, err := sigguard.CheckDir(dir)
	if err != nil {
		t.Fatalf("CheckDir error: %v", err)
	}
	if len(vs) == 0 {
		t.Fatal("expected violations from a/bad_test.go")
	}
	for _, v := range vs {
		if v.File != "a/bad_test.go" {
			t.Fatalf("unexpected file reported: %+v", v)
		}
	}
}
