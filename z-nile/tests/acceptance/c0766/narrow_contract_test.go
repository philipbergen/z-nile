// c0766 acceptance tests: verify all 20 promoted approval contract test files and 8 c0594 golden files
// (plus their porttest twins) derive contract headings dynamically from trackerfmt/sealcore, mutate
// ## Solution rather than ## Design/## Test plan where invalidation is tested (keeping c0369's
// "contract.hash(" anchor in c0283/approve.spec.luau), mask the 12-hex contract digest in the 8 goldens,
// leave production 5-section hashing untouched, and pass when contractHeads is switched to the 3-section
// f0704 layout inside a throwaway copy under t.TempDir().
package c0766_acceptance_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	fiveHeadListGo   = `"Problem", "Solution", "Design", "Acceptance criteria", "Test plan"`
	threeHeadLineGo  = `contractHeads   = []string{"Problem", "Solution", "Acceptance criteria"}`
	fiveHeadLineGoRe = `contractHeads\s*=\s*\[\]string\{[^}]+\}`
	goldenMask       = "contract <CONTRACT12>"
)

var promotedGoFiles = []string{
	"z-nile/tests/acceptance/c0594/port_cases_test.go",
	"z-nile/go/internal/porttest/port_cases_test.go",
	"z-nile/tests/acceptance/d0487/restack_test.go",
	"z-nile/tests/acceptance/d0759/restack_test.go",
	"z-nile/tests/acceptance/f0512/approve_autoland_test.go",
	"z-nile/tests/acceptance/f0598/wait_test.go",
	"z-nile/tests/acceptance/f0618/ac3_approve_test.go",
	"z-nile/tests/acceptance/f0690/distributed_test.go",
	"z-nile/tests/acceptance/f0709/batch_test.go",
}

var promotedLuauSealcoreFiles = []string{
	"z-nile/tests/acceptance/c0283/active-layer.spec.luau",
	"z-nile/tests/acceptance/c0283/approve.spec.luau",
	"z-nile/tests/acceptance/c0523/commit-finish-restack-salvage-done.spec.luau",
	"z-nile/tests/acceptance/c0523/parity-cmds.spec.luau",
	"z-nile/tests/acceptance/c0546/cli-parity.spec.luau",
	"z-nile/tests/acceptance/f0465/pre-code-ready.spec.luau",
	"z-nile/tests/acceptance/f0465/pre-code-work.spec.luau",
	"z-nile/tests/acceptance/f0465/rework-code.spec.luau",
	"z-nile/tests/acceptance/f0465/rework-design-idea.spec.luau",
	"z-nile/tests/acceptance/f0465/rework-guards.spec.luau",
}

var goldenFiles = []string{
	"golden-approve__apply.txt",
	"golden-approve__publish.txt",
	"golden-approve__records.txt",
	"golden-dispatch__chain-ready.txt",
	"golden-dispatch__flushes-a-run-row.txt",
	"golden-dispatch__other-review-modes.txt",
	"golden-dispatch__rafting-gate.txt",
	"golden-work__takes-a-ready-raft.txt",
}

