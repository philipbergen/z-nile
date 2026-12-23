package f0730_acceptance_test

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
	if env := strings.TrimSpace(os.Getenv("F0730_TOP")); env != "" {
		return env
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

func buildZN(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(repoTop(t), "z-nile", "go")
	cmd.Env = append(cleanEnv(), "CGO_ENABLED=0", "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case strings.HasPrefix(k, "GIT_"):
		case k == "ZN_REAL_GIT":
			out = append(out, kv)
		case strings.HasPrefix(k, "ZN_"):
		case strings.HasPrefix(k, "PICKMAN_"):
		case k == "PATH":
			_, v, _ := strings.Cut(kv, "=")
			var kept []string
			for _, p := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") || filepath.ToSlash(p) == "z-nile/bin" {
					continue
				}
				kept = append(kept, p)
			}
			out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
		default:
			out = append(out, kv)
		}
	}
	return append(out, "GIT_TERMINAL_PROMPT=0", "ZN_LIVE=off")
}

func runZN(t *testing.T, bin, dir string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func gitExec(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initFixtureRepo(t *testing.T, projects []string) string {
	t.Helper()
	dir := t.TempDir()
	gitExec(t, dir, "init", "-q", "-b", "main")
	var toml strings.Builder
	for _, p := range projects {
		toml.WriteString("[[project]]\nname = \"" + p + "\"\nroot = \".trackers/" + p + "\"\n\n")
		writeFile(t, filepath.Join(dir, ".trackers", p, "issues", ".gitkeep"), "")
		writeFile(t, filepath.Join(dir, ".trackers", p, "rafts", ".gitkeep"), "")
	}
	writeFile(t, filepath.Join(dir, "z-nile", "projects.toml"), toml.String())
	writeFile(t, filepath.Join(dir, ".trackers", "next"), "issue 100 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n")
	writeFile(t, filepath.Join(dir, ".gitignore"), ".cache/\n.worktree/\n")
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", "fixture init")
	return dir
}

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	gitExec(t, dir, "add", "-A")
	gitExec(t, dir, "commit", "-q", "-m", msg)
}

func readFileText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func parseQuestionBlocks(out string) map[string]string {
	blocks := make(map[string]string)
	re := regexp.MustCompile(`(?m)^### (Q[0-9]+)\b.*$`)
	locs := re.FindAllStringSubmatchIndex(out, -1)
	for i, loc := range locs {
		id := out[loc[2]:loc[3]]
		end := len(out)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		blocks[id] = out[loc[0]:end]
	}
	return blocks
}

func TestF0730AC1_CommandRegistrationAndUsage(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	cmdsSrc := readFileText(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "commands.go"))
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(cmdsSrc)
	if m == nil {
		t.Fatal("nativeGoCommands not found in commands.go")
	}
	var names []string
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, q[1])
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("nativeGoCommands is not sorted: %v", names)
	}
	count := 0
	for _, n := range names {
		if n == "questions" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one \"questions\" entry in nativeGoCommands, got %d", count)
	}

	waveSrc := readFileText(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "wave_b3.go"))
	if !regexp.MustCompile(`"questions"\s*:\s*\{[^}]*readOnly:\s*true`).MatchString(waveSrc) {
		t.Fatalf("wave_b3.go does not register \"questions\" with readOnly: true")
	}

	mainSrc := readFileText(t, filepath.Join(top, "z-nile", "go", "cmd", "zn", "main.go"))
	if !regexp.MustCompile(`(?m)^\s+questions\b`).MatchString(mainSrc) {
		t.Fatalf("cmd/zn/main.go usage does not document questions")
	}

	bin := buildZN(t)
	fixture := initFixtureRepo(t, []string{"alpha"})

	code, out, errOut := runZN(t, bin, fixture, "questions", "--help")
	if code != 0 {
		t.Fatalf("questions --help: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	for _, want := range []string{"usage:", "questions", "--all", "--project"} {
		if !strings.Contains(out, want) {
			t.Errorf("questions --help missing %q in %q", want, out)
		}
	}

	badCases := []struct {
		args []string
		want string
	}{
		{[]string{"questions", "--bogus"}, "--bogus"},
		{[]string{"questions", "--project", "alpha", "--project", "alpha"}, "--project"},
		{[]string{"questions", "extra-pos"}, "extra-pos"},
		{[]string{"questions", "--project", "nonexistent"}, "nonexistent"},
	}
	for _, tc := range badCases {
		c, o, e := runZN(t, bin, fixture, tc.args...)
		if c != 2 {
			t.Errorf("%v: exit %d, want 2 (stdout=%q stderr=%q)", tc.args, c, o, e)
		}
		if !strings.Contains(e, tc.want) {
			t.Errorf("%v: stderr %q does not name %q", tc.args, e, tc.want)
		}
	}
}

