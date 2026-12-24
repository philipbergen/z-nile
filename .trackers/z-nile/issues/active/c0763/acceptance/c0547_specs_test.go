package c0763_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if envTop := strings.TrimSpace(os.Getenv("C0763_TOP")); envTop != "" {
		return envTop
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func extractC0010Doc(t *testing.T, src, label string) string {
	t.Helper()
	re := regexp.MustCompile(`issues/active/c0010/c0010\.md` + "`" + `,\s*"((?:\\.|[^"\\])*)"`)
	m := re.FindStringSubmatch(src)
	if len(m) != 2 {
		t.Fatalf("%s: could not find c0010.md single-line string literal", label)
	}
	unq, err := strconv.Unquote(`"` + m[1] + `"`)
	if err != nil {
		t.Fatalf("%s: unquote c0010.md literal: %v", label, err)
	}
	return unq
}

func checkSteelmanSimpler(t *testing.T, doc, label string) {
	t.Helper()
	if !strings.Contains(doc, "\nrisk: normal\n") {
		t.Fatalf("%s: expected fixture c0010.md to declare risk: normal", label)
	}
	lines := strings.Split(doc, "\n")
	inFence := false
	steelmanCount := 0
	inSteelman := false
	hasSimpler := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inSteelman = trim == "## Steelman"
			if inSteelman {
				steelmanCount++
			}
			continue
		}
		if inSteelman && strings.HasPrefix(line, "Simpler:") {
			if rest := strings.TrimSpace(strings.TrimPrefix(line, "Simpler:")); rest != "" {
				hasSimpler = true
			}
		}
	}
	if steelmanCount != 1 {
		t.Fatalf("%s: expected exactly 1 '## Steelman' section in c0010.md, got %d", label, steelmanCount)
	}
	if !hasSimpler {
		t.Fatalf("%s: c0010.md missing non-empty 'Simpler:' line under '## Steelman'", label)
	}
}

func TestC0763AC1_ParityCmdsFixture(t *testing.T) {
	top := repoTop(t)
	specPath := filepath.Join(top, "z-nile", "tests", "acceptance", "c0547", "parity-cmds.spec.luau")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	src := string(raw)
	doc := extractC0010Doc(t, src, "parity-cmds.spec.luau")
	checkSteelmanSimpler(t, doc, "parity-cmds.spec.luau")

	// Verify every c0010.md:<N> line reference in traceDoc still points at the ## Design body line ("Details.").
	docLines := strings.Split(doc, "\n")
	refRe := regexp.MustCompile(`c0010\.md:(\d+)`)
	matches := refRe.FindAllStringSubmatch(src, -1)
	if len(matches) == 0 {
		t.Fatalf("parity-cmds.spec.luau: expected at least one c0010.md:<N> trace reference")
	}
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 1 || n > len(docLines) {
			t.Fatalf("parity-cmds.spec.luau: trace ref line %q out of range (1..%d)", m[1], len(docLines))
		}
		if got := strings.TrimSpace(docLines[n-1]); got != "Details." {
			t.Fatalf("parity-cmds.spec.luau: trace ref c0010.md:%d points to %q, want %q", n, got, "Details.")
		}
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	cmd := exec.Command("cp", "-R", src, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cp -R %s %s: %v\n%s", src, dst, err, out)
	}
}

func TestC0763AC2_CmdDispatchFixture(t *testing.T) {
	top := repoTop(t)
	specPath := filepath.Join(top, "z-nile", "tests", "acceptance", "c0547", "cmd-dispatch.spec.luau")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	src := string(raw)

	// 1. seedLocalFixture's c0010.md must carry ## Steelman with non-empty Simpler: so check-design c0010 exits 0.
	doc := extractC0010Doc(t, src, "cmd-dispatch.spec.luau")
	checkSteelmanSimpler(t, doc, "cmd-dispatch.spec.luau")

	// 2. Extract DISPATCH_ACCEPTANCE_GO and check the R1 isolation + f0602 stack guard alignment.
	const startMarker = "local DISPATCH_ACCEPTANCE_GO = [==[\n"
	const endMarker = "\n]==]"
	si := strings.Index(src, startMarker)
	if si < 0 {
		t.Fatalf("cmd-dispatch.spec.luau: missing DISPATCH_ACCEPTANCE_GO start marker")
	}
	afterStart := src[si+len(startMarker):]
	ei := strings.Index(afterStart, endMarker)
	if ei < 0 {
		t.Fatalf("cmd-dispatch.spec.luau: missing DISPATCH_ACCEPTANCE_GO end marker")
	}
	goSrc := afterStart[:ei] + "\n"

	// Ensure bareRepo uses ZN_LAUNCHER_TOP (because locateWithoutGit ignores GIT_CEILING_DIRECTORIES).
	if !strings.Contains(goSrc, "ZN_LAUNCHER_TOP") {
		t.Fatalf("cmd-dispatch.spec.luau: R1 bareRepo test must isolate locate() via ZN_LAUNCHER_TOP")
	}

	// Ensure {"stack", "R0001"} is in guardedCmds and not in readOnlyCmds (aligned with f0602 wave_b.go).
	gIdx := strings.Index(goSrc, "guardedCmds :=")
	rIdx := strings.Index(goSrc, "readOnlyCmds :=")
	if gIdx < 0 || rIdx < 0 || rIdx <= gIdx {
		t.Fatalf("cmd-dispatch.spec.luau: could not locate guardedCmds and readOnlyCmds blocks")
	}
	guardedBlock := goSrc[gIdx:rIdx]
	readOnlyBlock := goSrc[rIdx:]
	if end := strings.Index(readOnlyBlock, "for _, args := range readOnlyCmds"); end > 0 {
		readOnlyBlock = readOnlyBlock[:end]
	}
	if !strings.Contains(guardedBlock, `"stack"`) {
		t.Fatalf("cmd-dispatch.spec.luau: expected stack to be in guardedCmds after f0602 moved it to wave_b.go")
	}
	if strings.Contains(readOnlyBlock, `"stack"`) {
		t.Fatalf("cmd-dispatch.spec.luau: expected stack to be removed from readOnlyCmds after f0602 moved it to wave_b.go")
	}

	// 3. Run the extracted TestC0547DispatchAcceptance inside a temp dir with an ancestor .trackers/ directory.
	parent := t.TempDir()
	if err := os.MkdirAll(filepath.Join(parent, ".trackers"), 0o755); err != nil {
		t.Fatal(err)
	}
	subTmp := filepath.Join(parent, "tmp")
	if err := os.MkdirAll(subTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	goDir := filepath.Join(parent, "go")
	copyDir(t, filepath.Join(top, "z-nile", "go"), goDir)
	accFile := filepath.Join(goDir, "cmd", "zn", "c0547_dispatch_acceptance_test.go")
	if err := os.WriteFile(accFile, []byte(goSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestC0547DispatchAcceptance$", "./cmd/zn")
	cmd.Dir = goDir
	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TMPDIR=") || strings.HasPrefix(kv, "GOTELEMETRY=") || strings.HasPrefix(kv, "ZN_LIVE=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env,
		"TMPDIR="+subTmp,
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("TestC0547DispatchAcceptance failed under ancestor .trackers/: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "--- PASS: TestC0547DispatchAcceptance ") {
		t.Fatalf("TestC0547DispatchAcceptance did not report PASS:\n%s", out)
	}
}