var hardcodedC0546Digests = []string{
	"272579fe0f23542fb0ae9f0a5fbf2af2fd435d5f09fb3088a13494214d083d02",
	"560256e8abf92e5ad506e240285a9a254de1aeef52eea3cfd45f35ca0ea3737f",
	"c7587202e2f968ea53ea463a84a108d0448d076bd86fe314edc0deed4db8c0b5",
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for d := wd; d != "/" && d != "."; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
			return d
		}
	}
	t.Fatalf("cannot locate repo root from %s", wd)
	return ""
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func TestC0766AC1_DynamicContractHashing(t *testing.T) {
	root := repoRoot(t)

	seal := readRel(t, root, "z-nile/tests/lib/sealcore.luau")
	for _, fn := range []string{"function sealcore.contractHash(", "function sealcore.approvalRecord("} {
		if !strings.Contains(seal, fn) {
			t.Errorf("z-nile/tests/lib/sealcore.luau missing export %q", fn)
		}
	}

	for _, rel := range promotedGoFiles {
		text := readRel(t, root, rel)
		if strings.Contains(text, fiveHeadListGo) {
			t.Errorf("%s still hardcodes the 5-section heading list", rel)
		}
	}

	for _, rel := range promotedLuauSealcoreFiles {
		text := readRel(t, root, rel)
		if strings.Contains(text, fiveHeadListGo) {
			t.Errorf("%s still hardcodes the 5-section heading list", rel)
		}
		if !strings.Contains(text, `require("@tests/lib/sealcore")`) {
			t.Errorf("%s does not require @tests/lib/sealcore", rel)
		}
		if !strings.Contains(text, "sealcore.contractHash(") && !strings.Contains(text, "sealcore.approvalRecord(") {
			t.Errorf("%s does not call sealcore.contractHash or sealcore.approvalRecord", rel)
		}
	}

	cliParity := readRel(t, root, "z-nile/tests/acceptance/c0546/cli-parity.spec.luau")
	guessesRounds := readRel(t, root, "z-nile/tests/acceptance/c0546/guesses-and-rounds.spec.luau")
	for _, d := range hardcodedC0546Digests {
		if strings.Contains(cliParity, d) {
			t.Errorf("c0546/cli-parity.spec.luau still hardcodes digest %s", d[:12])
		}
		if strings.Contains(guessesRounds, d) {
			t.Errorf("c0546/guesses-and-rounds.spec.luau still hardcodes digest %s", d[:12])
		}
	}
	if !strings.Contains(guessesRounds, "query.BuildContract(") || !strings.Contains(guessesRounds, "query.HashContract(") {
		t.Errorf("c0546/guesses-and-rounds.spec.luau must compute approvals via query.BuildContract/query.HashContract")
	}
}