func TestF0730AC2_AggregatesAndFiltersOpenQuestions(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	fixture := initFixtureRepo(t, []string{"alpha", "beta"})

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/f0010/f0010.md"),
		"---\nid: f0010\ntype: feature\ntitle: First feature\nslug: first-feature\nstatus: preparing-a-b-c\n---\n\n# f0010: First feature\n\n## Open to the human\nnone\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/f0010/questions.md"),
		"## Q1: Choose storage format?\n\n### Options\n- **A.** Keep plain TSV (recommended)\n  - Simple and readable\n- **B.** Switch to JSON\n\n### Recommendation\nOption A: keep plain TSV.\n\n## Q2: Include fallback flag?\n- (a) Yes\n- (b) No\n")

	writeFile(t, filepath.Join(fixture, ".trackers/beta/issues/c0020/c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Prose question\nslug: prose-question\nstatus: new-a-b-c\n---\n\n# c0020: Prose question\n\n## Open to the human\nnone\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0020/questions.md"),
		"Missing credential for staging upload; please provide the token before retry.\n")

	// Stale dispatch items (done, retired, closed) — must be excluded by default.
	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/done/c0030/c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Already done\nslug: already-done\nstatus: done-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0030/questions.md"), "## Q1: Old done question\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/rafts/retired/R0040/R0040.md"),
		"---\nid: R0040\ntype: feature\ntitle: Retired raft\nslug: retired-raft\nstatus: retired-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/R0040/questions.md"), "## Q1: Old retired question\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/c0050/c0050.md"),
		"---\nid: c0050\ntype: chore\ntitle: Closed item\nslug: closed-item\nstatus: closed-a-b-c\nwont_do: superseded\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0050/questions.md"), "## Q1: Old closed question\n")

	// Tracker document with unruled, ruled, and guessed bullets under ## Open to the human.
	writeFile(t, filepath.Join(fixture, ".trackers/beta/issues/d0060/d0060.md"),
		"---\nid: d0060\ntype: defect\ntitle: Review finding\nslug: review-finding\nstatus: prepared-a-b-c\n---\n\n# d0060: Review finding\n\n## Open to the human\n"+
			"- F1: Retry count diverges from spec. Answer: keep 3. Decision: (a) keep 3 (recommended); (b) revert to 1.\n"+
			"- F2: Older settled finding. Ruled (user, 2026-12-20): keep.\n"+
			"- F3: Guess-mode finding. Guessed (agent, 2026-12-20): G1\n")

	commitAll(t, fixture, "seed AC2 fixture")

	code, out, errOut := runZN(t, bin, fixture, "questions")
	if code != 0 {
		t.Fatalf("questions: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	if !strings.HasPrefix(out, "# Question map\n") {
		t.Errorf("missing '# Question map' header:\n%s", out)
	}
	for _, want := range []string{"Open: 4", "dispatch: 3", "open-to-human: 1", "f0010", "c0020", "d0060", "Retry count diverges from spec"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	for _, forbid := range []string{"c0030", "R0040", "c0050", "Older settled finding", "Guess-mode finding"} {
		if strings.Contains(out, forbid) {
			t.Errorf("default output unexpectedly included %q:\n%s", forbid, out)
		}
	}

	blocks := parseQuestionBlocks(out)
	if len(blocks) != 4 {
		t.Fatalf("got %d question blocks, want 4:\n%s", len(blocks), out)
	}
	for _, id := range []string{"Q1", "Q2", "Q3", "Q4"} {
		b, ok := blocks[id]
		if !ok {
			t.Fatalf("missing sequential block %s:\n%s", id, out)
		}
		for _, field := range []string{"- Source:", "- Question:", "- Options:", "\n  - ", "- Recommendation:", "- Reply: `" + id + ":"} {
			if !strings.Contains(b, field) {
				t.Errorf("block %s missing %q:\n%s", id, field, b)
			}
		}
	}
}

func TestF0730AC3_AllAndProjectFlags(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	fixture := initFixtureRepo(t, []string{"alpha", "beta", "gamma"})

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/done/c0030/c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Done\nslug: done\nstatus: done-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0030/questions.md"), "## Q1: Stale done question\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/rafts/retired/R0040/R0040.md"),
		"---\nid: R0040\ntype: feature\ntitle: Retired\nslug: retired\nstatus: retired-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/R0040/questions.md"), "## Q1: Stale retired question\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/c0050/c0050.md"),
		"---\nid: c0050\ntype: chore\ntitle: Closed\nslug: closed\nstatus: closed-a-b-c\nwont_do: duplicate\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0050/questions.md"), "## Q1: Stale closed question\n")

	writeFile(t, filepath.Join(fixture, ".trackers/beta/issues/f0060/f0060.md"),
		"---\nid: f0060\ntype: feature\ntitle: Beta item\nslug: beta-item\nstatus: new-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/f0060/questions.md"), "## Q1: Live beta question\n")

	commitAll(t, fixture, "seed AC3 fixture")

	code, allOut, errOut := runZN(t, bin, fixture, "questions", "--all")
	if code != 0 {
		t.Fatalf("questions --all: exit %d, stdout=%q stderr=%q", code, allOut, errOut)
	}
	for _, want := range []string{"c0030", "stale: done", "R0040", "stale: retired", "c0050", "stale: closed", "f0060"} {
		if !strings.Contains(allOut, want) {
			t.Errorf("--all missing %q:\n%s", want, allOut)
		}
	}

	code, betaOut, errOut := runZN(t, bin, fixture, "questions", "--project", "beta")
	if code != 0 {
		t.Fatalf("questions --project beta: exit %d, stdout=%q stderr=%q", code, betaOut, errOut)
	}
	if !strings.Contains(betaOut, "f0060") {
		t.Errorf("--project beta missing f0060:\n%s", betaOut)
	}
	for _, forbid := range []string{"c0030", "R0040", "c0050"} {
		if strings.Contains(betaOut, forbid) {
			t.Errorf("--project beta leaked %q:\n%s", forbid, betaOut)
		}
	}

	code, emptyOut, errOut := runZN(t, bin, fixture, "questions", "--project", "gamma")
	if code != 0 {
		t.Fatalf("questions --project gamma: exit %d, stdout=%q stderr=%q", code, emptyOut, errOut)
	}
	for _, want := range []string{"Open: 0", "No open questions."} {
		if !strings.Contains(emptyOut, want) {
			t.Errorf("--project gamma missing %q:\n%s", want, emptyOut)
		}
	}
}

