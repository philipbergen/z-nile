// c0769 acceptance tests: verifies byte-identity and anchor preservation across both copies of
// port_golden_test.go (AC1), and verifies portKzoneStderr strictly strips only optional
// data.kalloc.1024 diagnostic lines inside stderr blocks of work/ golden cases (AC2).
// Copied beside port_golden_test.go in a .cache copy of z-nile/go/internal/porttest (package porttest).
package porttest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const c0769SampleWarn = "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000)\n"

func c0769RepoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0769_TOP")
	if top == "" {
		t.Fatal("C0769_TOP is not set: run this file through c0769's check.sh")
	}
	return top
}

func c0769GitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func TestAC1_ContractAndSync(t *testing.T) {
	t.Parallel()
	top := c0769RepoTop(t)
	modPath := filepath.Join(top, "z-nile", "go", "internal", "porttest", "port_golden_test.go")
	accPath := filepath.Join(top, "z-nile", "tests", "acceptance", "c0594", "port_golden_test.go")

	modBytes, err := os.ReadFile(modPath)
	if err != nil {
		t.Fatalf("read %s: %v", modPath, err)
	}
	accBytes, err := os.ReadFile(accPath)
	if err != nil {
		t.Fatalf("read %s: %v", accPath, err)
	}
	if !bytes.Equal(modBytes, accBytes) {
		t.Errorf("z-nile/go/internal/porttest/port_golden_test.go and z-nile/tests/acceptance/c0594/port_golden_test.go are not byte-identical")
	}

	s := string(modBytes)
	const (
		qCall   = "\t\t\tgot := f.text()\n\t\t\tif got, err = portQuestions(c.name, got); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n"
		hDef    = "func portIdeaHint(name, got string) (string, error)"
		hCall   = "if got, err = portIdeaHint(c.name, got); err != nil"
		kDef    = "func portKzoneStderr(name, got string) (string, error)"
		kCall   = "if got, err = portKzoneStderr(c.name, got); err != nil"
		cmpLine = "if got != string(want)"
	)
	for label, want := range map[string]string{
		"c0633 portQuestions call":   qCall,
		"c0716 portIdeaHint def":     hDef,
		"c0716 portIdeaHint call":    hCall,
		"c0769 portKzoneStderr def":  kDef,
		"c0769 portKzoneStderr call": kCall,
	} {
		if n := strings.Count(s, want); n != 1 {
			t.Errorf("%s appears %d times in port_golden_test.go, want 1", label, n)
		}
	}

	fnIdx := strings.Index(s, "func TestPortGolden(")
	if fnIdx < 0 {
		t.Fatal("TestPortGolden not found in port_golden_test.go")
	}
	body := s[fnIdx:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	qi := strings.Index(body, qCall)
	hi := strings.Index(body, hCall)
	ki := strings.Index(body, kCall)
	ci := strings.Index(body, cmpLine)
	if qi < 0 || hi < 0 || ki < 0 || ci < 0 {
		t.Fatalf("missing call site inside TestPortGolden: q=%d h=%d k=%d cmp=%d", qi, hi, ki, ci)
	}
	if !(qi < hi && hi < ki && ki < ci) {
		t.Errorf("TestPortGolden sanitizer order must be portQuestions < portIdeaHint < portKzoneStderr < compare, got q=%d h=%d k=%d cmp=%d", qi, hi, ki, ci)
	}

	if os.Getenv("C0769_SEQUESTERED") != "1" {
		return
	}
	git := c0769GitBin()
	baseCmd := exec.Command(git, "merge-base", "HEAD", "origin/main")
	baseCmd.Dir = top
	baseOut, err := baseCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git merge-base failed: %v\n%s", err, baseOut)
	}
	base := strings.TrimSpace(string(baseOut))
	diffCmd := exec.Command(git, "diff", "--name-only", base, "--", "z-nile/go/internal/porttest", "z-nile/tests/acceptance/c0594")
	diffCmd.Dir = top
	diffOut, err := diffCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git diff failed: %v\n%s", err, diffOut)
	}
	allowed := map[string]bool{
		"z-nile/go/internal/porttest/port_golden_test.go":   true,
		"z-nile/tests/acceptance/c0594/port_golden_test.go": true,
		"z-nile/go/internal/porttest/kzone_stderr_test.go":  true,
	}
	for _, line := range strings.Split(strings.TrimSpace(string(diffOut)), "\n") {
		if line == "" {
			continue
		}
		if !allowed[line] {
			t.Errorf("unexpected file modified relative to merge-base %s: %s", base, line)
		}
	}
}