func TestC0766AC2_SolutionEditsAndGoldenMasks(t *testing.T) {
	root := repoRoot(t)

	f0618 := readRel(t, root, "z-nile/tests/acceptance/f0618/ac3_approve_test.go")
	if strings.Contains(f0618, `"One small change in"`) {
		t.Errorf("f0618/ac3_approve_test.go still mutates ## Design ('One small change in')")
	}
	if !strings.Contains(f0618, "Add the second-chore.") {
		t.Errorf("f0618/ac3_approve_test.go should mutate ## Solution ('Add the second-chore.')")
	}

	f0690 := readRel(t, root, "z-nile/tests/acceptance/f0690/distributed_test.go")
	if strings.Contains(f0690, `printf '\nUpdated solution detail.\n' >>`) {
		t.Errorf("f0690/distributed_test.go still appends into ## Test plan")
	}
	if !strings.Contains(f0690, "Updated solution detail.") {
		t.Errorf("f0690/distributed_test.go must still mutate contract text with 'Updated solution detail.'")
	}

	c0283 := readRel(t, root, "z-nile/tests/acceptance/c0283/approve.spec.luau")
	if !strings.Contains(c0283, "local function doc(solution: string") {
		t.Errorf("c0283/approve.spec.luau should vary ## Solution instead of ## Design")
	}
	if strings.Contains(c0283, "## Design\\n{design}") {
		t.Errorf("c0283/approve.spec.luau still varies ## Design")
	}
	if !strings.Contains(c0283, "contract.hash(") {
		t.Errorf("c0283/approve.spec.luau lost the \"contract.hash(\" anchor required by c0369/docs.spec.luau:142")
	}

	approveApply := readRel(t, root, "z-nile/tests/acceptance/f0465/approve-apply-rework.spec.luau")
	if strings.Contains(approveApply, "Changed design.") || strings.Contains(approveApply, `"Original design.", "Changed design."`) {
		t.Errorf("f0465/approve-apply-rework.spec.luau still mutates ## Design for stale-walkthrough invalidation")
	}
	if !strings.Contains(approveApply, "contract changed since the walkthrough") {
		t.Errorf("f0465/approve-apply-rework.spec.luau lost its stale-walkthrough contract assertion")
	}
	if !regexp.MustCompile(`string\.gsub\(doc11,\s*"[^"]+",\s*"[^"]+"\)`).MatchString(approveApply) {
		t.Errorf("f0465/approve-apply-rework.spec.luau must still mutate doc11 under ## Solution")
	}

	for _, rel := range []string{
		"z-nile/tests/acceptance/c0546/cli-parity.spec.luau",
		"z-nile/tests/acceptance/c0546/guesses-and-rounds.spec.luau",
	} {
		text := readRel(t, root, rel)
		if strings.Contains(text, "D51 edited") {
			t.Errorf("%s still drifts c0051 via 'D51 edited' in ## Design", rel)
		}
		if !strings.Contains(text, "S51 edited") {
			t.Errorf("%s should drift c0051 via 'S51 edited' in ## Solution", rel)
		}
	}

	for _, name := range goldenFiles {
		for _, dir := range []string{"z-nile/tests/acceptance/c0594", "z-nile/go/internal/porttest/testdata/port"} {
			rel := dir + "/" + name
			text := readRel(t, root, rel)
			if strings.Contains(text, "13d8eaa5f135") || strings.Contains(text, "b2fdd12dfadc") {
				t.Errorf("%s still pins a literal 5-section contract digest", rel)
			}
			if !strings.Contains(text, goldenMask) {
				t.Errorf("%s missing masked digest %q", rel, goldenMask)
			}
		}
	}

	c0594Golden := readRel(t, root, "z-nile/tests/acceptance/c0594/port_golden_test.go")
	portGolden := readRel(t, root, "z-nile/go/internal/porttest/port_golden_test.go")
	if c0594Golden != portGolden {
		t.Errorf("c0594/port_golden_test.go and go/internal/porttest/port_golden_test.go must stay byte-identical")
	}
	if !strings.Contains(c0594Golden, "func portContractDigest(name, got string) (string, error)") ||
		!strings.Contains(c0594Golden, "portContractDigest(c.name, got)") {
		t.Errorf("port_golden_test.go must define and call portContractDigest")
	}
	if !strings.Contains(c0594Golden, "func portIdeaHint(name, got string) (string, error)") {
		t.Errorf("port_golden_test.go lost c0716's portIdeaHint helper")
	}

	c0594Cases := readRel(t, root, "z-nile/tests/acceptance/c0594/port_cases_test.go")
	portCases := readRel(t, root, "z-nile/go/internal/porttest/port_cases_test.go")
	if c0594Cases != portCases {
		t.Errorf("c0594/port_cases_test.go and go/internal/porttest/port_cases_test.go must stay byte-identical")
	}
}

func parseQuotedList(t *testing.T, src, pattern, label string) []string {
	t.Helper()
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(src)
	if len(m) < 2 {
		t.Fatalf("%s declaration not found", label)
	}
	quoted := regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1)
	out := make([]string, 0, len(quoted))
	for _, q := range quoted {
		out = append(out, q[1])
	}
	if len(out) == 0 {
		t.Fatalf("%s list is empty", label)
	}
	return out
}

func TestC0766AC3_ProductionFiveSectionUntouched(t *testing.T) {
	root := repoRoot(t)
	contract := readRel(t, root, "z-nile/go/internal/trackerfmt/contract.go")
	goHeads := parseQuotedList(t, contract, `contractHeads\s*=\s*\[\]string\{([^}]+)\}`, "trackerfmt/contract.go contractHeads")
	seal := readRel(t, root, "z-nile/tests/lib/sealcore.luau")
	luauHeads := parseQuotedList(t, seal, `local CONTRACT_HEADS\s*=\s*\{([^}]+)\}`, "sealcore.luau CONTRACT_HEADS")
	if len(goHeads) != len(luauHeads) {
		t.Fatalf("contractHeads mismatch: Go=%q Luau=%q", goHeads, luauHeads)
	}
	for i := range goHeads {
		if goHeads[i] != luauHeads[i] {
			t.Fatalf("contractHeads[%d] mismatch: Go=%q Luau=%q", i, goHeads, luauHeads)
		}
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	if err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	}); err != nil {
		t.Fatalf("copyDir %s -> %s: %v", src, dst, err)
	}
}

