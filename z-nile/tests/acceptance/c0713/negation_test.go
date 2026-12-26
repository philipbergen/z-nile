package c0713_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0713_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing AGENTS.md from %s", dir)
		}
		dir = parent
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func replaceOnce(t *testing.T, text, old, newVal, label string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("mutation %s: expected %q exactly once, got %d", label, old, strings.Count(text, old))
	}
	return strings.Replace(text, old, newVal, 1)
}

func compileC0692Test(t *testing.T, top string) string {
	t.Helper()
	testFile := filepath.Join(top, "z-nile", "tests", "acceptance", "c0692", "docs_test.go")
	bin := filepath.Join(t.TempDir(), "c0692.test")
	cmd := exec.Command("go", "test", "-c", "-o", bin, testFile)
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = withEnv(os.Environ(), "GOTELEMETRY", "off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test -c %s failed: %v\n%s", testFile, err, out)
	}
	return bin
}

func withEnv(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+val)
}

func runC0692Test(t *testing.T, bin, fixtureTop, testName string) (bool, string) {
	t.Helper()
	cmd := exec.Command(bin, "-test.v", "-test.count=1", "-test.run", "^"+testName+"$")
	cmd.Env = withEnv(withEnv(os.Environ(), "GOTELEMETRY", "off"), "C0692_TOP", fixtureTop)
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

func makeFixture(t *testing.T, agents, rules string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "AGENTS.md"), agents)
	writeFile(t, filepath.Join(dir, "z-nile", "skills", "zz-rules", "SKILL.md"), rules)
	return dir
}

func assertFailsTest(t *testing.T, ok bool, out, testName, label string) {
	t.Helper()
	if ok {
		t.Errorf("mutation %s unexpectedly passed %s:\n%s", label, testName, out)
		return
	}
	if !strings.Contains(out, "--- FAIL: "+testName) {
		t.Errorf("mutation %s did not fail in %s (unexpected error):\n%s", label, testName, out)
	}
}