func TestAC2_KzoneStderrSanitizer(t *testing.T) {
	t.Parallel()
	workGoldens := []string{
		"work/nothing-ready",
		"work/takes-a-ready-raft",
	}
	for _, name := range workGoldens {
		raw, err := os.ReadFile(filepath.Join("testdata", "port", goldenName(name)))
		if err != nil {
			t.Fatalf("read golden %s: %v", name, err)
		}
		golden := string(raw)

		// Pre-d0426 golden with no kalloc line passes through unchanged.
		got, err := portKzoneStderr(name, golden)
		if err != nil || got != golden {
			t.Errorf("%s clean golden: err=%v, changed=%v", name, err, got != golden)
		}

		// Warning line injected into stderr blocks (empty or non-empty) is stripped back to exact golden.
		injected := strings.Replace(golden, "--- stderr\n", "--- stderr\n"+c0769SampleWarn, 1)
		got, err = portKzoneStderr(name, injected)
		if err != nil || got != golden {
			t.Errorf("%s single stderr injection: err=%v\n%s", name, err, portDiff(golden, got))
		}
		allInjected := strings.ReplaceAll(golden, "--- stderr\n", "--- stderr\n"+c0769SampleWarn)
		got, err = portKzoneStderr(name, allInjected)
		if err != nil || got != golden {
			t.Errorf("%s all stderr injections: err=%v\n%s", name, err, portDiff(golden, got))
		}

		// Warning line appended after an existing stderr line is stripped without touching that line.
		if name == "work/nothing-ready" {
			const existingErr = "zn: no CLI is named (set ZN_CLI to claude, grok, agent, kimi or agy): work next is not filtered by what a CLI can deliver\n"
			afterErr := strings.Replace(golden, existingErr, existingErr+c0769SampleWarn, 1)
			got, err = portKzoneStderr(name, afterErr)
			if err != nil || got != golden {
				t.Errorf("%s trailing stderr injection: err=%v\n%s", name, err, portDiff(golden, got))
			}
		}

		// Warning line accidentally emitted on stdout is NOT stripped.
		inStdout := strings.Replace(golden, "--- stdout\n", "--- stdout\n"+c0769SampleWarn, 1)
		got, err = portKzoneStderr(name, inStdout)
		if err != nil {
			t.Errorf("%s stdout injection unexpected err: %v", name, err)
		} else if got == golden {
			t.Errorf("%s stdout kalloc line was stripped (must stay untouched)", name)
		}

		// Other stderr lines are NOT stripped.
		otherErr := strings.Replace(golden, "--- stderr\n", "--- stderr\nzn: unexpected diagnostic\n", 1)
		got, err = portKzoneStderr(name, otherErr)
		if err != nil {
			t.Errorf("%s other stderr unexpected err: %v", name, err)
		} else if got == golden {
			t.Errorf("%s non-kalloc stderr line was stripped", name)
		}
	}

	// Malformed data.kalloc.1024: lines in work/ stderr fail closed.
	for label, badLine := range map[string]string{
		"non-numeric":    "data.kalloc.1024: many (warn 5000000, refuse 10000000)\n",
		"trailing error": "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000) error: boom\n",
		"missing fields": "data.kalloc.1024: 5000001\n",
		"no newline":     "data.kalloc.1024: 5000001 (warn 5000000, refuse 10000000)",
	} {
		rec := "$ zn work next\nexit 0\n--- stdout\n--- stderr\n" + badLine
		if _, err := portKzoneStderr("work/nothing-ready", rec); err == nil {
			t.Errorf("malformed stderr line (%s) gave no error", label)
		}
	}

	// Cases outside work/ pass through untouched even with a valid kalloc stderr line.
	sample := "$ zn dispatch new\nexit 0\n--- stdout\n--- stderr\n" + c0769SampleWarn
	for _, other := range []string{"dispatch/new", "idea/draft-and-challenge", "approve/check", "workx/foo", ""} {
		got, err := portKzoneStderr(other, sample)
		if err != nil || got != sample {
			t.Errorf("non-work case %q was modified or errored: err=%v, changed=%v", other, err, got != sample)
		}
	}
}