func TestC0766AC4_ThreeSectionCutoverSimulation(t *testing.T) {
	root := repoRoot(t)
	tmpRepo := t.TempDir()
	tmpZnile := filepath.Join(tmpRepo, "z-nile")
	tmpGo := filepath.Join(tmpZnile, "go")
	copyDir(t, filepath.Join(root, "z-nile", "go"), tmpGo)
	for _, sub := range []string{"lib", "templates", "bin"} {
		src := filepath.Join(root, "z-nile", sub)
		if _, err := os.Stat(src); err == nil {
			copyDir(t, src, filepath.Join(tmpZnile, sub))
		}
	}
	for _, f := range []string{"projects.toml", "settings.toml"} {
		src := filepath.Join(root, "z-nile", f)
		if data, err := os.ReadFile(src); err == nil {
			if err := os.WriteFile(filepath.Join(tmpZnile, f), data, 0o644); err != nil {
				t.Fatalf("write temp %s: %v", f, err)
			}
		}
	}

	contractPath := filepath.Join(tmpGo, "internal", "trackerfmt", "contract.go")
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("read temp contract.go: %v", err)
	}
	re := regexp.MustCompile(fiveHeadLineGoRe)
	if !re.Match(raw) {
		t.Fatalf("could not locate contractHeads declaration in temp contract.go")
	}
	patched := re.ReplaceAll(raw, []byte(threeHeadLineGo))
	if err := os.WriteFile(contractPath, patched, 0o644); err != nil {
		t.Fatalf("write temp contract.go: %v", err)
	}

	// Copy f0618/ac3_approve_test.go and porttest_helpers_test.go into tmpGo/internal/porttest
	// to verify f0618 AC3 also passes under the 3-section contract cutover.
	for _, f := range []string{"ac3_approve_test.go", "porttest_helpers_test.go"} {
		data, err := os.ReadFile(filepath.Join(root, "z-nile", "tests", "acceptance", "f0618", f))
		if err != nil {
			t.Fatalf("read f0618/%s: %v", f, err)
		}
		if err := os.WriteFile(filepath.Join(tmpGo, "internal", "porttest", f), data, 0o644); err != nil {
			t.Fatalf("write temp porttest/%s: %v", f, err)
		}
	}

	runs := []struct {
		pattern string
		want    []string
	}{
		{
			pattern: "^TestPortGolden$/^approve$/^(records|apply)$",
			want:    []string{"--- PASS: TestPortGolden/approve/records ", "--- PASS: TestPortGolden/approve/apply "},
		},
		{
			pattern: "^TestF0618AC3_ApproveStalePendingRef$",
			want:    []string{"--- PASS: TestF0618AC3_ApproveStalePendingRef "},
		},
	}
	for _, r := range runs {
		cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout", "300s", "-run", r.pattern, "./internal/porttest")
		cmd.Dir = tmpGo
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTELEMETRY=off", "F0618_TOP="+tmpRepo)
		var buf bytes.Buffer
		cmd.Stdout = &buf
		cmd.Stderr = &buf
		err := cmd.Run()
		out := buf.String()
		if err != nil {
			t.Errorf("3-section simulation %q failed (%v):\n%s", r.pattern, err, out)
			continue
		}
		for _, w := range r.want {
			if !strings.Contains(out, w) {
				t.Errorf("3-section simulation %q did not record %q:\n%s", r.pattern, w, out)
			}
		}
	}
}
