package d0295_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

const preparedStamp = "prepared-quiet-copper-falcon"

const simpleCheck = "#!/usr/bin/env bash\n" +
	"source \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\n" +
	"check \"AC1: ok\" true\nfinish\n"

var (
	buildOnce sync.Once
	buildDir  string
	znBinPath string
	buildErr  error

	issueIDRe = regexp.MustCompile(`[fdc]\d{4}`)
	anyIDRe   = regexp.MustCompile(`[fdcR]\d{4}`)
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func znRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("cannot locate ZN_ROOT: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func cleanEnv(base []string) []string {
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(k, "ZN_PUBLISH_"),
			strings.HasPrefix(k, "ZN_DISPATCH"),
			strings.HasPrefix(k, "ZN_STAGE_"),
			strings.HasPrefix(k, "ANTIGRAVITY_"),
			strings.HasPrefix(k, "CLAUDE"),
			strings.HasPrefix(k, "CURSOR_"),
			strings.HasPrefix(k, "GROK_"),
			strings.HasPrefix(k, "KIMI_"),
			k == "AI_AGENT",
			k == "ZN_CLI",
			k == "ZN_ACTOR",
			k == "ZN_TOP",
			k == "ZN_CWD",
			k == "ZN_FRONT_DOOR",
			k == "ZN_HEADLESS",
			k == "ZN_REAL_GIT",
			k == "ZN_REAL_GH",
			k == "ZN_AGENT_GH_TOKEN",
			k == "ZN_MEASURED":
			continue
		case k == "PATH":
			parts := strings.Split(v, string(os.PathListSeparator))
			kept := make([]string, 0, len(parts))
			for _, p := range parts {
				trimmed := strings.TrimRight(p, string(os.PathSeparator))
				if strings.HasSuffix(trimmed, "/z-nile/bin") || strings.HasSuffix(trimmed, `\z-nile\bin`) {
					continue
				}
				kept = append(kept, p)
			}
			out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
		default:
			out = append(out, kv)
		}
	}
	out = append(out, "ZN_LIVE=off", "ZN_FRONT_DOOR=", "ZN_DISPATCH=", "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	return out
}

func znBinary(t *testing.T) string {
	t.Helper()
	if override := os.Getenv("ZN_TEST_BIN"); override != "" {
		return override
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "d0295-zn-")
		if err != nil {
			buildErr = err
			return
		}
		buildDir = dir
		znBinPath = filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", znBinPath, "./cmd/zn")
		cmd.Dir = filepath.Join(znRoot(t), "z-nile", "go")
		cmd.Env = cleanEnv(os.Environ())
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, string(out))
		}
	})
	if buildErr != nil {
		t.Fatalf("build zn: %v", buildErr)
	}
	return znBinPath
}

type fixture struct {
	origin string
	main   string
	env    []string
}

