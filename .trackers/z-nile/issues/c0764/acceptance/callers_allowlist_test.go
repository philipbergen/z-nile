package c0764_test

import (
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
	if envTop := strings.TrimSpace(os.Getenv("C0764_TOP")); envTop != "" {
		return envTop
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func findMatchingBrace(src string, openIdx int) (int, bool) {
	depth := 0
	var quote byte
	for i := openIdx; i < len(src); i++ {
		c := src[i]
		if quote != 0 {
			if c == '\\' && i+1 < len(src) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '-' && i+1 < len(src) && src[i+1] == '-' {
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return -1, false
}

func parseLuaStringTable(t *testing.T, body, label string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	lines := strings.Split(body, "\n")
	entryRe := regexp.MustCompile(`^\s*\[\s*(['"])(.*?)(['"])\s*\]\s*=\s*(['"])(.*?)(['"])\s*,?\s*(?:--.*)?$`)
	for idx, raw := range lines {
		trim := strings.TrimSpace(raw)
		if trim == "" || strings.HasPrefix(trim, "--") {
			continue
		}
		m := entryRe.FindStringSubmatch(raw)
		if m == nil || m[1] != m[3] || m[4] != m[6] {
			t.Fatalf("%s line %d: unexpected table entry %q", label, idx+1, raw)
		}
		key, val := m[2], m[5]
		if strings.Contains(key, m[1]) || strings.Contains(val, m[4]) {
			t.Fatalf("%s line %d: unescaped quote inside string literal %q", label, idx+1, raw)
		}
		if _, exists := out[key]; exists {
			t.Fatalf("%s line %d: duplicate key %q", label, idx+1, key)
		}
		out[key] = val
	}
	return out
}

func TestC0764AC1_AllowZnPlanMktemp(t *testing.T) {
	top := repoTop(t)
	specPath := filepath.Join(top, "z-nile", "tests", "acceptance", "c0194", "callers.spec.luau")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	src := string(raw)

	allowedHeaderRe := regexp.MustCompile(`local\s+ALLOWED\b[^=]*=\s*\{`)
	headerLoc := allowedHeaderRe.FindStringIndex(src)
	if headerLoc == nil {
		t.Fatalf("callers.spec.luau: missing local ALLOWED = { ... } table")
	}
	allowedOpen := headerLoc[1] - 1
	allowedClose, ok := findMatchingBrace(src, allowedOpen)
	if !ok {
		t.Fatalf("callers.spec.luau: unclosed ALLOWED table")
	}
	allowedBlock := src[allowedOpen+1 : allowedClose]

	checkShRe := regexp.MustCompile(`\["z-nile/check\.sh"\]\s*=\s*\{`)
	matches := checkShRe.FindAllStringIndex(allowedBlock, -1)
	if len(matches) != 1 {
		t.Fatalf("callers.spec.luau: expected exactly 1 ALLOWED[\"z-nile/check.sh\"] table, got %d", len(matches))
	}
	subOpen := matches[0][1] - 1
	subClose, ok := findMatchingBrace(allowedBlock, subOpen)
	if !ok {
		t.Fatalf("callers.spec.luau: unclosed ALLOWED[\"z-nile/check.sh\"] table")
	}
	subBody := allowedBlock[subOpen+1 : subClose]
	entries := parseLuaStringTable(t, subBody, `ALLOWED["z-nile/check.sh"]`)

	wantKeys := []string{
		`mktemp "${TMPDIR:-/tmp}/gate-report.XXXXXX"`,
		`mktemp "${TMPDIR:-/tmp}/zn-goaffected.XXXXXX"`,
		`mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"`,
		`mktemp -d "${TMPDIR:-/tmp}/zn-sourcemap.XXXXXX"`,
		`zn_sweep_tmpdir "${TMPDIR:-/tmp}"`,
	}
	const targetKey = `mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"`
	reason, hasTarget := entries[targetKey]
	if !hasTarget {
		t.Fatalf("ALLOWED[\"z-nile/check.sh\"] missing required entry %q", targetKey)
	}
	if strings.TrimSpace(reason) == "" {
		t.Fatalf("ALLOWED[\"z-nile/check.sh\"][%q] must have a non-empty reason", targetKey)
	}

	gotKeys := make([]string, 0, len(entries))
	for k, v := range entries {
		if strings.TrimSpace(v) == "" {
			t.Fatalf("ALLOWED[\"z-nile/check.sh\"][%q] must have a non-empty reason", k)
		}
		gotKeys = append(gotKeys, k)
	}
	sort.Strings(gotKeys)
	if strings.Join(gotKeys, "\n") != strings.Join(wantKeys, "\n") {
		t.Fatalf("ALLOWED[\"z-nile/check.sh\"] keys mismatch:\ngot:\n%s\nwant:\n%s", strings.Join(gotKeys, "\n"), strings.Join(wantKeys, "\n"))
	}

	// Ensure zn-plan.XXXXXX is only added inside ALLOWED["z-nile/check.sh"].
	outside := allowedBlock[:matches[0][0]] + allowedBlock[subClose+1:]
	if strings.Contains(outside, "zn-plan.XXXXXX") {
		t.Fatalf("callers.spec.luau: zn-plan.XXXXXX must not appear in ALLOWED outside ALLOWED[\"z-nile/check.sh\"]")
	}
}
