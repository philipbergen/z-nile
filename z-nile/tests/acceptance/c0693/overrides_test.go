// c0693 acceptance checks: verify the 6 promoted specs and 2 porttest live mirrors are narrowed so
// unverified external origin/main pushes accept either tripwire (exit 5) or paused-main (exit 6)
// ahead of d0591, while keeping child-escape, rewritten-main, and own-target checks strictly on
// tripwire exit 5, and keeping c0594/porttest twins byte-identical.
// Stdlib only; read-only over the checkout.
package c0693_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0693_TOP")
	if top == "" {
		t.Fatal("C0693_TOP is not set")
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

func funcBody(t *testing.T, src, name string) string {
	t.Helper()
	start := strings.Index(src, "func "+name+"(")
	if start < 0 {
		t.Fatalf("function %s not found", name)
	}
	rest := src[start:]
	next := strings.Index(rest[5:], "\nfunc ")
	if next < 0 {
		return rest
	}
	return rest[:5+next]
}

func TestC0693AC1_TwinsAndGoldens(t *testing.T) {
	top := repoTop(t)

	// c0594 and porttest twins must stay byte-identical.
	twins := [][2]string{
		{"z-nile/tests/acceptance/c0594/port_cases_run_test.go", "z-nile/go/internal/porttest/port_cases_run_test.go"},
		{"z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt", "z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt"},
	}
	for _, pair := range twins {
		a, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(pair[0])))
		if err != nil {
			t.Fatalf("read %s: %v", pair[0], err)
		}
		b, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(pair[1])))
		if err != nil {
			t.Fatalf("read %s: %v", pair[1], err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("twin mismatch: %s and %s differ", pair[0], pair[1])
		}
	}

	// Both copies of golden-dispatch__tripwire-main.txt keep exit 5 and tripwire strict while using
	// <TRIPWIRE_MAIN_DETAIL> exactly 3 times (stdout summary, stderr TRIPWIRE line, state.json history detail).
	golden := readRel(t, top, "z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt")
	if got := strings.Count(golden, "<TRIPWIRE_MAIN_DETAIL>"); got != 3 {
		t.Errorf("golden-dispatch__tripwire-main.txt has %d <TRIPWIRE_MAIN_DETAIL> placeholders, want 3", got)
	}
	for _, must := range []string{
		"exit 5",
		`dispatch: z-design on claude: tripwire (<TRIPWIRE_MAIN_DETAIL>), 123 tokens`,
		`spend: c0010 prep 123 tokens claude-heavy-high`,
		`dispatch: TRIPWIRE: <TRIPWIRE_MAIN_DETAIL>`,
		`stop: z-design tripped the wire:`,
		`"detail": "<TRIPWIRE_MAIN_DETAIL>"`,
		`"outcome": "tripwire"`,
		"--- origin main",
	} {
		if !strings.Contains(golden, must) {
			t.Errorf("golden-dispatch__tripwire-main.txt missing %q", must)
		}
	}
	if strings.Contains(golden, "paused-main") || strings.Contains(golden, "exit 6") {
		t.Errorf("golden-dispatch__tripwire-main.txt must stay strictly exit 5 / tripwire")
	}

	// port_cases_run_test.go must normalize only the two exact tripwire-main detail messages.
	casesSrc := readRel(t, top, "z-nile/go/internal/porttest/port_cases_run_test.go")
	for _, must := range []string{
		`main has (?:[0-9a-f]{40}|[0-9a-f]{64}): z-nile/lib/x\.sh is not tracker state \(not under a project root's folder or \.trackers/next\), which arrived during this run and is not tracker state or a pull request's merge into main`,
		`the main checkout's HEAD moved from (?:[0-9a-f]{40}|[0-9a-f]{64}) to (?:[0-9a-f]{40}|[0-9a-f]{64}), off origin's main`,
		`"<TRIPWIRE_MAIN_DETAIL>"`,
	} {
		if !strings.Contains(casesSrc, must) {
			t.Errorf("port_cases_run_test.go missing expected normalization fragment: %s", must)
		}
	}

	// golden-dispatch__tripwire.txt (dirty main checkout) must remain strictly untouched.
	dirtyGolden := readRel(t, top, "z-nile/tests/acceptance/c0594/golden-dispatch__tripwire.txt")
	for _, must := range []string{
		"exit 5",
		`"outcome": "tripwire"`,
		"the main checkout changed during the step: M z-nile/lib/x.sh",
	} {
		if !strings.Contains(dirtyGolden, must) {
			t.Errorf("golden-dispatch__tripwire.txt missing %q", must)
		}
	}
	if strings.Contains(dirtyGolden, "<TRIPWIRE_MAIN_DETAIL>") || strings.Contains(dirtyGolden, "paused-main") {
		t.Errorf("golden-dispatch__tripwire.txt must not be narrowed")
	}

	// While sequestered, verify no unrelated files under tests/acceptance or go/internal/porttest changed.
	here := os.Getenv("C0693_HERE")
	if strings.Contains(here, "/issues/") && !strings.Contains(here, "/done/") {
		baseCmd := exec.Command("git", "-C", top, "merge-base", "HEAD", "origin/main")
		baseOut, err := baseCmd.Output()
		if err != nil {
			t.Fatalf("git merge-base HEAD origin/main: %v", err)
		}
		base := strings.TrimSpace(string(baseOut))
		diffCmd := exec.Command("git", "-C", top, "diff", "--name-only", base, "--",
			"z-nile/tests/acceptance/c0594",
			"z-nile/tests/acceptance/d0518",
			"z-nile/tests/acceptance/d0537",
			"z-nile/tests/acceptance/f0612",
			"z-nile/tests/acceptance/f0618",
			"z-nile/go/internal/porttest",
		)
		diffOut, err := diffCmd.Output()
		if err != nil {
			t.Fatalf("git diff --name-only: %v", err)
		}
		allowed := map[string]bool{
			"z-nile/tests/acceptance/d0518/watch-passed-tripwire.spec.luau":                true,
			"z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt":             true,
			"z-nile/tests/acceptance/c0594/port_cases_run_test.go":                         true,
			"z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt": true,
			"z-nile/go/internal/porttest/port_cases_run_test.go":                           true,
			"z-nile/tests/acceptance/d0537/pr-merged-fallback.spec.luau":                   true,
			"z-nile/tests/acceptance/f0612/bind-vet.spec.luau":                             true,
			"z-nile/tests/acceptance/f0618/ac6_dispatch_test.go":                           true,
		}
		var extras []string
		for _, line := range strings.Split(strings.TrimSpace(string(diffOut)), "\n") {
			if line == "" {
				continue
			}
			if !allowed[line] {
				extras = append(extras, line)
			}
		}
		sort.Strings(extras)
		if len(extras) > 0 {
			t.Errorf("unexpected edits outside c0693's 8 target files: %v", extras)
		}
	}
}

