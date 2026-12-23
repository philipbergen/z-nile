// c0243 acceptance checks: verify z-nile/tests/acceptance/c0172/cicd.spec.luau reads file modes
// portably via POSIX perl stat() (no BSD stat -f), verify z-nile/tests/acceptance/c0076/sweeper.spec.luau
// handles Linux subreaper reparenting while keeping the parent-1 fast path and live-process survival,
// and verify fence.SWEEPER refuses with exit 70 and sweeps nothing under a simulated Linux subreaper.
// Stdlib only; writes only to t.TempDir().
package c0243_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0243_TOP")
	if top == "" {
		t.Fatal("C0243_TOP is not set")
	}
	return top
}

func readRel(t *testing.T, top, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func caseBody(t *testing.T, src, prefix string) string {
	t.Helper()
	needle := `it("` + prefix
	start := strings.Index(src, needle)
	if start < 0 {
		t.Fatalf("case starting %q not found", needle)
	}
	rest := src[start:]
	next := strings.Index(rest[len(needle):], "\n\tit(\"")
	if next < 0 {
		return rest
	}
	return rest[:len(needle)+next]
}

func extractSweeper(t *testing.T, fenceSrc string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)fence\.SWEEPER\s*=\s*table\.concat\(\{(.*?)\},\s*" "\)`)
	m := re.FindStringSubmatch(fenceSrc)
	if m == nil {
		t.Fatal("fence.SWEEPER not found in z-nile/tests/lib/fence.luau")
	}
	var parts []string
	for _, line := range strings.Split(m[1], "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "--") {
			continue
		}
		if !strings.HasSuffix(s, ",") {
			t.Fatalf("unexpected fence.SWEEPER line: %q", s)
		}
		lit := strings.TrimSpace(strings.TrimSuffix(s, ","))
		switch {
		case strings.HasPrefix(lit, `"`) && strings.HasSuffix(lit, `"`):
			u, err := strconv.Unquote(lit)
			if err != nil {
				t.Fatalf("unquote fence.SWEEPER string %q: %v", lit, err)
			}
			parts = append(parts, u)
		case strings.HasPrefix(lit, `'`) && strings.HasSuffix(lit, `'`):
			parts = append(parts, lit[1:len(lit)-1])
		default:
			t.Fatalf("unexpected fence.SWEEPER literal: %q", lit)
		}
	}
	if len(parts) == 0 {
		t.Fatal("fence.SWEEPER extracted empty body")
	}
	return strings.Join(parts, " ")
}

func TestC0243AC1_CicdModePortable(t *testing.T) {
	top := repoTop(t)
	src := readRel(t, top, "z-nile/tests/acceptance/c0172/cicd.spec.luau")
	body := caseBody(t, src, "the token file is mode 600")

	if strings.Contains(body, `"stat"`) || strings.Contains(body, "stat -f") {
		t.Errorf("cicd.spec.luau case still invokes BSD stat -f:\n%s", body)
	}
	for _, must := range []string{
		"-- c0243 override:",
		`"perl"`,
		"stat(",
		"07777",
		".ok",
		`"600"`,
	} {
		if !strings.Contains(body, must) {
			t.Errorf("cicd.spec.luau case missing %q", must)
		}
	}

	// Verify the POSIX perl stat command distinguishes 0600 from 0644 and fails closed on missing files.
	perlExpr := `my @s = stat($ARGV[0]) or die "stat: $!"; printf "%o\n", $s[2] & 07777`
	dir := t.TempDir()
	f600 := filepath.Join(dir, "mode600")
	f644 := filepath.Join(dir, "mode644")
	if err := os.WriteFile(f600, []byte("abc"), 0o600); err != nil {
		t.Fatalf("write mode600: %v", err)
	}
	if err := os.WriteFile(f644, []byte("abc"), 0o644); err != nil {
		t.Fatalf("write mode644: %v", err)
	}

	runStat := func(path string) (string, error) {
		var out bytes.Buffer
		cmd := exec.Command("perl", "-e", perlExpr, path)
		cmd.Stdout = &out
		err := cmd.Run()
		return strings.TrimSpace(out.String()), err
	}

	if got, err := runStat(f600); err != nil || got != "600" {
		t.Errorf("perl stat(0600) = (%q, %v), want (\"600\", nil)", got, err)
	}
	if got, err := runStat(f644); err != nil || got != "644" {
		t.Errorf("perl stat(0644) = (%q, %v), want (\"644\", nil)", got, err)
	}
	if got, err := runStat(filepath.Join(dir, "missing")); err == nil {
		t.Errorf("perl stat(missing) unexpectedly succeeded with %q", got)
	}
}

func TestC0243AC2_SweeperOrphanPortable(t *testing.T) {
	top := repoTop(t)
	src := readRel(t, top, "z-nile/tests/acceptance/c0076/sweeper.spec.luau")
	body := caseBody(t, src, "the launcher form refuses, and stops nothing, when its parent is already gone")

	for _, must := range []string{
		"-- c0243 override:",
		"getppid()",
		"PICKMAN_SWEEP_ONLY",
		"alive(",
		`"nothing swept"`,
		`ppid == "1"`,
		`process.os == "macos"`,
		`"no launcher above me"`,
		`"no jail on"`,
	} {
		if !strings.Contains(body, must) {
			t.Errorf("sweeper.spec.luau orphan case missing %q", must)
		}
	}

	// Ensure the parent-1 message is gated by a conditional branch rather than checked unconditionally.
	ifIdx := strings.Index(body, "if ")
	msgIdx := strings.Index(body, `"no launcher above me"`)
	if ifIdx < 0 || msgIdx < ifIdx {
		t.Errorf(`sweeper.spec.luau must gate "no launcher above me" inside an if branch`)
	}
	elseIdx := strings.Index(body[msgIdx:], "else")
	jailIdx := strings.Index(body[msgIdx:], `"no jail on"`)
	if elseIdx < 0 || jailIdx < elseIdx {
		t.Errorf(`sweeper.spec.luau must check "no jail on" in the else branch for non-macOS subreapers`)
	}
}

func TestC0243AC3_SweeperLinuxSubreaper(t *testing.T) {
	top := repoTop(t)
	fenceSrc := readRel(t, top, "z-nile/tests/lib/fence.luau")
	sweeper := extractSweeper(t, fenceSrc)

	// Start a live candidate process listed in PICKMAN_SWEEP_ONLY.
	cand := exec.Command("perl", "-e", "select(undef, undef, undef, 30)")
	if err := cand.Start(); err != nil {
		t.Fatalf("start candidate: %v", err)
	}
	defer func() {
		_ = cand.Process.Kill()
		_ = cand.Wait()
	}()

	onlyFile := filepath.Join(t.TempDir(), "only")
	if err := os.WriteFile(onlyFile, []byte(strconv.Itoa(cand.Process.Pid)+"\n"), 0o600); err != nil {
		t.Fatalf("write PICKMAN_SWEEP_ONLY: %v", err)
	}

	// Simulate Linux under a subreaper (non-1 parent) using the launcher form "-".
	var stderr bytes.Buffer
	cmd := exec.Command("perl", "-e", `BEGIN { $^O = "linux" } `+sweeper, "-", "sh", "-c", "exit 0")
	cmd.Env = append(os.Environ(), "PICKMAN_SWEEP_ONLY="+onlyFile)
	cmd.Stderr = &stderr
	err := cmd.Run()

	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			t.Fatalf("run simulated linux sweeper: %v", err)
		}
	}
	if exitCode != 70 {
		t.Errorf("simulated linux sweeper exit = %d, want 70 (stderr: %q)", exitCode, stderr.String())
	}
	errText := stderr.String()
	if !strings.Contains(errText, "no jail on linux") || !strings.Contains(errText, "nothing swept") {
		t.Errorf("simulated linux sweeper stderr = %q, want both %q and %q", errText, "no jail on linux", "nothing swept")
	}

	// Signal 0 confirms the candidate process survived (nothing swept).
	if err := cand.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("candidate process %d did not survive sweeper refusal: %v", cand.Process.Pid, err)
	}
}