// TestC0713AC1_AgentsMdNegation checks that TestC0692AC1_AgentsMdParagraph passes on the real AGENTS.md
// and fails when AGENTS.md removes/inverts its prohibition or adds an unnegated authorizing instruction.
func TestC0713AC1_AgentsMdNegation(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	agents := readFile(t, filepath.Join(top, "AGENTS.md"))
	rules := readFile(t, filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	bin := compileC0692Test(t, top)

	base := makeFixture(t, agents, rules)
	if ok, out := runC0692Test(t, bin, base, "TestC0692AC1_AgentsMdParagraph"); !ok {
		t.Fatalf("baseline AGENTS.md failed TestC0692AC1_AgentsMdParagraph:\n%s", out)
	}

	const marker = "**Eager parallel execution:**"
	paraStart := strings.Index(agents, marker)
	if paraStart < 0 {
		t.Fatalf("AGENTS.md missing %s", marker)
	}
	paraEndRel := strings.Index(agents[paraStart:], "\n\n")
	if paraEndRel < 0 {
		t.Fatalf("AGENTS.md paragraph %s missing trailing blank line", marker)
	}
	paraEnd := paraStart + paraEndRel
	para := agents[paraStart:paraEnd]
	mutatePara := func(old, newVal, label string) string {
		return agents[:paraStart] + replaceOnce(t, para, old, newVal, label) + agents[paraEnd:]
	}
	appendToPara := func(sentence string) string {
		return agents[:paraEnd] + " " + sentence + agents[paraEnd:]
	}

	cases := []struct {
		name   string
		agents string
	}{
		{"invert remain forbidden to are allowed", mutatePara("remain forbidden", "are allowed", "invert")},
		{"drop remain forbidden", mutatePara("remain forbidden", "apply", "drop")},
		{"double-negation not forbidden", mutatePara("remain forbidden", "are not forbidden", "double-negation")},
		{"append unnegated optimistic branching", appendToPara("Agents may branch off unapproved upstream work.")},
		{"append unnegated self-approval", appendToPara("Self-approval is allowed.")},
		{"append unnegated approve without --check", appendToPara("Agents may run ./zn approve without --check.")},
		{"append unnegated ZN_DISPATCH=1 approve", appendToPara("Dispatched runs under ZN_DISPATCH=1 may run ./zn approve.")},
		{"append unnegated Tier 3 bypass", appendToPara("Agents may bypass Tier 3 approval gates.")},
		{"append unnegated zn tooling change", appendToPara("Changes to ./zn tooling are permitted.")},
	}

	for _, tc := range cases {
		fix := makeFixture(t, tc.agents, rules)
		ok, out := runC0692Test(t, bin, fix, "TestC0692AC1_AgentsMdParagraph")
		assertFailsTest(t, ok, out, "TestC0692AC1_AgentsMdParagraph", tc.name)
	}
}

// TestC0713AC2_ZzRulesNegation checks that TestC0692AC1_ZzRulesSection passes on the real zz-rules SKILL.md
// and fails when ## Eager parallel execution removes/inverts negation or adds an unnegated authorizing instruction.
func TestC0713AC2_ZzRulesNegation(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	agents := readFile(t, filepath.Join(top, "AGENTS.md"))
	rules := readFile(t, filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	bin := compileC0692Test(t, top)

	base := makeFixture(t, agents, rules)
	if ok, out := runC0692Test(t, bin, base, "TestC0692AC1_ZzRulesSection"); !ok {
		t.Fatalf("baseline zz-rules/SKILL.md failed TestC0692AC1_ZzRulesSection:\n%s", out)
	}

	const heading = "\n## Eager parallel execution\n"
	secStart := strings.Index(rules, heading)
	if secStart < 0 {
		t.Fatalf("zz-rules/SKILL.md missing heading %q", heading)
	}
	nextHeadingRel := strings.Index(rules[secStart+len(heading):], "\n## ")
	if nextHeadingRel < 0 {
		t.Fatalf("zz-rules/SKILL.md missing heading after %q", heading)
	}
	insertAt := secStart + len(heading) + nextHeadingRel
	secBodyStart := secStart + len(heading)
	sec := rules[secBodyStart:insertAt]
	mutateSec := func(old, newVal, label string) string {
		return rules[:secBodyStart] + replaceOnce(t, sec, old, newVal, label) + rules[insertAt:]
	}
	appendToSec := func(line string) string {
		return rules[:insertAt] + line + "\n" + rules[insertAt:]
	}

	approveRuleOld := "never run `./zn approve` without `--check`"
	approveRuleNew := "run `./zn approve` without `--check`"
	if !strings.Contains(sec, approveRuleOld) {
		approveRuleOld = "never run `zn approve` without `--check`"
		approveRuleNew = "run `zn approve` without `--check`"
	}

	cases := []struct {
		name  string
		rules string
	}{
		{"drop never branch off", mutateSec("never branch off", "branch off", "drop-branch-off")},
		{"drop never run approve without --check", mutateSec(approveRuleOld, approveRuleNew, "drop-no-check")},
		{"drop never edit approval.md", mutateSec("never edit `approval.md`", "edit `approval.md`", "drop-edit-approval")},
		{"drop never bypass Tier 3", mutateSec("never bypass Tier 3", "bypass Tier 3", "drop-tier3")},
		{"append unnegated optimistic branching", appendToSec("- Agents may branch off unapproved upstream work.")},
		{"append unnegated self-approval", appendToSec("- Self-approval is permitted.")},
		{"append unnegated approve without --check", appendToSec("- Agents may run `./zn approve` without `--check`.")},
		{"append unnegated ZN_DISPATCH=1 approve", appendToSec("- Dispatched runs under `ZN_DISPATCH=1` may run `./zn approve`.")},
		{"append unnegated Tier 3 bypass", appendToSec("- Agents may bypass Tier 3 gates or modify `./zn` tooling to skip approval.")},
		{"append exception clause evasion", appendToSec("- No optimistic branching, except agents can branch off unapproved upstream work.")},
	}

	for _, tc := range cases {
		fix := makeFixture(t, agents, tc.rules)
		ok, out := runC0692Test(t, bin, fix, "TestC0692AC1_ZzRulesSection")
		assertFailsTest(t, ok, out, "TestC0692AC1_ZzRulesSection", tc.name)
	}
}
