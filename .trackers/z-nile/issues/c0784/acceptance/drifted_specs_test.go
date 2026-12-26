package c0784_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	c0172RowRE = regexp.MustCompile(`\{\s*"([^"]+)",\s*"([^"]+)",\s*"([^"]+)",\s*"([0-9a-f]{64})",?\s*\}`)
	goCountRE  = regexp.MustCompile(`if\s+n\s*!=\s*(\d+)\s*\{`)
	idMaskRE   = regexp.MustCompile(`\b[fdcR]\d+\b`)
)

var overriddenSpecs = []string{
	"z-nile/tests/acceptance/c0116/docs.spec.luau",
	"z-nile/tests/acceptance/c0117/docs.spec.luau",
	"z-nile/tests/acceptance/c0172/narrowed.spec.luau",
	"z-nile/tests/acceptance/c0458/docs.spec.luau",
	"z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau",
	"z-nile/tests/acceptance/c0547/stack-checkdesign-lessons-trace.spec.luau",
	"z-nile/tests/acceptance/c0611/go-and-docs.spec.luau",
	"z-nile/tests/acceptance/f0464/docs.spec.luau",
}

func repoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0784_TOP")
	if top == "" {
		t.Fatal("C0784_TOP is required")
	}
	return top
}

func readRel(t *testing.T, top, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func maskAndHash(text string) string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	masked := idMaskRE.ReplaceAllString(norm, "ID")
	sum := sha256.Sum256([]byte(masked))
	return hex.EncodeToString(sum[:])
}

func mustContain(t *testing.T, rel, text, needle string) {
	t.Helper()
	if !strings.Contains(text, needle) {
		t.Errorf("%s: missing required contract anchor %q", rel, needle)
	}
}

func TestC0784AC2_OverriddenSpecsRetainPinnedContracts(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	texts := make(map[string]string, len(overriddenSpecs))
	for _, rel := range overriddenSpecs {
		text := readRel(t, top, rel)
		texts[rel] = text
		if !strings.HasPrefix(text, "--!strict\n") {
			t.Errorf("%s: must start with --!strict", rel)
		}
		mustContain(t, rel, text, "t.spec(")
	}

	// c0172: all 12 rows remain in PINNED and match the live masked SHA-256 digests on disk.
	c0172Rel := "z-nile/tests/acceptance/c0172/narrowed.spec.luau"
	rows := c0172RowRE.FindAllStringSubmatch(texts[c0172Rel], -1)
	if len(rows) != 12 {
		t.Errorf("%s: expected 12 PINNED rows, found %d", c0172Rel, len(rows))
	}
	for _, m := range rows {
		targetRel := m[1] + "/tests/acceptance/" + m[2] + "/" + m[3]
		wantHash := m[4]
		gotHash := maskAndHash(readRel(t, top, targetRel))
		if gotHash != wantHash {
			t.Errorf("%s: PINNED digest drift for %s: pinned %s, actual %s", c0172Rel, targetRel, wantHash, gotHash)
		}
	}

	// c0611: tracks the live command count declared in gostatus_test.go and retains its Go test checks.
	c0611Rel := "z-nile/tests/acceptance/c0611/go-and-docs.spec.luau"
	gsText := readRel(t, top, "z-nile/go/internal/cmd/gostatus/gostatus_test.go")
	cm := goCountRE.FindStringSubmatch(gsText)
	if cm == nil {
		t.Fatal("z-nile/go/internal/cmd/gostatus/gostatus_test.go: could not parse `if n != <N> {`")
	}
	liveCount := cm[1]
	mustContain(t, c0611Rel, texts[c0611Rel], "n != "+liveCount)
	mustContain(t, c0611Rel, texts[c0611Rel], "TestNoGoSourceRecordsAnApproval")
	mustContain(t, c0611Rel, texts[c0611Rel], "TestNativeGoCommands")
	mustContain(t, c0611Rel, texts[c0611Rel], "TestAfterTheCutoverEveryCommandIsGo")

	// c0458: still scans skills/README/AGENTS and rejects --mode stream and disallowed --mode code.
	c0458Rel := "z-nile/tests/acceptance/c0458/docs.spec.luau"
	mustContain(t, c0458Rel, texts[c0458Rel], "## Code mode")
	mustContain(t, c0458Rel, texts[c0458Rel], "## Final mode")
	mustContain(t, c0458Rel, texts[c0458Rel], "stream")
	mustContain(t, c0458Rel, texts[c0458Rel], "z-nile/README.md")
	mustContain(t, c0458Rel, texts[c0458Rel], "AGENTS.md")

	// c0523: keeps all step, start, check.sh, and prompt parity assertions.
	c0523Rel := "z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau"
	mustContain(t, c0523Rel, texts[c0523Rel], "LUAU_STEPS")
	mustContain(t, c0523Rel, texts[c0523Rel], "LUAU_STARTS")
	mustContain(t, c0523Rel, texts[c0523Rel], "LUAU_CHECK_SH")
	mustContain(t, c0523Rel, texts[c0523Rel], "LUAU_PROMPT")

	// c0547: keeps LUAU_RUNS parity assertions via compareBoth.
	c0547Rel := "z-nile/tests/acceptance/c0547/stack-checkdesign-lessons-trace.spec.luau"
	mustContain(t, c0547Rel, texts[c0547Rel], "LUAU_RUNS")
	mustContain(t, c0547Rel, texts[c0547Rel], "compareBoth")
	mustContain(t, c0547Rel, texts[c0547Rel], "goRes.code")
	mustContain(t, c0547Rel, texts[c0547Rel], "goRes.stdout")
	mustContain(t, c0547Rel, texts[c0547Rel], "goRes.stderr")

	// Wrapper-spec anchors (c0636, c0637, c0638, c0716) remain intact so zero wrapper specs break.
	c0116Rel := "z-nile/tests/acceptance/c0116/docs.spec.luau"
	mustContain(t, c0116Rel, texts[c0116Rel], `string.find(claimLine, "`+"`refs/zn/state/status`"+`", 1, true) ~= nil`)
	mustContain(t, c0116Rel, texts[c0116Rel], `at(s, "zz-review skill in **raft mode**", w)`)
	mustContain(t, c0116Rel, texts[c0116Rel], `at(s, "backlog only, one project, and solo issues alone", w)`)
	mustContain(t, c0116Rel, texts[c0116Rel], `string.find(s, "supporting chore", 1, true) ~= nil`)

	c0117Rel := "z-nile/tests/acceptance/c0117/docs.spec.luau"
	mustContain(t, c0117Rel, texts[c0117Rel], `at(spendBullet, "`+"`refs/zn/state/spend`"+`", "zz-rules Dispatch Spend")`)
	mustContain(t, c0117Rel, texts[c0117Rel], `absent(spendBullet, "on the `+"`zn-dispatch`"+` branch", "zz-rules Dispatch Spend")`)

	f0464Rel := "z-nile/tests/acceptance/f0464/docs.spec.luau"
	mustContain(t, f0464Rel, texts[f0464Rel], `has(rules, "making its `+"`single: true`"+` raft in its claim commit")`)
	mustContain(t, f0464Rel, texts[f0464Rel], "readycheck.go")
	mustContain(t, f0464Rel, texts[f0464Rel], "done.go")
	mustContain(t, f0464Rel, texts[f0464Rel], "work.go")
}
