package porttest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func portNormalizeContract(s string) string {
	n := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func portCanonCheckSh(s string) string {
	n := portNormalizeContract(s)
	n = strings.ReplaceAll(n, "/issues/active/", "/issues/")
	n = strings.ReplaceAll(n, "/issues/done/", "/issues/")
	n = strings.ReplaceAll(n, "/rafts/active/", "/rafts/")
	n = strings.ReplaceAll(n, "/rafts/done/", "/rafts/")
	return n
}

func portSectionBody(text, heading string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	target := "## " + heading
	start := -1
	for i, line := range lines {
		if line == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	acc := make([]string, 0)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		acc = append(acc, lines[i])
	}
	return strings.Join(acc, "\n")
}

var (
	portContractDeclRe = regexp.MustCompile(`(?m)\bcontractHeads\s*=\s*\[\]string\{([^}]*)\}`)
	portContractHeadRe = regexp.MustCompile(`"([^"]+)"`)
)

func portContractHeads(top string) []string {
	candidates := []string{
		filepath.Join(top, "internal", "trackerfmt", "contract.go"),
		filepath.Join(top, "go", "internal", "trackerfmt", "contract.go"),
		filepath.Join(top, "z-nile", "go", "internal", "trackerfmt", "contract.go"),
		filepath.Join(portFilesHome(top), "go", "internal", "trackerfmt", "contract.go"),
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		m := portContractDeclRe.FindStringSubmatch(string(raw))
		if m == nil {
			panic(fmt.Sprintf("contractHeads declaration missing in %s", p))
		}
		matches := portContractHeadRe.FindAllStringSubmatch(m[1], -1)
		heads := make([]string, 0, len(matches))
		for _, hm := range matches {
			heads = append(heads, hm[1])
		}
		if len(heads) == 0 {
			panic(fmt.Sprintf("contractHeads declaration empty in %s", p))
		}
		return heads
	}
	panic(fmt.Sprintf("trackerfmt/contract.go not found from %s", top))
}

func portExplainerHTML(top, id, doc, checkSh string, specs map[string]string) string {
	normDoc := portNormalizeContract(doc)
	heads := portContractHeads(top)
	secParts := make([]string, 0, len(heads))
	for _, h := range heads {
		secParts = append(secParts, "## "+h+"\n"+portSectionBody(normDoc, h))
	}
	design := portNormalizeContract(strings.Join(secParts, "\n"))
	ck := portCanonCheckSh(checkSh)
	chunks := []string{
		fmt.Sprintf("design\n%d\n%s", len(design), design),
		fmt.Sprintf("check.sh\n%d\n%s", len(ck), ck),
	}
	specNames := make([]string, 0, len(specs))
	for k := range specs {
		specNames = append(specNames, k)
	}
	sort.Strings(specNames)
	for _, k := range specNames {
		v := portNormalizeContract(specs[k])
		chunks = append(chunks, fmt.Sprintf("%s\n%d\n%s", k, len(v), v))
	}
	sum := sha256.Sum256([]byte(strings.Join(chunks, "\n")))
	hash := hex.EncodeToString(sum[:])
	changesHTML := "<p>No touched modules listed in fixture doc.</p>"
	if body := portSectionBody(normDoc, "Design"); strings.Contains(body, "### Touched modules") {
		changesHTML = "<p>" + strings.ReplaceAll(strings.ReplaceAll(body, "&", "&amp;"), "<", "&lt;") + "</p>"
	}
	return fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>%s</title></head><body>
<section id="idea"><p>Test fixture approval page.</p></section>
<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>
<section id="changes">%s</section>
<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>
<section id="choices"><div class="choice"><ul class="pros"><li>simple</li></ul><ul class="cons"><li>fixture only</li></ul></div></section>
</body></html>
`, hash, id, changesHTML)
}

func (f *fx) seedExplainer(id string) {
	f.t.Helper()
	dir := filepath.Join(f.main, filepath.FromSlash(portItems+id))
	docRaw, err := os.ReadFile(filepath.Join(dir, id+".md"))
	if err != nil {
		s := portSeed()
		docRaw = []byte(s[portItems+id+"/"+id+".md"])
	}
	ckRaw, err := os.ReadFile(filepath.Join(dir, "check.sh"))
	if err != nil {
		s := portSeed()
		ckRaw = []byte(s[portItems+id+"/check.sh"])
	}
	specs := map[string]string{}
	if entries, err := os.ReadDir(filepath.Join(dir, "acceptance")); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".spec.luau") {
				if raw, err := os.ReadFile(filepath.Join(dir, "acceptance", e.Name())); err == nil {
					specs[e.Name()] = string(raw)
				}
			}
		}
	}
	f.openers()
	f.seed(map[string]string{portItems + id + "/explainer.html": portExplainerHTML(f.top, id, string(docRaw), string(ckRaw), specs)})
}

func one(args ...string) step { return step{args: args} }

func within(dir string, args ...string) step { return step{in: dir, args: args} }

const (
	tree    = ".worktree/job"
	capTree = ".worktree/capture-x"
)

// portCases are the goldens, by command.
func portCases() []portCase {
	all := [][]portCase{trackerCases(), landCases(), boardCases(), scriptCases(), workCases(), watchCases(), dispatchCases(), guardCases(), cacheCases()}
	out := []portCase{}
	for _, cs := range all {
		out = append(out, cs...)
	}
	return out
}

func trackerCases() []portCase {
	return []portCase{
		{name: "sync/behind", run: func(f *fx) {
			f.elsewhere(map[string]string{"z-nile/lib/x.sh": "# moved\n"})
			f.zn(one("sync"))
			f.showGit("", "log", "--format=%s")
			f.showGit("", "status", "--short")
		}},
		{name: "sync/fetch-only", run: func(f *fx) {
			f.elsewhere(map[string]string{"z-nile/lib/x.sh": "# moved\n"})
			f.zn(one("sync", "--fetch"))
			f.showGit("", "log", "--format=%s")
		}},
		{name: "sync/in-a-worktree", run: func(f *fx) {
			f.worktree("job")
			f.elsewhere(map[string]string{"z-nile/lib/x.sh": "# moved\n"})
			f.zn(within(tree, "sync"))
			f.showGit("", "log", "--format=%s", "main")
			f.showGit(tree, "log", "--format=%s")
		}},
		{name: "go-status/lists", run: func(f *fx) {
			f.seed(portEngine)
			f.zn(one("go-status"))
			f.zn(one("go-status", "extra"))
		}},
		{name: "renumber/next", run: func(f *fx) {
			f.worktree("job")
			f.zn(within(tree, "renumber", "c0010"))
			f.showGit(tree, "status", "--short")
			f.show(tree + "/" + portItems + "c0020/c0020.md")
			f.remote()
		}},
		{name: "renumber/given", run: func(f *fx) {
			f.worktree("job")
			f.zn(within(tree, "renumber", "c0011", "c0015"))
			f.show(tree+"/"+portItems+"d0012/d0012.md", tree+"/"+portItems+"c0015/check.sh")
		}},
		{name: "renumber/copy", run: func(f *fx) {
			f.seed(map[string]string{portItems + "done/c0010/c0010.md": portDoc("c0010", "The other copy", "other-copy", "active-sunny-heron-crimson", "ready"),
				portItems + "done/c0010/check.sh": portCheck})
			f.worktree("job")
			f.zn(within(tree, "renumber", portItems+"done/c0010/", "c0016"))
			f.showGit(tree, "status", "--short")
		}},
		{name: "renumber/refused", run: func(f *fx) {
			f.zn(one("renumber", "c0010"))
			f.worktree("job")
			f.zn(within(tree, "renumber"))
			f.zn(within(tree, "renumber", "c0010", "f0015"))
			f.zn(within(tree, "renumber", "c0010", "c0011"))
			f.zn(within(tree, "renumber", "c0999"))
			f.zn(within(tree, "renumber", "z-nile/lib"))
		}},
		{name: "compact/renumbers", run: func(f *fx) {
			f.worktree("job")
			f.zn(within(tree, "compact", "--force"))
			f.showGit(tree, "log", "--format=%s")
			f.showGit(tree, "show", "--name-status", "--format=", "HEAD")
			f.show(tree+"/.trackers/compaction.txt", tree+"/.trackers/next")
		}},
		{name: "compact/refused", run: func(f *fx) {
			f.zn(one("compact"))
			f.worktree("job")
			f.write(f.main+"/"+tree+"/dirt.txt", "x\n")
			f.zn(within(tree, "compact"))
			f.git(f.main+"/"+tree, "add", "-A")
			f.git(f.main+"/"+tree, "commit", "-qm", "own")
			f.zn(within(tree, "compact"))
		}},
		{name: "compact/busy-branch", run: func(f *fx) {
			other := f.worktree("other")
			f.write(other+"/"+portItems+"c0010/note.md", "x\n")
			f.git(other, "add", "-A")
			f.git(other, "commit", "-qm", "busy")
			f.worktree("job")
			f.zn(within(tree, "compact"))
		}},
		{name: "remap/after-compaction", run: func(f *fx) {
			f.worktree("job")
			f.write(f.main+"/"+tree+"/"+portItems+"c0017/c0017.md", portDoc("c0017", "Own chore", "own-chore", "new-amber-walrus-copper", "draft", "tributary: stream"))
			f.write(f.main+"/"+tree+"/"+portItems+"c0017/check.sh", portCheck)
			f.git(f.main+"/"+tree, "add", "-A")
			f.git(f.main+"/"+tree, "commit", "-qm", "own item, about c0011")
			second := f.worktree("second")
			f.zn(step{in: ".worktree/second", args: []string{"compact", "--force"}})
			f.git(second, "push", "-q", "origin", "HEAD:main")
			f.zn(within(tree, "remap"))
			f.showGit(tree, "log", "--first-parent", "--format=%s") // each side alone: their order together is by the second
			f.showGit(tree, "log", "--format=%s", "HEAD^2")
			f.showGit(tree, "ls-files", ".trackers")
			f.show(tree + "/.trackers/next")
		}},
		{name: "remap/nothing-compacted", run: func(f *fx) {
			f.zn(one("remap"))
			f.worktree("job")
			f.zn(within(tree, "remap"))
		}},
		{name: "migrate/legacy", run: func(f *fx) {
			doc := strings.Replace(portDoc("c0013", "Legacy", "", "new-amber-walrus-copper", "draft"), "slug: \n", "", 1)
			f.seed(map[string]string{portItems + "c0013/c0013-legacy-name.md": doc, portItems + "c0014/c0014-bare.md": "no front\n"})
			f.zn(one("migrate"))
			f.worktree("job")
			f.zn(within(tree, "migrate"))
			f.showGit(tree, "status", "--short")
			f.show(tree + "/" + portItems + "c0013/c0013.md")
			f.zn(within(tree, "migrate"))
		}},
	}
}

// approve records the approval of a prepared design at a terminal, as a person does, and brings the main checkout up to it.
func (f *fx) approve(id string) {
	f.t.Helper()
	f.engine()
	if _, err := os.Stat(filepath.Join(f.main, filepath.FromSlash(portItems+id+"/explainer.html"))); err != nil {
		f.seedExplainer(id)
	}
	f.zn(step{tty: true, args: []string{"approve", id}})
	f.git(f.main, "pull", "-q", "--ff-only")
}

// engine gives the main checkout the Luau original's engine: its approve starts the engine of the checkout it acts in.
func (f *fx) engine() {
	f.t.Helper()
	if f.luau != "" { // approve starts the engine of the checkout it acts in: git never sees these files
		f.write(f.main+"/.git/info/exclude", "/z-nile/engine/*.luau\n/z-nile/engine/cmd/\n/z-nile/engine/data/\n/z-nile/lib/*.luau\n")
		for _, rel := range []string{"z-nile/engine", "z-nile/lib"} {
			f.copyFiles(rel, func(name string) bool { return strings.HasSuffix(name, ".luau") })
		}
	}
}

// approvalRun is the id of the one approval run a case has made.
func (f *fx) approvalRun() string {
	f.t.Helper()
	runs, err := os.ReadDir(f.main + "/.cache/approve")
	if err != nil || len(runs) != 1 {
		f.t.Fatalf("want one approval run, got %v (%v)\n%s", runs, err, f.out.String())
	}
	return runs[0].Name()
}

func landCases() []portCase {
	capture := func(f *fx) string {
		wt := f.worktree("capture-x")
		f.write(wt+"/"+portItems+"c0010/c0010.md", strings.Replace(portSeed()[portItems+"c0010/c0010.md"], "- The first-chore is missing.", "- The first chore is missing, and nobody noticed.", 1))
		f.git(wt, "commit", "-qam", "tracker: reword c0010")
		return wt
	}
	return []portCase{
		{name: "land/capture", run: func(f *fx) {
			capture(f)
			f.zn(within(capTree, "land"))
			f.remote()
		}},
		{name: "land/behind", run: func(f *fx) {
			capture(f)
			f.elsewhere(map[string]string{"z-nile/lib/x.sh": "# moved\n"})
			f.zn(within(capTree, "land"))
			f.remote()
		}},
		{name: "land/message", run: func(f *fx) {
			capture(f)
			f.zn(within(capTree, "land", "-m", "tracker: say c0010 plainly"))
			f.remote()
		}},
		{name: "land/red-gate", run: func(f *fx) {
			capture(f)
			f.write(f.fake+"/gate-red", "FAIL something\n")
			f.zn(within(capTree, "land"))
			f.remote()
		}},
		{name: "land/refused", run: func(f *fx) {
			f.zn(one("land"))
			f.worktree("job")
			f.zn(within(tree, "land"))
			wt := f.worktree("capture-x")
			f.zn(within(capTree, "land"))
			f.write(wt+"/dirt.txt", "x\n")
			f.zn(within(capTree, "land"))
			f.zn(within(capTree, "land", "extra", "--bogus"))
		}},
		{name: "land/a-design", run: func(f *fx) {
			wt := f.worktree("capture-x")
			f.write(wt+"/"+portItems+"c0010/c0010.md", portDoc("c0010", "First chore", "first-chore", "prepared-amber-walrus-copper", "ready", "tributary: stream"))
			f.git(wt, "commit", "-qam", "tracker: prep c0010 First chore")
			f.zn(within(capTree, "land"))
			f.remote()
		}},
		{name: "approve/refused", run: func(f *fx) {
			f.zn(one("approve", "c0011"))
			f.zn(step{env: []string{"ZN_DISPATCH=1"}, args: []string{"approve", "c0011"}})
			f.zn(step{env: []string{"CLAUDE_CODE_SESSION_ID=abc"}, args: []string{"approve", "c0011"}})
			f.zn(step{env: []string{"ZN_APPROVE_SESSION=S1"}, args: []string{"approve", "c0011"}})
			f.zn(one("approve", "R0020", "--check"))
			f.zn(one("approve"))
			f.zn(one("approve", "c0011", "--check", "--publish"))
			f.zn(one("approve", "c0011", "--nope"))
		}},
		{name: "approve/check", run: func(f *fx) {
			f.zn(one("approve", "c0011", "--check"))
			f.zn(one("approve", "c0010", "--check"))
			f.zn(one("approve", "c0999", "--check"))
			f.worktree("job")
			f.zn(within(tree, "approve", "c0011", "--check"))
		}},
		{name: "approve/records", run: func(f *fx) {
			f.seedExplainer("c0011")
			f.approve("c0011")
			f.show(portItems + "c0011/approval.md")
			f.remote()
			f.zn(one("approve", "c0011", "--check"))
			f.zn(step{tty: true, args: []string{"approve", "c0010"}})
			f.seed(map[string]string{portItems + "c0011/check.sh": "#!/usr/bin/env bash\ncheck \"AC1: it holds\" false\nfinish\n"})
			f.zn(one("approve", "c0011", "--check"))
		}},
		{name: "approve/publish", run: func(f *fx) {
			f.engine()
			f.seedExplainer("c0011")
			f.git(f.origin, "config", "receive.hideRefs", "refs/heads/main") // origin takes no push to main
			f.zn(step{tty: true, args: []string{"approve", "c0011"}})
			f.remote()
			f.git(f.origin, "config", "--unset", "receive.hideRefs")
			f.zn(one("approve", "c0011", "--check"))
			f.zn(step{tty: true, args: []string{"approve", "c0011", "--publish"}})
			f.remote()
			f.zn(one("approve", "c0011", "--check"))
		}},
		{name: "approve/walk", run: func(f *fx) {
			f.seed(map[string]string{portItems + "c0011/guesses.md": "# guesses\n- G1 (design, 2026-01-04): Which file holds it Chose: x.sh Why: it is there\n"})
			f.zn(one("approve", "--help"))
			f.zn(one("approve", "c0011", "--queue"))
			f.zn(one("approve", "--walk", "c0011", "--queue"))
			run := f.approvalRun()
			f.show(".cache/approve/"+run+"/queue.tsv", ".cache/approve/"+run+"/brief.md")
			for _, args := range [][]string{
				{"c0011", "change", "--stage", "design", "--guess", "G1", "--note", "use another file", "--lesson", "name the file", "--ask", "does every design name its file?", "--into", "z-design/name-the-file"},
				{"c0011", "approve", "--note", "fine"}, {"c0011", "change", "--stage", "nowhere", "--note", "x"}, {"c0011", "change", "--stage", "design"},
				{"c0010", "approve"}, {"c0011", "maybe"}, {"c0011", "approve", "--guess", "G9"}, {"c0011", "approve", "--guess", "none"},
			} {
				f.zn(step{args: append([]string{"approve", "--ruling", run}, args...)})
			}
			f.zn(step{env: []string{"ZN_DISPATCH=1"}, args: []string{"approve", "--ruling", run, "c0011", "approve"}})
			f.show(".cache/approve/" + run + "/rulings.tsv")
			f.zn(one("approve", "--apply", run, "--check"))
		}},
		{name: "approve/apply", run: func(f *fx) {
			f.engine()
			f.seedExplainer("c0011")
			f.zn(one("approve", "--queue"))
			run := f.approvalRun()
			f.zn(one("approve", "--ruling", run, "c0011", "approve"))
			f.zn(step{tty: true, args: []string{"approve", "--apply", run}})
			f.show(".cache/approve/" + run + "/applied.tsv")
			f.zn(step{tty: true, args: []string{"approve", "--apply", run}})
			f.remote()
		}},
		{name: "approve/starts-the-walk", run: func(f *fx) {
			f.write(f.fake+"/mode", "ok")
			f.zn(step{tty: true, env: []string{"ZN_CLI=claude"}, args: []string{"approve", "--walk", "c0011"}})
			f.show("../fakes/log")
		}},
		{name: "approve/queue", run: func(f *fx) {
			f.zn(one("approve", "--queue"))
			f.zn(one("approve", "--queue", "--json"))
			f.zn(one("approve", "--next"))
			f.zn(one("approve", "--ruling", "c0011", "ok"))
			f.zn(one("approve", "--apply", "S1"))
		}},
	}
}

// said is the stream in which the fake CLI answers text.
func said(text string) string {
	b, err := json.Marshal(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": text,
		"modelUsage": map[string]any{"m": map[string]any{"inputTokens": 10, "outputTokens": 3}}})
	if err != nil {
		panic(err)
	}
	return string(b) + "\n"
}

var boardData = regexp.MustCompile(`(?s)\x3cscript[^>]*id="board-data"[^>]*>(.*?)\x3c/script>`)

// portBoard is the data block of a board page as indented JSON; dated says whether the facts that depend on today
// (charts, stats, the clock) are kept: a golden cannot hold them, TestPortBothForms compares them live.
func portBoard(t testing.TB, path string, dated bool) string {
	t.Helper()
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := boardData.FindSubmatch(page)
	if m == nil {
		t.Fatalf("%s holds no board-data block", path)
	}
	var data map[string]any
	if err := json.Unmarshal(m[1], &data); err != nil {
		t.Fatalf("board-data: %v", err)
	}
	delete(data, "asOf")
	if !dated {
		delete(data, "charts")
		delete(data, "stats")
		delete(data, "kzone")
	}
	text, err := json.MarshalIndent(data, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(text) + "\n"
}

func TestPortBoard(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "board.html")
	html := `<!doctype html><script id="board-data">{"asOf":"2026-12-26","charts":[1],"stats":{"open":1},"kzone":"active","title":"board"}</script>`
	if err := os.WriteFile(path, []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	var undated map[string]any
	if err := json.Unmarshal([]byte(portBoard(t, path, false)), &undated); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"asOf", "charts", "stats", "kzone"} {
		if _, ok := undated[k]; ok {
			t.Errorf("dated=false kept volatile key %q", k)
		}
	}
	if undated["title"] != "board" {
		t.Errorf("dated=false title = %v, want board", undated["title"])
	}
	var dated map[string]any
	if err := json.Unmarshal([]byte(portBoard(t, path, true)), &dated); err != nil {
		t.Fatal(err)
	}
	if _, ok := dated["asOf"]; ok {
		t.Errorf("dated=true kept asOf")
	}
	for _, k := range []string{"charts", "stats", "kzone"} {
		if _, ok := dated[k]; !ok {
			t.Errorf("dated=true dropped key %q", k)
		}
	}
}

func boardCases() []portCase {
	return []portCase{
		{name: "board/out", run: func(f *fx) {
			f.zn(one("board", "--out", ".cache/b.html"))
			f.out.WriteString("--- board data\n" + portBoard(f.t, f.main+"/.cache/b.html", false))
		}},
		{name: "board/default-and-open", run: func(f *fx) {
			f.zn(one("board", "--open"))
			f.show("../fakes/log")
			f.zn(one("board", "--open", "-O"))
		}},
		{name: "idea/draft-and-challenge", run: func(f *fx) {
			f.worktree("job")
			f.write(f.fake+"/mode", "prose")
			for i, text := range []string{
				"## Problem\n- The first chore is missing, plainly.\n\n## Solution\n- Add the first chore.\n\n## Non-goals\n- A second chore.\n",
				"## Findings\n- F1: Plainly is not checkable.\n\n## Verdict\nrevise\n",
				"## Problem\n- The first chore is missing.\n\n## Solution\n- Add the first chore.\n\n## Non-goals\n- A second chore.\n\n## Answers\n- F1: revised\n",
			} {
				f.write(fmt.Sprintf("%s/prose-%d", f.fake, i+1), said(text))
			}
			f.zn(step{in: tree, env: []string{"ZN_CLI=claude"}, args: []string{"idea", "c0010", "--text", "the thing is missing"}})
			f.showGit(tree, "status", "--short")
			f.show(tree+"/"+portItems+"c0010/c0010.md", tree+"/"+portItems+"c0010/idea-review-001.md", tree+"/"+portItems+"c0010/idea-refute-001.md")
		}},
		{name: "idea/refused", run: func(f *fx) {
			f.zn(one("idea", "c0010"))
			f.worktree("job")
			f.zn(within(tree, "idea"))
			f.zn(within(tree, "idea", "c0999"))
			f.zn(within(tree, "idea", "c0010", "--cli", "nothere"))
		}},
	}
}