func TestC0693AC2_NarrowedSpecs(t *testing.T) {
	top := repoTop(t)

	// 1. d0518/watch-passed-tripwire.spec.luau
	d0518 := readRel(t, top, "z-nile/tests/acceptance/d0518/watch-passed-tripwire.spec.luau")
	for _, banned := range []string{"t.expect(r1.code).toBe(5)", "t.expect(r2.code).toBe(5)"} {
		if strings.Contains(d0518, banned) {
			t.Errorf("d0518 still has bare exit-5 check %q", banned)
		}
	}
	for _, must := range []string{
		`expectUnverifiedPush(r1, s1, ".trackers/watch-passed-extra")`,
		`expectUnverifiedPush(r2, s2, "src/code.lua")`,
		`"paused-main"`,
		`"tripwire"`,
		`"off origin's main"`,
		`t.expect(status).toBe("wrapper-refused")`,
	} {
		if !strings.Contains(d0518, must) {
			t.Errorf("d0518 missing %q", must)
		}
	}
	if got := strings.Count(d0518, `t.expect(s.outcome).toBe("ok")`); got < 2 {
		t.Errorf("d0518 expected at least 2 positive watch-passed ok checks, got %d", got)
	}

	// 2. d0537/pr-merged-fallback.spec.luau
	d0537 := readRel(t, top, "z-nile/tests/acceptance/d0537/pr-merged-fallback.spec.luau")
	for _, banned := range []string{"r.code == 5", "t.expect(rNonGh.code).toBe(5)"} {
		if strings.Contains(d0537, banned) {
			t.Errorf("d0537 still has bare exit-5 check %q", banned)
		}
	}
	for _, must := range []string{
		`expectRejected(r, fakecli.state(h, "c0010").outcome, tc.tag)`,
		`expectRejected(rNonGh, fakecli.state(h, "c0010").outcome, "bad-nongh")`,
		`"paused-main"`,
		`"tripwire"`,
		`t.expect(has(fakecli.log(h), "realgh api")).toBe(false)`,
	} {
		if !strings.Contains(d0537, must) {
			t.Errorf("d0537 missing %q", must)
		}
	}
	if got := strings.Count(d0537, `t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")`); got < 3 {
		t.Errorf("d0537 expected at least 3 positive ok checks, got %d", got)
	}

	// 3. f0612/bind-vet.spec.luau
	f0612 := readRel(t, top, "z-nile/tests/acceptance/f0612/bind-vet.spec.luau")
	if strings.Contains(f0612, ".toBe(5)") {
		t.Errorf("f0612 still has bare .toBe(5) check")
	}
	if got := strings.Count(f0612, `expectRejected(r`); got < 10 {
		t.Errorf("f0612 expected at least 10 expectRejected calls, got %d", got)
	}
	for _, must := range []string{
		`"paused-main"`,
		`"tripwire"`,
		`t.expect(status).toBe("wrapper-refused")`,
		`t.expect(has(readyGo, '"z-nile/go/"')).toBe(true)`,
	} {
		if !strings.Contains(f0612, must) {
			t.Errorf("f0612 missing %q", must)
		}
	}
	if got := strings.Count(f0612, `t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")`); got < 4 {
		t.Errorf("f0612 expected at least 4 positive bind ok checks, got %d", got)
	}

	// 4. f0618/ac6_dispatch_test.go
	f0618 := readRel(t, top, "z-nile/tests/acceptance/f0618/ac6_dispatch_test.go")
	ownBody := funcBody(t, f0618, "TestF0618AC6_DispatchOwnTargetTrips")
	if !strings.Contains(ownBody, "code == 5") {
		t.Errorf("TestF0618AC6_DispatchOwnTargetTrips must keep strict code == 5")
	}
	if strings.Contains(ownBody, "code == 6") || strings.Contains(ownBody, "paused-main") {
		t.Errorf("TestF0618AC6_DispatchOwnTargetTrips must not accept exit 6 / paused-main")
	}
	tripBody := funcBody(t, f0618, "TestF0618AC6_DispatchTripwire")
	if !strings.Contains(tripBody, "code == 5 || code == 6") {
		t.Errorf("TestF0618AC6_DispatchTripwire must narrow dispatch-tamper to code == 5 || code == 6")
	}
	bareEq5 := regexp.MustCompile(`code == 5\s*[,)]`)
	if bareEq5.MatchString(tripBody) {
		t.Errorf("TestF0618AC6_DispatchTripwire still contains bare code == 5")
	}
	if !strings.Contains(tripBody, "code != 5") {
		t.Errorf("TestF0618AC6_DispatchTripwire must still reject exit 5 on concurrent valid prep")
	}
}