func TestF0730AC4_RecommendedClosesClassified(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	fixture := initFixtureRepo(t, []string{"alpha"})

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/c0100/c0100.md"),
		"---\nid: c0100\ntype: chore\ntitle: Moot chore\nslug: moot-chore\nstatus: preparing-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0100/questions.md"),
		"## Q1: Target code was removed. Drop it?\n- **A. Drop c0100 as moot (recommended).**\n- **B. Repurpose it.**\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/f0110/f0110.md"),
		"---\nid: f0110\ntype: feature\ntitle: Guard gap\nslug: guard-gap\nstatus: preparing-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/f0110/questions.md"),
		"## Q1: Keep the guard?\n- **A.** Keep the guard to close the gap (recommended)\n- **B.** Remove it\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/d0120/d0120.md"),
		"---\nid: d0120\ntype: defect\ntitle: Unreproducible\nslug: unreproducible\nstatus: prepared-a-b-c\n---\n\n# d0120: Unreproducible\n\n## Open to the human\n"+
			"- F1: Cannot reproduce on main. Decision: close this ticket (recommended), or keep it open.\n")

	writeFile(t, filepath.Join(fixture, ".trackers/alpha/issues/c0130/c0130.md"),
		"---\nid: c0130\ntype: chore\ntitle: Loop cleanup\nslug: loop-cleanup\nstatus: preparing-a-b-c\n---\n")
	writeFile(t, filepath.Join(fixture, ".cache/dispatch/c0130/questions.md"),
		"## Q1: How to finish?\n- **A.** Close the loop and close the PR once checks pass (recommended)\n- **B.** Leave open\n")

	commitAll(t, fixture, "seed AC4 fixture")

	code, out, errOut := runZN(t, bin, fixture, "questions")
	if code != 0 {
		t.Fatalf("questions: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	idx := strings.Index(out, "## Recommended closes\n")
	if idx < 0 {
		t.Fatalf("missing '## Recommended closes' section:\n%s", out)
	}
	rest := out[idx+len("## Recommended closes\n"):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	for _, want := range []string{"c0100", "d0120"} {
		if !strings.Contains(rest, want) {
			t.Errorf("Recommended closes section missing %q:\n%s", want, rest)
		}
	}
	for _, forbid := range []string{"f0110", "c0130"} {
		if strings.Contains(rest, forbid) {
			t.Errorf("Recommended closes misclassified %q:\n%s", forbid, rest)
		}
	}

	blocks := parseQuestionBlocks(out)
	for id, block := range blocks {
		head := strings.SplitN(block, "\n", 2)[0]
		isClose := strings.Contains(head, "c0100") || strings.Contains(head, "d0120")
		hasTag := strings.Contains(head, "[recommended close]")
		if isClose && !hasTag {
			t.Errorf("%s heading missing [recommended close]: %q", id, head)
		}
		if !isClose && hasTag {
			t.Errorf("%s heading falsely tagged [recommended close]: %q", id, head)
		}
	}
}

func TestF0730AC5_ReadOnlyWorktreeAndNoNewSkill(t *testing.T) {
	t.Parallel()
	bin := buildZN(t)
	mainDir := initFixtureRepo(t, []string{"alpha"})
	writeFile(t, filepath.Join(mainDir, ".trackers/alpha/issues/f0200/f0200.md"),
		"---\nid: f0200\ntype: feature\ntitle: Worktree item\nslug: worktree-item\nstatus: preparing-a-b-c\n---\n")
	commitAll(t, mainDir, "seed AC5 fixture")
	// Dispatch questions.md lives only in the main checkout's .cache/dispatch/.
	writeFile(t, filepath.Join(mainDir, ".cache/dispatch/f0200/questions.md"),
		"## Q1: Pick layout?\n- **A.** Single file\n- **B.** Two files\n")

	wtDir := filepath.Join(t.TempDir(), "wt")
	gitExec(t, mainDir, "worktree", "add", "-q", "-b", "feature/check", wtDir, "main")

	mainRefsBefore := gitExec(t, mainDir, "for-each-ref")
	mainStatusBefore := gitExec(t, mainDir, "status", "--porcelain")
	wtStatusBefore := gitExec(t, wtDir, "status", "--porcelain")

	code, out, errOut := runZN(t, bin, wtDir, "questions")
	if code != 0 {
		t.Fatalf("questions in worktree: exit %d, stdout=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(out, "f0200") {
		t.Errorf("worktree invocation did not resolve main checkout .cache/dispatch/f0200/questions.md:\n%s", out)
	}
	if got := gitExec(t, mainDir, "for-each-ref"); got != mainRefsBefore {
		t.Errorf("git refs changed:\nbefore:\n%s\nafter:\n%s", mainRefsBefore, got)
	}
	if got := gitExec(t, mainDir, "status", "--porcelain"); got != mainStatusBefore {
		t.Errorf("main checkout status changed:\nbefore:\n%s\nafter:\n%s", mainStatusBefore, got)
	}
	if got := gitExec(t, wtDir, "status", "--porcelain"); got != wtStatusBefore {
		t.Errorf("worktree status changed:\nbefore:\n%s\nafter:\n%s", wtStatusBefore, got)
	}

	top := repoTop(t)
	for _, skill := range []string{"questions", "z-questions", "zz-questions"} {
		if _, err := os.Stat(filepath.Join(top, "z-nile", "skills", skill)); err == nil {
			t.Errorf("non-goal violated: unexpected skill directory z-nile/skills/%s", skill)
		}
	}
}
