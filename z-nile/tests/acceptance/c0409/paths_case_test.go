// c0409 acceptance check: verify z-nile/tests/acceptance/c0246/paths.spec.luau probes whether
// the fixture filesystem resolves DEFAULT.PROJECT.JSON as default.project.json instead of
// unconditionally assuming case-insensitive lookup, while preserving the other four nested-project
// assertions. Stdlib only; writes nothing outside Go's test cache.
package c0409_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0409_TOP")
	if top == "" {
		t.Fatal("C0409_TOP is not set")
	}
	return top
}

func caseBody(t *testing.T, src, prefix string) string {
	t.Helper()
	needle := `"` + prefix
	start := strings.Index(src, needle)
	if start < 0 {
		t.Fatalf("case starting %q not found", needle)
	}
	rest := src[start:]
	next := strings.Index(rest[len(needle):], "\n\tit(")
	if next < 0 {
		return rest
	}
	return rest[:len(needle)+next]
}

func TestC0409AC1_PathsSpecCaseProbe(t *testing.T) {
	top := repoTop(t)
	rel := "z-nile/tests/acceptance/c0246/paths.spec.luau"
	raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	body := caseBody(t, string(raw), "AC5: a project file Rojo loads from a mapped folder is a nested project, at any depth and in any casing")

	if !strings.Contains(body, "-- c0409 override:") {
		t.Errorf("%s AC5 case missing -- c0409 override: marker", rel)
	}
	if !strings.Contains(body, "pong/src/four/Sub/DEFAULT.PROJECT.JSON") {
		t.Errorf("%s AC5 case no longer plants pong/src/four/Sub/DEFAULT.PROJECT.JSON", rel)
	}

	probeRe := regexp.MustCompile(`fs\.isFile\([^)]*src/four/Sub/default\.project\.json`)
	if !probeRe.MatchString(body) {
		t.Errorf("%s AC5 case does not probe fs.isFile on src/four/Sub/default.project.json", rel)
	}

	// The unconditional for-loop must keep the four unambiguous nested-project fixtures
	// and must not include src/four/Sub/default.project.json.
	loopRe := regexp.MustCompile(`(?s)for\s+_,\s*\w+\s+in\s*\{(.*?)\}\s*do`)
	lm := loopRe.FindStringSubmatch(body)
	if lm == nil {
		t.Fatalf("%s AC5 case missing unconditional for _, file in { ... } do loop", rel)
	}
	loopList := lm[1]
	if strings.Contains(loopList, "src/four/Sub/default.project.json") {
		t.Errorf("%s AC5 unconditional loop still expects src/four/Sub/default.project.json on case-sensitive disks", rel)
	}
	for _, want := range []string{
		"src/one/Evil.project.json",
		"src/two/Deep/Deeper/Other.project.json",
		"src/three/default.project.json",
		"src/five/Sub/N.project.jsonc",
	} {
		if !strings.Contains(loopList, want) {
			t.Errorf("%s AC5 unconditional loop dropped %q", rel, want)
		}
	}

	// src/four/Sub/default.project.json must assert 1 on case-insensitive disks and 0 on case-sensitive disks.
	if !strings.Contains(body, "default.project.json loads src/four/Sub/default.project.json as a nested project") {
		t.Errorf("%s AC5 case dropped the src/four/Sub/default.project.json assertion", rel)
	}
	branchRe := regexp.MustCompile(`(?s)if\s+\w+\s+then\s+1\s+else\s+0|if\s+\w+\s+then.*toBe\(1\).*else.*toBe\(0\)`)
	if !branchRe.MatchString(body) {
		t.Errorf("%s AC5 case does not branch between expected count 1 (case-insensitive) and 0 (case-sensitive)", rel)
	}
	negBranchRe := regexp.MustCompile(`(?s)if\s+not\s+\w+\s+then.*src/four/Sub/.*toBe\(0\)`)
	if !negBranchRe.MatchString(body) {
		t.Errorf("%s AC5 case does not assert zero src/four/Sub/ lines on case-sensitive disks", rel)
	}
}