func newFixture(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	mainDir := filepath.Join(root, "main")
	env := append(cleanEnv(os.Environ()),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	f := &fixture{origin: origin, main: mainDir, env: env}
	f.gitMust(t, root, "init", "--bare", "-b", "main", origin)
	f.gitMust(t, root, "clone", origin, mainDir)
	f.gitMust(t, mainDir, "checkout", "-B", "main")
	f.gitMust(t, mainDir, "config", "user.name", "test")
	f.gitMust(t, mainDir, "config", "user.email", "test@example.invalid")

	top := znRoot(t)
	baseFiles := map[string]string{
		".gitignore":              ".cache/\n.worktree/\n.DS_Store\n.trackers/*/rafts/active/*/prompt.md\n",
		".trackers/next":          "issue 100 alpha-bravo-charlie\nraft 100 delta-echo-foxtrot\n",
		"z-nile/projects.toml":    "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n",
		"pickman/architecture.md": "# map\n",
	}
	for _, rel := range []string{
		"z-nile/templates/prompt.md",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/lib/ac.sh",
		"z-nile/lib/fence.sh",
	} {
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		baseFiles[rel] = string(raw)
	}
	for k, v := range baseFiles {
		writeFile(t, mainDir, k, v)
	}
	for k, v := range files {
		writeFile(t, mainDir, k, v)
	}
	f.gitMust(t, mainDir, "add", "-A")
	f.gitMust(t, mainDir, "commit", "-m", "seed")
	f.gitMust(t, mainDir, "push", "-u", "origin", "main")
	return f
}

func writeFile(t *testing.T, base, rel, content string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	mode := os.FileMode(0o644)
	if strings.HasSuffix(rel, ".sh") {
		mode = 0o755
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func (f *fixture) gitMust(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) originMain(t *testing.T) string {
	t.Helper()
	return f.gitMust(t, f.origin, "rev-parse", "main")
}

func (f *fixture) zn(t *testing.T, dir string, args ...string) (stdout, stderr string, ok bool) {
	t.Helper()
	cmd := exec.Command(znBinary(t), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), err == nil
}

func (f *fixture) znOk(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, errOut, ok := f.zn(t, dir, args...)
	if !ok {
		t.Fatalf("zn %v failed:\nstdout: %s\nstderr: %s", args, out, errOut)
	}
	return strings.TrimSpace(out)
}

func (f *fixture) mustRefuse(t *testing.T, dir string, args []string, needles ...string) {
	t.Helper()
	before := f.originMain(t)
	out, errOut, ok := f.zn(t, dir, args...)
	if ok {
		t.Fatalf("zn %v was accepted unexpectedly\nstdout: %s\nstderr: %s", args, out, errOut)
	}
	for _, needle := range needles {
		if !strings.Contains(errOut, needle) {
			t.Fatalf("zn %v stderr missing %q\ngot: %s", args, needle, errOut)
		}
	}
	if after := f.originMain(t); after != before {
		t.Fatalf("zn %v published to origin/main (%s -> %s)", args, before, after)
	}
}

func issueDoc(id, raftID, deps string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nraft: %s\ndepends_on: [%s]\nemergent: false\ndesign: ready\napproval: auto\ncreated: 2026-12-24\nsize: 50\nstatus: %s\n---\n\n# %s\n", id, id, id, raftID, deps, preparedStamp, id)
}

func raftDoc(id, issues, order, waits string) string {
	cw := ""
	if waits != "" {
		cw = "\n## Cross-raft waits\n" + waits + "\n"
	}
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nsingle: false\nissues: [%s]\ndesign: ready\ncreated: 2026-12-24\nstatus: %s\n---\n\n# %s\n\n## Theme\nChore theme.\n\n## Order & dependencies\n%s\n%s\n## Risks & rollback\nNone.\n", id, id, strings.ToLower(id), issues, preparedStamp, id, order, cw)
}

func replaceOrder(t *testing.T, docPath, order, waits string) {
	t.Helper()
	text := readFile(t, docPath)
	s := strings.Index(text, "\n## Order & dependencies\n")
	e := strings.Index(text, "\n## Experiments phase\n")
	if e < 0 {
		e = strings.Index(text, "\n## Risks & rollback\n")
	}
	if s < 0 || e < 0 || e <= s {
		t.Fatalf("%s missing Order & dependencies and trailing heading", docPath)
	}
	body := "\n## Order & dependencies\n" + order + "\n"
	if waits != "" {
		body += "\n## Cross-raft waits\n" + waits + "\n"
	}
	if err := os.WriteFile(docPath, []byte(text[:s]+body+text[e:]), 0o644); err != nil {
		t.Fatalf("write %s: %v", docPath, err)
	}
}

func setFrontLine(t *testing.T, path, key, val string) {
	t.Helper()
	text := readFile(t, path)
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:[^\n]*$`)
	if !re.MatchString(text) {
		t.Fatalf("%s missing frontmatter key %s", path, key)
	}
	updated := re.ReplaceAllString(text, key+": "+val)
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func frontField(text, key string) string {
	if !strings.HasPrefix(text, "---\n") {
		return ""
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func sectionBody(text, heading string) string {
	hay := "\n" + text
	mark := "\n## " + heading
	idx := strings.Index(hay, mark)
	if idx < 0 {
		return ""
	}
	body := hay[idx+len(mark):]
	if nxt := strings.Index(body, "\n## "); nxt >= 0 {
		body = body[:nxt]
	}
	return strings.TrimSpace(body)
}

func writeReviewFor(t *testing.T, raftDir, docPath string) {
	t.Helper()
	grouped := frontField(readFile(t, docPath), "grouped")
	if grouped == "" {
		grouped = "[]"
	}
	writeFile(t, raftDir, "design-review-001.md", fmt.Sprintf("# Review 001\n\nGrouped: %s\n\nVerdict: approve\n", grouped))
}

func TestAC1_StatusPreparedRefusesInvalidOrder(t *testing.T) {
	const p = ".trackers/pickman"
	f := newFixture(t, map[string]string{
		p + "/issues/c0010/c0010.md": issueDoc("c0010", "", ""),
		p + "/issues/c0010/check.sh": simpleCheck,
		p + "/issues/c0020/c0020.md": issueDoc("c0020", "", "c0010"),
		p + "/issues/c0020/check.sh": simpleCheck,
		p + "/issues/c0050/c0050.md": issueDoc("c0050", "", "c0060"),
		p + "/issues/c0050/check.sh": simpleCheck,
		p + "/issues/c0060/c0060.md": issueDoc("c0060", "", "c0050"),
		p + "/issues/c0060/check.sh": simpleCheck,
	})
	wtA := f.znOk(t, f.main, "worktree", "raft-a")
	reRaft := regexp.MustCompile(`R\d{4}`)
	r1 := reRaft.FindString(f.znOk(t, wtA, "new", "raft", "chore", "pair", "c0010", "c0020", "--project", "pickman"))
	if r1 == "" {
		t.Fatal("new raft did not print a raft id for pair")
	}
	dir1 := filepath.Join(wtA, p, "rafts", r1)
	doc1 := filepath.Join(dir1, r1+".md")
	setFrontLine(t, doc1, "design", "ready")
	writeReviewFor(t, dir1, doc1)

	wtB := f.znOk(t, f.main, "worktree", "raft-b")
	r2 := reRaft.FindString(f.znOk(t, wtB, "new", "raft", "chore", "loop", "c0050", "c0060", "--project", "pickman"))
	if r2 == "" {
		t.Fatal("new raft did not print a raft id for loop")
	}
	dir2 := filepath.Join(wtB, p, "rafts", r2)
	doc2 := filepath.Join(dir2, r2+".md")
	setFrontLine(t, doc2, "design", "ready")
	writeReviewFor(t, dir2, doc2)

	// 1. Non-member ID (R0090's shape) refused and leaves preparing stamp untouched.
	replaceOrder(t, doc1, "c0010, then c0020. This raft merges before c0099's raft.", "")
	beforeStatus := frontField(readFile(t, doc1), "status")
	f.mustRefuse(t, wtA, []string{"status", r1, "prepared"},
		r1+"'s Order & dependencies:",
		"c0099 is in "+r1+"'s Order and is not a member",
		"## Cross-raft waits",
	)
	if got := frontField(readFile(t, doc1), "status"); got != beforeStatus || !strings.HasPrefix(got, "preparing-") {
		t.Fatalf("status changed after refusal: before=%q after=%q", beforeStatus, got)
	}

	// 2. Repeated member via layer-branch spelling refused.
	replaceOrder(t, doc1, fmt.Sprintf("c0010 (`%s/1/c0010`), then c0020.", r1), "")
	f.mustRefuse(t, wtA, []string{"status", r1, "prepared"},
		"c0010 is listed twice in "+r1+"'s Order",
	)

	// 3. Dependent named before its in-raft depends_on refused.
	replaceOrder(t, doc1, "c0020, then c0010.", "")
	f.mustRefuse(t, wtA, []string{"status", r1, "prepared"},
		"c0020 is listed before c0010, which it depends on",
	)

	// 4. Unnamed depends_on cycle refused with cycle advice.
	replaceOrder(t, doc2, "By id.", "None.")
	beforeCycle := frontField(readFile(t, doc2), "status")
	f.mustRefuse(t, wtB, []string{"status", r2, "prepared"},
		r2+"'s Order & dependencies:",
		"dependency cycle among: c0050, c0060",
		"depends_on must not form a cycle",
	)
	if got := frontField(readFile(t, doc2), "status"); got != beforeCycle {
		t.Fatalf("cycle raft status changed after refusal: before=%q after=%q", beforeCycle, got)
	}

	// 5. Same order with cross-raft ID moved under ## Cross-raft waits (and raft ID in Order) succeeds.
	if err := os.WriteFile(doc1, []byte(strings.Replace(readFile(t, doc1), "## Theme\n", "## Theme\nChore pair.\n", 1)), 0o644); err != nil {
		t.Fatalf("write theme in %s: %v", doc1, err)
	}
	replaceOrder(t, doc1, "c0010, then c0020. "+r2+" is unrelated.", "This raft merges before c0099's raft.")
	f.znOk(t, wtA, "status", r1, "prepared")
	if got := frontField(readFile(t, doc1), "status"); !strings.HasPrefix(got, "prepared-") {
		t.Fatalf("expected prepared-* status after valid order, got %q", got)
	}
	stackOut := f.znOk(t, wtA, "stack", r1)
	if !strings.Contains(stackOut, "1 "+r1+"/1/c0010 c0010") || !strings.Contains(stackOut, "2 "+r1+"/2/c0020 c0020") {
		t.Fatalf("unexpected stack output:\n%s", stackOut)
	}
}

func TestAC2_ReadyAndWorkRefuseOrderFaults(t *testing.T) {
	const p = ".trackers/pickman"
	f := newFixture(t, map[string]string{
		p + "/rafts/R0030/R0030.md":  raftDoc("R0030", "c0030", "One member, c0030. It merges before c0099's raft.", ""),
		p + "/rafts/R0030/check.sh":  simpleCheck,
		p + "/issues/c0030/c0030.md": issueDoc("c0030", "R0030", ""),
		p + "/issues/c0030/check.sh": simpleCheck,
		p + "/rafts/R0031/R0031.md":  raftDoc("R0031", "c0031", "c0031 (`R0031/1/c0031`).", ""),
		p + "/rafts/R0031/check.sh":  simpleCheck,
		p + "/issues/c0031/c0031.md": issueDoc("c0031", "R0031", ""),
		p + "/issues/c0031/check.sh": simpleCheck,
		p + "/rafts/R0032/R0032.md":  raftDoc("R0032", "c0032, c0033", "c0033, then c0032.", ""),
		p + "/rafts/R0032/check.sh":  simpleCheck,
		p + "/issues/c0032/c0032.md": issueDoc("c0032", "R0032", ""),
		p + "/issues/c0032/check.sh": simpleCheck,
		p + "/issues/c0033/c0033.md": issueDoc("c0033", "R0032", "c0032"),
		p + "/issues/c0033/check.sh": simpleCheck,
		p + "/rafts/R0040/R0040.md":  raftDoc("R0040", "c0040", "One member, c0040. R0030 is unrelated.", "It merges before c0099's raft (WAIT-MARKER)."),
		p + "/rafts/R0040/check.sh":  simpleCheck,
		p + "/issues/c0040/c0040.md": issueDoc("c0040", "R0040", ""),
		p + "/issues/c0040/check.sh": simpleCheck,
		// Cyclic raft matching c0067's R0060 contract: Order text names no IDs, so ready accepts it.
		p + "/rafts/R0060/R0060.md":  raftDoc("R0060", "c0070, c0080", "By id.", ""),
		p + "/rafts/R0060/check.sh":  simpleCheck,
		p + "/issues/c0070/c0070.md": issueDoc("c0070", "R0060", "c0080"),
		p + "/issues/c0070/check.sh": simpleCheck,
		p + "/issues/c0080/c0080.md": issueDoc("c0080", "R0060", "c0070"),
		p + "/issues/c0080/check.sh": simpleCheck,
	})

	// ready refuses non-member, repeated member, and out-of-order depends_on with fix advice.
	f.mustRefuse(t, f.main, []string{"ready", "R0030"},
		"c0099 is in R0030's Order and is not a member",
		"## Cross-raft waits",
		"./zn stack <R-id>",
	)
	f.mustRefuse(t, f.main, []string{"ready", "R0031"},
		"c0031 is listed twice in R0031's Order",
		"## Cross-raft waits",
	)
	f.mustRefuse(t, f.main, []string{"ready", "R0032"},
		"c0033 is listed before c0032, which it depends on",
		"## Cross-raft waits",
	)

	// work next skips R0030 and explains why, while offering R0040.
	wOut, wErr, wOk := f.zn(t, f.main, "work", "next")
	said := wOut + wErr
	if !wOk {
		t.Fatalf("work next failed: %s", said)
	}
	if strings.Contains(said, "R0030: ready") {
		t.Fatalf("work next offered invalid raft R0030:\n%s", said)
	}
	if !strings.Contains(said, "c0099 is in R0030's Order and is not a member") {
		t.Fatalf("work next missing Order refusal for R0030:\n%s", said)
	}
	if !strings.Contains(said, "R0040: ready") {
		t.Fatalf("work next did not offer valid raft R0040:\n%s", said)
	}

	// ready accepts R0040 and renders ### Cross-raft waits into prompt.md without unfilled placeholders.
	f.znOk(t, f.main, "ready", "R0040")
	prompt := readFile(t, filepath.Join(f.main, p, "rafts/active/R0040/prompt.md"))
	if !strings.Contains(prompt, "### Order & dependencies\nOne member, c0040. R0030 is unrelated.\n") {
		t.Fatalf("prompt missing expected Order section:\n%s", prompt)
	}
	if !strings.Contains(prompt, "### Cross-raft waits\nIt merges before c0099's raft (WAIT-MARKER).\n") {
		t.Fatalf("prompt missing expected Cross-raft waits section:\n%s", prompt)
	}
	if strings.Contains(prompt, "{{") {
		t.Fatalf("prompt contains unfilled template placeholder:\n%s", prompt)
	}

	// ready still accepts cyclic R0060 when Order names no IDs (c0067 contract).
	f.znOk(t, f.main, "ready", "R0060")
	if _, err := os.Stat(filepath.Join(f.main, p, "rafts/active/R0060/prompt.md")); err != nil {
		t.Fatalf("expected cyclic R0060 to be readied with prompt.md: %v", err)
	}
}

func TestAC3_DocsTemplatesAndLessonsAgree(t *testing.T) {
	top := znRoot(t)
	need := func(name, text, needle string) {
		t.Helper()
		if !strings.Contains(text, needle) {
			t.Errorf("%s missing %q", name, needle)
		}
	}
	needAny := func(name, text string, needles ...string) {
		t.Helper()
		for _, needle := range needles {
			if strings.Contains(text, needle) {
				return
			}
		}
		t.Errorf("%s missing any of %q", name, needles)
	}
	forbid := func(name, text, needle string) {
		t.Helper()
		if strings.Contains(text, needle) {
			t.Errorf("%s still contains %q", name, needle)
		}
	}

	zraft := readFile(t, filepath.Join(top, "z-nile/skills/z-raft/SKILL.md"))
	need("z-raft SKILL.md", zraft, "- **Cross-raft waits**:")
	need("z-raft SKILL.md", zraft, "under `## Cross-raft waits`")
	need("z-raft SKILL.md", zraft, "Write `None.` when there are none.")
	need("z-raft SKILL.md", zraft, "reads every item id in this section as a layer")
	needAny("z-raft SKILL.md", zraft,
		"refuses a raft that `./zn start` would refuse for its order",
		"refuses a raft that `zn start` would refuse for its order",
	)
	needAny("z-raft SKILL.md", zraft,
		"`./zn ready` and `./zn work` refuse the same faults of the Order's text",
		"`zn ready` and `zn work` refuse the same faults of the Order's text",
	)

	cwLesson := readFile(t, filepath.Join(top, "z-nile/skills/z-raft/lessons/cross-raft-order-written-in-both.md"))
	need("cross-raft-order-written-in-both.md", cwLesson, "under `## Cross-raft waits`")

	onceLesson := readFile(t, filepath.Join(top, "z-nile/skills/z-raft/lessons/order-names-members-once.md"))
	forbid("order-names-members-once.md", onceLesson, "`./zn status <R> prepared` and `ready` do not run it")
	need("order-names-members-once.md", onceLesson, "trackerfmt.OrderSection")

	raftTmpl := readFile(t, filepath.Join(top, "z-nile/templates/raft/doc.md"))
	iOrder := strings.Index(raftTmpl, "## Order & dependencies")
	iCW := strings.Index(raftTmpl, "## Cross-raft waits")
	iExp := strings.Index(raftTmpl, "## Experiments phase")
	if !(iOrder >= 0 && iCW > iOrder && iExp > iCW) {
		t.Errorf("templates/raft/doc.md must place ## Cross-raft waits between ## Order & dependencies and ## Experiments phase (got %d, %d, %d)", iOrder, iCW, iExp)
	}
	orderBody := sectionBody(raftTmpl, "Order & dependencies")
	cwBody := sectionBody(raftTmpl, "Cross-raft waits")
	need("templates/raft/doc.md Order", orderBody, "Member ids only, each once")
	need("templates/raft/doc.md Cross-raft waits", cwBody, "Write None. when there are none.")
	if hit := anyIDRe.FindString(orderBody); hit != "" {
		t.Errorf("templates/raft/doc.md Order comment names live id %q", hit)
	}
	if hit := anyIDRe.FindString(cwBody); hit != "" {
		t.Errorf("templates/raft/doc.md Cross-raft waits comment names live id %q", hit)
	}

	promptTmpl := readFile(t, filepath.Join(top, "z-nile/templates/prompt.md"))
	pOrder := strings.Index(promptTmpl, "### Order & dependencies")
	pCW := strings.Index(promptTmpl, "### Cross-raft waits")
	if !(pOrder >= 0 && pCW > pOrder) {
		t.Errorf("templates/prompt.md must place ### Cross-raft waits after ### Order & dependencies (got %d, %d)", pOrder, pCW)
	}
	need("templates/prompt.md", promptTmpl, "{{CROSS_RAFT}}")
}

func TestAC4_NonEmptyPreparedBacklogRaftsValid(t *testing.T) {
	top := znRoot(t)
	issueDeps := make(map[string][]string)
	issueRaft := make(map[string]string)

	issueFiles, err := filepath.Glob(filepath.Join(top, ".trackers/*/issues/*/*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range issueFiles {
		base := filepath.Base(p)
		if !strings.HasSuffix(base, ".md") || !issueIDRe.MatchString(strings.TrimSuffix(base, ".md")) || len(base) != 8 {
			continue
		}
		txt := readFile(t, p)
		id := frontField(txt, "id")
		if id == "" {
			id = strings.TrimSuffix(base, ".md")
		}
		issueRaft[id] = frontField(txt, "raft")
		issueDeps[id] = issueIDRe.FindAllString(frontField(txt, "depends_on"), -1)
	}

	raftFiles, err := filepath.Glob(filepath.Join(top, ".trackers/*/rafts/R*/R*.md"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(raftFiles)
	for _, rp := range raftFiles {
		txt := readFile(t, rp)
		st := frontField(txt, "status")
		if !strings.HasPrefix(st, "prepared") {
			continue
		}
		rid := frontField(txt, "id")
		members := make(map[string]bool)
		for id, r := range issueRaft {
			if r == rid {
				members[id] = true
			}
		}
		if len(members) == 0 {
			continue // empty orphan rafts are already refused by ready as "has no member issues"
		}
		sec := sectionBody(txt, "Order & dependencies")
		named := issueIDRe.FindAllString(sec, -1)
		seen := make(map[string]int, len(named))
		for i, id := range named {
			if _, dup := seen[id]; dup {
				t.Errorf("%s (%s): %s is listed twice in Order", rid, rp, id)
				break
			}
			if !members[id] {
				t.Errorf("%s (%s): %s is in Order and is not a member", rid, rp, id)
				break
			}
			seen[id] = i + 1
		}
		for _, id := range named {
			for _, dep := range issueDeps[id] {
				if !members[dep] {
					continue
				}
				at := seen[dep]
				if at == 0 || at > seen[id] {
					t.Errorf("%s (%s): %s is listed before %s, which it depends on", rid, rp, id, dep)
				}
			}
		}
	}
}
