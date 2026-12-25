package c0736_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type hunkSpec struct {
	path        string
	label       string
	old         string
	new         string
	mustContain []string
}

var narrowedHunks = []hunkSpec{
	{
		path:  "z-nile/tests/acceptance/f0465/rework-guards.spec.luau",
		label: "rework-guards-lessons-stub",
		old: "\t\t\t-- --lessons deferred to f0423 (NG3)\n" +
			"\t\t\tlocal lessons = bare(fx.main, { \"rework\", \"c0010\", \"--lessons\" })\n" +
			"\t\t\tt.expect(lessons.ok).toBe(false)\n" +
			"\t\t\tt.expect(has(say(lessons), \"f0423\")).toBe(true)",
		new: "\t\t\t-- c0736 override: --lessons is either deferred (f0423) or implemented with its terminal exemption (refused in main checkout / requires a worktree)\n" +
			"\t\t\tlocal lessons = bare(fx.main, { \"rework\", \"c0010\", \"--lessons\" })\n" +
			"\t\t\tlocal lessonsOut = say(lessons)\n" +
			"\t\t\tt.expect(lessons.ok).toBe(false)\n" +
			"\t\t\tt.expect(\n" +
			"\t\t\t\thas(lessonsOut, \"f0423\") or has(lessonsOut, \"worktree\") or has(lessonsOut, \"main checkout\")\n" +
			"\t\t\t)\n" +
			"\t\t\t\t.toBe(true)\n" +
			"\t\t\tt.expect(has(lessonsOut, \"without a terminal\")).toBe(false)",
		mustContain: []string{"c0736 override:", "worktree", "without a terminal"},
	},
	{
		path:  "z-nile/tests/acceptance/c0522/guess-and-rework.spec.luau",
		label: "guess-and-rework-lessons-stub",
		old: "\t\t\tfor i, c in reworkNoPty do\n" +
			"\t\t\t\tlocal rl = LUAU_REWORK_NO_PTY[i]\n" +
			"\t\t\t\tlocal rg = fixture.exec(mainG, goBin, c.args, { env = cleanEnv(c.extra) })\n" +
			"\t\t\t\tt.expect(rg.code).toBe(rl.code)\n" +
			"\t\t\t\tt.expect(rg.stdout).toBe(rl.stdout)\n" +
			"\t\t\t\tt.expect(rg.stderr).toBe(rl.stderr)\n" +
			"\t\t\tend",
		new: "\t\t\tfor i, c in reworkNoPty do\n" +
			"\t\t\t\tlocal rl = LUAU_REWORK_NO_PTY[i]\n" +
			"\t\t\t\tlocal rg = fixture.exec(mainG, goBin, c.args, { env = cleanEnv(c.extra) })\n" +
			"\t\t\t\t-- c0736 override: --lessons is either the unbuilt stub (f0423) or implemented (f0423: refuses missing issue-id or main checkout without a terminal guard)\n" +
			"\t\t\t\tif\n" +
			"\t\t\t\t\ti == 2 and not (rg.code == rl.code and rg.stdout == rl.stdout and rg.stderr == rl.stderr)\n" +
			"\t\t\t\tthen\n" +
			"\t\t\t\t\tt.expect(rg.code).toBe(1)\n" +
			"\t\t\t\t\tt.expect(rg.stdout).toBe(\"\")\n" +
			"\t\t\t\t\tt.expect(\n" +
			"\t\t\t\t\t\thas(rg.stderr, \"usage: rework\")\n" +
			"\t\t\t\t\t\t\tor has(rg.stderr, \"issue-id\")\n" +
			"\t\t\t\t\t\t\tor has(rg.stderr, \"worktree\")\n" +
			"\t\t\t\t\t\t\tor has(rg.stderr, \"main checkout\")\n" +
			"\t\t\t\t\t).toBe(true)\n" +
			"\t\t\t\t\tt.expect(has(rg.stderr, \"without a terminal\")).toBe(false)\n" +
			"\t\t\t\telse\n" +
			"\t\t\t\t\tt.expect(rg.code).toBe(rl.code)\n" +
			"\t\t\t\t\tt.expect(rg.stdout).toBe(rl.stdout)\n" +
			"\t\t\t\t\tt.expect(rg.stderr).toBe(rl.stderr)\n" +
			"\t\t\t\tend\n" +
			"\t\t\tend",
		mustContain: []string{"c0736 override:", "worktree", "without a terminal"},
	},
	{
		path:  "z-nile/tests/acceptance/c0522/guess-and-rework.spec.luau",
		label: "guess-and-rework-usage-stage",
		old: "\t{\n" +
			"\t\tcode = 1,\n" +
			"\t\tstderr = \"usage: guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text> (unknown option --bogus)\\n\",\n" +
			"\t\tstdout = \"\",\n" +
			"\t},",
		new: "\t-- c0736 override: f0618 added [--stage] to guessUsage\n" +
			"\t{\n" +
			"\t\tcode = 1,\n" +
			"\t\tstderr = \"usage: guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text> [--stage] (unknown option --bogus)\\n\",\n" +
			"\t\tstdout = \"\",\n" +
			"\t},",
		mustContain: []string{"c0736 override: f0618 added [--stage] to guessUsage", "[--stage] (unknown option --bogus)"},
	},
	{
		path:  "z-nile/tests/acceptance/c0522/parity-cmds.spec.luau",
		label: "parity-cmds-lessons-stub",
		old: "\t\tlocal rLessons = runZn(mainDir, { \"rework\", \"--lessons\" })\n" +
			"\t\tt.expect(rLessons.code).toBe(1)\n" +
			"\t\tt.expect(has(rLessons.stderr, \"--lessons is not built yet\")).toBe(true)",
		new: "\t\t-- c0736 override: --lessons is either the unbuilt stub or implemented (f0423: refuses missing issue-id or main checkout without a terminal guard)\n" +
			"\t\tlocal rLessons = runZn(mainDir, { \"rework\", \"--lessons\" })\n" +
			"\t\tt.expect(rLessons.code).toBe(1)\n" +
			"\t\tt.expect(\n" +
			"\t\t\thas(rLessons.stderr, \"--lessons is not built yet\")\n" +
			"\t\t\t\tor has(rLessons.stderr, \"usage: rework\")\n" +
			"\t\t\t\tor has(rLessons.stderr, \"issue-id\")\n" +
			"\t\t\t\tor has(rLessons.stderr, \"worktree\")\n" +
			"\t\t\t\tor has(rLessons.stderr, \"main checkout\")\n" +
			"\t\t).toBe(true)\n" +
			"\t\tt.expect(has(rLessons.stderr, \"without a terminal\")).toBe(false)",
		mustContain: []string{"c0736 override:", "worktree", "without a terminal"},
	},
	{
		path:  "z-nile/tests/acceptance/c0522/parity-cmds.spec.luau",
		label: "parity-cmds-steelman-simpler",
		old: "\t\t\"## Solution\",\n" +
			"\t\t\"Solution text.\",\n" +
			"\t\t\"\",\n" +
			"\t\t\"## Design\",",
		new: "\t\t\"## Solution\",\n" +
			"\t\t\"Solution text.\",\n" +
			"\t\t\"\",\n" +
			"\t\t-- c0736 override: f0530 requires Simpler: for risk: normal designs on status prepared\n" +
			"\t\t\"## Steelman\",\n" +
			"\t\t\"Simpler: Fixture design.\",\n" +
			"\t\t\"\",\n" +
			"\t\t\"## Design\",",
		mustContain: []string{"c0736 override: f0530 requires Simpler:", "Simpler: Fixture design."},
	},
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
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func gitOut(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func isSequestered() bool {
	_, self, _, ok := runtime.Caller(0)
	return ok && strings.Contains(filepath.ToSlash(self), ".trackers/")
}

func replaceExactOnce(text, oldStr, newStr string) (string, error) {
	n := strings.Count(text, oldStr)
	if n != 1 {
		return "", fmt.Errorf("expected anchor exactly once, found %d", n)
	}
	return strings.Replace(text, oldStr, newStr, 1), nil
}

func TestC0736AC1_NarrowedStubs(t *testing.T) {
	root := repoRoot(t)
	allowed := map[string]bool{}
	order := []string{}
	byPath := map[string][]hunkSpec{}
	for _, h := range narrowedHunks {
		if !allowed[h.path] {
			allowed[h.path] = true
			order = append(order, h.path)
		}
		byPath[h.path] = append(byPath[h.path], h)
		full := filepath.Join(root, filepath.FromSlash(h.path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("read %s: %v", h.path, err)
		}
		text := string(raw)
		if strings.Contains(text, h.old) {
			t.Errorf("%s still contains the unnarrowed %s block", h.path, h.label)
		}
		for _, want := range h.mustContain {
			if !strings.Contains(text, want) {
				t.Errorf("%s (%s) is missing %q", h.path, h.label, want)
			}
		}
	}

	if !isSequestered() {
		return
	}

	base, err := gitOut(t, root, "merge-base", "HEAD", "origin/main")
	if err != nil {
		base, err = gitOut(t, root, "rev-parse", "HEAD")
		if err != nil {
			t.Fatalf("cannot resolve base commit: %v", err)
		}
	}
	base = strings.TrimSpace(base)

	for _, rel := range order {
		wantText, err := gitOut(t, root, "show", base+":"+rel)
		if err != nil {
			t.Fatalf("git show base %s: %v", rel, err)
		}
		for _, h := range byPath[rel] {
			wantText, err = replaceExactOnce(wantText, h.old, h.new)
			if err != nil {
				t.Fatalf("apply hunk %s on %s: %v", h.label, rel, err)
			}
		}
		curRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read current %s: %v", rel, err)
		}
		if string(curRaw) != wantText {
			t.Errorf("%s does not match its exact narrowed hunks against base %s", rel, base)
		}
	}

	// Ensure no undeclared promoted acceptance spec or runtime file changed against base.
	guarded := []string{"z-nile/tests/acceptance", "z-nile/go", "z-nile/skills", "z-nile/lib", "zn"}
	diffArgs := append([]string{"diff", "--name-only", base, "--"}, guarded...)
	diffOut, err := gitOut(t, root, diffArgs...)
	if err != nil {
		t.Fatalf("git diff: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(diffOut), "\n") {
		p := strings.TrimSpace(line)
		if p == "" || allowed[p] || strings.HasPrefix(p, "z-nile/tests/acceptance/c0736/") {
			continue
		}
		t.Errorf("undeclared change outside c0736 scope: %s", p)
	}

	stArgs := append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, guarded...)
	stOut, err := gitOut(t, root, stArgs...)
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	for _, line := range strings.Split(stOut, "\n") {
		if len(line) < 4 {
			continue
		}
		p := strings.TrimSpace(line[3:])
		if p == "" || allowed[p] || strings.HasPrefix(p, "z-nile/tests/acceptance/c0736/") {
			continue
		}
		t.Errorf("undeclared dirty/untracked file outside c0736 scope: %s", p)
	}
}
