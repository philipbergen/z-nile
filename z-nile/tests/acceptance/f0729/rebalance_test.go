package f0729_test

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

func znBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0729_ZN"); p != "" {
		return p
	}
	t.Fatal("F0729_ZN is not set (run via check.sh or pass F0729_ZN=<path-to-zn>)")
	return ""
}

func cleanEnv(t *testing.T) []string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts)+1)
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		kept = append(kept, filepath.Dir(rg))
	}
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		kept = append(kept, "/usr/bin", "/bin")
	}
	return []string{
		"PATH=" + strings.Join(kept, string(os.PathListSeparator)),
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Fixture User",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture User",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"ZN_LIVE=off",
		"PICKMAN_PUBLISH=0",
	}
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return outBuf.String(), errBuf.String(), ee.ExitCode()
		}
		t.Fatalf("%s %v failed: %v", name, args, err)
	}
	return outBuf.String(), errBuf.String(), 0
}

func findRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		if st, err := os.Stat(rg); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return rg
		}
	}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		cand := filepath.Join(p, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("could not find real git binary on PATH")
	return ""
}

func runGit(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	if _, stderr, code := runCmd(t, dir, env, findRealGit(t), args...); code != 0 {
		t.Fatalf("git %v exit %d: %s", args, code, stderr)
	}
}

func initRepoWithOrigin(t *testing.T) (repo, wt string, env []string) {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repo = filepath.Join(base, "repo")
	wt = filepath.Join(base, "wt")
	env = cleanEnv(t)

	runGit(t, base, env, "init", "--bare", origin)
	runGit(t, base, env, "init", "-b", "main", repo)
	runGit(t, repo, env, "remote", "add", "origin", origin)

	writeFile(t, repo, "z-nile/projects.toml",
		"[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n"+
			"[[project]]\nname = \"other\"\nroot = \".trackers/other\"\n")
	writeFile(t, repo, ".trackers/next", "issue 100 alpha-bravo-charlie\nraft 20 delta-echo-foxtrot\n")
	writeFile(t, repo, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Routing, queue, and dispatch workers.\"\n\n"+
			"[[tributary]]\nname = \"beta\"\npurpose = \"Board views, charts, and visual layouts.\"\n")
	writeFile(t, repo, ".trackers/other/tributaries.toml",
		"[[tributary]]\nname = \"gamma\"\npurpose = \"Other project work.\"\n")
	return repo, wt, env
}

func commitAndPush(t *testing.T, repo string, env []string, msg string) {
	t.Helper()
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-m", msg)
	runGit(t, repo, env, "push", "-u", "origin", "main")
}

func issueDoc(id, title, status, extraFront, problem, solution string) string {
	var b strings.Builder
	b.WriteString("---\nid: " + id + "\ntype: feature\ntitle: " + title + "\nslug: " + id + "\n")
	b.WriteString("design: draft\ncreated: 2026-12-21\nstatus: " + status + "\n")
	b.WriteString(extraFront)
	b.WriteString("---\n\n# " + id + ": " + title + "\n\n## Problem\n" + problem + "\n\n## Solution\n" + solution + "\n")
	return b.String()
}

func TestF0729AC1_PreviewSelectsOnlyUnassignedOrAbsent(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	repo, _, env := initRepoWithOrigin(t)

	docEmpty := issueDoc("f0001", "Dispatch queue", "new-a-b-c", "tributary: \n", "Dispatch queue item.", "Use queue.")
	docAbsent := issueDoc("f0002", "Board charts", "prepared-a-b-c", "tributary: removed-trib\n", "Board chart view.", "Render chart.")
	docUnsorted := issueDoc("f0003", "Visual layouts", "new-d-e-f", "tributary: unsorted\n", "Visual layout.", "Align grid.")
	docValid := issueDoc("f0004", "Keep valid", "new-g-h-i", "tributary: alpha\n", "Routing item.", "Stay put.")

	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md", docEmpty)
	writeFile(t, repo, ".trackers/demo/issues/f0002/f0002.md", docAbsent)
	writeFile(t, repo, ".trackers/demo/issues/f0003/f0003.md", docUnsorted)
	writeFile(t, repo, ".trackers/demo/issues/f0004/f0004.md", docValid)
	commitAndPush(t, repo, env, "seed")

	stdout, stderr, code := runCmd(t, repo, env, zn, "rebalance-tributaries")
	if code != 0 {
		t.Fatalf("preview exit %d: stderr=%s stdout=%s", code, stderr, stdout)
	}
	for _, want := range []string{
		"demo: f0001 unsorted -> alpha",
		"demo: f0002 removed-trib -> beta",
		"demo: f0003 unsorted -> beta",
		"3 proposed",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("preview missing %q in:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "f0004") {
		t.Errorf("preview must not select already-valid ticket f0004:\n%s", stdout)
	}
	if got := readFile(t, repo, ".trackers/demo/issues/f0001/f0001.md"); got != docEmpty {
		t.Errorf("preview modified f0001.md:\n%s", got)
	}
	if got := readFile(t, repo, ".trackers/demo/issues/f0002/f0002.md"); got != docAbsent {
		t.Errorf("preview modified f0002.md:\n%s", got)
	}

	// Empty case: when only valid tickets exist, print nothing to rebalance.
	repoEmpty, _, envEmpty := initRepoWithOrigin(t)
	writeFile(t, repoEmpty, ".trackers/demo/issues/f0004/f0004.md", docValid)
	commitAndPush(t, repoEmpty, envEmpty, "seed valid")
	outEmpty, errEmpty, codeEmpty := runCmd(t, repoEmpty, envEmpty, zn, "rebalance-tributaries")
	if codeEmpty != 0 {
		t.Fatalf("empty preview exit %d: %s", codeEmpty, errEmpty)
	}
	if strings.TrimSpace(outEmpty) != "rebalance-tributaries: nothing to rebalance" {
		t.Errorf("empty preview stdout = %q, want %q", strings.TrimSpace(outEmpty), "rebalance-tributaries: nothing to rebalance")
	}
}

func TestF0729AC2_SkipsNonIdleClosedPreparingRaftedAndPinned(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	repo, _, env := initRepoWithOrigin(t)

	writeFile(t, repo, ".trackers/demo/issues/active/f0001/f0001.md",
		issueDoc("f0001", "Active item", "active-a-b-c", "tributary: \n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/done/f0002/f0002.md",
		issueDoc("f0002", "Done item", "done-a-b-c", "tributary: \n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/retired/f0003/f0003.md",
		issueDoc("f0003", "Retired item", "new-a-b-c", "tributary: \n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/f0004/f0004.md",
		issueDoc("f0004", "Closed item", "closed-a-b-c", "tributary: \nwont_do: obsolete\n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/f0005/f0005.md",
		issueDoc("f0005", "Preparing item", "preparing-a-b-c", "tributary: \n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/rafts/R0010/R0010.md",
		"---\nid: R0010\ntype: feature\ntitle: Live raft\nslug: live-raft\nissues: [f0006]\ntributary: alpha\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\n---\n\n# R0010\n")
	writeFile(t, repo, ".trackers/demo/issues/f0006/f0006.md",
		issueDoc("f0006", "Raft member", "new-a-b-c", "raft: R0010\ntributary: \n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/f0007/f0007.md",
		issueDoc("f0007", "Pinned absent", "new-a-b-c", "tributary: custom-pin\ntributary_pinned: true\n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/f0008/f0008.md",
		issueDoc("f0008", "Valid trib", "new-a-b-c", "tributary: beta\n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/f0009/f0009.md",
		issueDoc("f0009", "Eligible routing", "new-a-b-c", "tributary: \n", "Routing worker.", "Route."))
	commitAndPush(t, repo, env, "seed skips")

	stdout, stderr, code := runCmd(t, repo, env, zn, "rebalance-tributaries")
	if code != 0 {
		t.Fatalf("preview exit %d: stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "demo: f0009 unsorted -> alpha") || !strings.Contains(stdout, "1 proposed") {
		t.Errorf("expected only f0009 proposed, got:\n%s", stdout)
	}
	for _, skipped := range []string{"f0001", "f0002", "f0003", "f0004", "f0005", "f0006", "f0007", "f0008"} {
		if strings.Contains(stdout, skipped) {
			t.Errorf("skipped ticket %s appeared in output:\n%s", skipped, stdout)
		}
	}
}

func TestF0729AC3_DeterministicPrecedenceAndFailClosedConfig(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	repo, _, env := initRepoWithOrigin(t)

	// Existing valid anchors.
	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Anchor cohort", "new-a-b-c", "cohort: grp-a\ntributary: beta\n", "p", "s"))
	writeFile(t, repo, ".trackers/demo/issues/f0002/f0002.md",
		issueDoc("f0002", "Anchor dep", "new-a-b-c", "tributary: beta\n", "p", "s"))
	// Eligible tickets exercising all 4 precedence levels:
	writeFile(t, repo, ".trackers/demo/issues/f0010/f0010.md",
		issueDoc("f0010", "Routing queue", "new-a-b-c", "cohort: grp-a\ntributary: \n", "Routing.", "Queue."))
	writeFile(t, repo, ".trackers/demo/issues/f0011/f0011.md",
		issueDoc("f0011", "Dispatch worker", "new-a-b-c", "depends_on: [f0002]\ntributary: \n", "Dispatch.", "Worker."))
	writeFile(t, repo, ".trackers/demo/issues/f0012/f0012.md",
		issueDoc("f0012", "Dispatch queue workers", "new-a-b-c", "tributary: removed-trib\n", "Dispatch queue.", "Workers."))
	writeFile(t, repo, ".trackers/demo/issues/f0013/f0013.md",
		issueDoc("f0013", "Miscellaneous item", "new-a-b-c", "depends_on: [f0012]\ntributary: \n", "Item.", "Item."))
	writeFile(t, repo, ".trackers/demo/issues/f0014/f0014.md",
		issueDoc("f0014", "Miscellaneous item", "new-a-b-c", "tributary: \n", "Item.", "Item."))
	writeFile(t, repo, ".trackers/demo/issues/f0016/f0016.md",
		issueDoc("f0016", "Standalone root", "new-a-b-c", "tributary: \n", "Root.", "Root."))
	writeFile(t, repo, ".trackers/demo/issues/f0017/f0017.md",
		issueDoc("f0017", "Charts and layouts", "new-a-b-c", "depends_on: [f0016]\ntributary: \n", "Charts.", "Layouts."))
	commitAndPush(t, repo, env, "seed precedence")

	out1, err1, code1 := runCmd(t, repo, env, zn, "rebalance-tributaries", "--project", "demo")
	if code1 != 0 {
		t.Fatalf("run 1 exit %d: %s", code1, err1)
	}
	out2, err2, code2 := runCmd(t, repo, env, zn, "rebalance-tributaries", "--project", "demo")
	if code2 != 0 {
		t.Fatalf("run 2 exit %d: %s", code2, err2)
	}
	if out1 != out2 {
		t.Fatalf("non-deterministic output:\n--- run 1 ---\n%s\n--- run 2 ---\n%s", out1, out2)
	}
	for _, want := range []string{
		"demo: f0010 unsorted -> beta (cohort:grp-a)",
		"demo: f0011 unsorted -> beta (depends_on:f0002)",
		"demo: f0012 removed-trib -> alpha (similarity:",
		"demo: f0013 unsorted -> alpha (depends_on:f0012)",
		"demo: f0014 unsorted -> alpha (fallback)",
		"demo: f0016 unsorted -> beta (depends_on:f0017)",
		"demo: f0017 unsorted -> beta (similarity:",
	} {
		if !strings.Contains(out1, want) {
			t.Errorf("missing %q in:\n%s", want, out1)
		}
	}

	// Distinctive high-IDF terms beat a long generic purpose shared by many corpus docs.
	repoDist, _, envDist := initRepoWithOrigin(t)
	writeFile(t, repoDist, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"generic\"\npurpose = \"One go tool app in the real repository for tickets and board.\"\n\n"+
			"[[tributary]]\nname = \"specific\"\npurpose = \"Heartbeat claims.\"\n")
	for _, id := range []string{"c0001", "c0002", "c0003", "c0004", "c0005"} {
		writeFile(t, repoDist, ".trackers/demo/issues/done/"+id+"/"+id+".md",
			issueDoc(id, "General tool app", "done-a-b-c", "tributary: \n",
				"One go tool app real repository tickets board.", "App."))
	}
	writeFile(t, repoDist, ".trackers/demo/issues/c0006/c0006.md",
		issueDoc("c0006", "Public github bridge", "new-a-b-c", "tributary: generic\n",
			"One go tool app.", "Bridge."))
	writeFile(t, repoDist, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Heartbeat claims", "new-a-b-c", "tributary: \n",
			"One go tool app in real repository.", "Track heartbeat claims."))
	commitAndPush(t, repoDist, envDist, "seed distinctive")
	outDist, errDist, codeDist := runCmd(t, repoDist, envDist, zn, "rebalance-tributaries", "--project", "demo")
	if codeDist != 0 {
		t.Fatalf("distinctive preview exit %d: %s", codeDist, errDist)
	}
	if !strings.Contains(outDist, "demo: f0001 unsorted -> specific (similarity:") {
		t.Errorf("expected distinctive term to beat long generic purpose, got:\n%s", outDist)
	}

	// Member centroid matches tickets even when ticket tokens do not appear in the tributary purpose.
	repoMem, _, envMem := initRepoWithOrigin(t)
	writeFile(t, repoMem, ".trackers/demo/tributaries.toml",
		"[[tributary]]\nname = \"alpha\"\npurpose = \"Unrelated alpha wording.\"\n\n"+
			"[[tributary]]\nname = \"beta\"\npurpose = \"Completely separate beta wording.\"\n")
	for _, id := range []string{"c0001", "c0002", "c0003"} {
		writeFile(t, repoMem, ".trackers/demo/issues/"+id+"/"+id+".md",
			issueDoc(id, "Bubblewrap linux sandbox", "new-a-b-c", "tributary: beta\n",
				"Run bubblewrap jail on linux.", "Isolate sandbox."))
	}
	writeFile(t, repoMem, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Bubblewrap jail", "new-a-b-c", "tributary: \n",
			"Sandbox on linux.", "Use bubblewrap."))
	commitAndPush(t, repoMem, envMem, "seed centroid")
	outMem, errMem, codeMem := runCmd(t, repoMem, envMem, zn, "rebalance-tributaries", "--project", "demo")
	if codeMem != 0 {
		t.Fatalf("centroid preview exit %d: %s", codeMem, errMem)
	}
	if !strings.Contains(outMem, "demo: f0001 unsorted -> beta (similarity:") {
		t.Errorf("expected member centroid match to beta, got:\n%s", outMem)
	}

	// Malformed tributaries.toml fails closed.
	writeFile(t, repo, ".trackers/demo/tributaries.toml", "not valid toml = [\n")
	if _, errBad, codeBad := runCmd(t, repo, env, zn, "rebalance-tributaries", "--project", "demo"); codeBad == 0 || !strings.Contains(errBad, "tributaries.toml") {
		t.Errorf("malformed tributaries.toml: exit=%d stderr=%q", codeBad, errBad)
	}

	// Empty tributaries.toml with eligible ticket fails closed.
	writeFile(t, repo, ".trackers/demo/tributaries.toml", "# empty\n")
	if _, errEmpty, codeEmpty := runCmd(t, repo, env, zn, "rebalance-tributaries", "--project", "demo"); codeEmpty == 0 || !strings.Contains(errEmpty, "tributaries.toml") {
		t.Errorf("empty tributaries.toml: exit=%d stderr=%q", codeEmpty, errEmpty)
	}

	// Missing tributaries.toml when --project explicitly names it fails closed.
	if err := os.Remove(filepath.Join(repo, ".trackers", "demo", "tributaries.toml")); err != nil {
		t.Fatal(err)
	}
	if _, errMiss, codeMiss := runCmd(t, repo, env, zn, "rebalance-tributaries", "--project", "demo"); codeMiss == 0 || !strings.Contains(errMiss, "tributaries.toml") {
		t.Errorf("missing tributaries.toml: exit=%d stderr=%q", codeMiss, errMiss)
	}
}

func TestF0729AC4_ApplyRefusesMainWritesInWorktreePreservesBytesAndIdempotent(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	repo, wt, env := initRepoWithOrigin(t)

	tribBefore := readFile(t, repo, ".trackers/demo/tributaries.toml")
	origDoc := "---\nid: f0001\ntype: feature\ntitle: Dispatch queue\nslug: dispatch-queue\n# preserve comment\ndesign: draft\ncreated: 2026-12-21\nstatus: new-a-b-c\ntributary: old-gone\n---\n\n# f0001: Dispatch queue\n\n## Problem\nDispatch queue.\n\n## Solution\nKeep body intact.\n"
	pinnedDoc := issueDoc("f0002", "Pinned ticket", "new-a-b-c", "tributary: custom\ntributary_pinned: true\n", "p", "s")
	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md", origDoc)
	writeFile(t, repo, ".trackers/demo/issues/f0002/f0002.md", pinnedDoc)
	commitAndPush(t, repo, env, "seed apply")

	// Main checkout refuses --apply and writes zero files.
	if _, errMain, codeMain := runCmd(t, repo, env, zn, "rebalance-tributaries", "--apply"); codeMain == 0 || !strings.Contains(errMain, "rebalance-tributaries --apply must run inside a worktree") {
		t.Fatalf("main checkout --apply: exit=%d stderr=%q", codeMain, errMain)
	}
	if got := readFile(t, repo, ".trackers/demo/issues/f0001/f0001.md"); got != origDoc {
		t.Fatalf("main checkout --apply modified f0001.md")
	}

	// Linked worktree applies cleanly, previews before write, preserves all other lines and body.
	runGit(t, repo, env, "worktree", "add", "-b", "rebal", wt, "main")
	outApply, errApply, codeApply := runCmd(t, wt, env, zn, "rebalance-tributaries", "--apply")
	if codeApply != 0 {
		t.Fatalf("worktree --apply exit %d: stderr=%s stdout=%s", codeApply, errApply, outApply)
	}
	previewIdx := strings.Index(outApply, "demo: f0001 old-gone -> alpha")
	appliedIdx := strings.Index(outApply, "1 applied")
	if previewIdx < 0 || appliedIdx < 0 || previewIdx >= appliedIdx {
		t.Errorf("expected preview line before applied summary, got:\n%s", outApply)
	}
	wantDoc := strings.Replace(origDoc, "tributary: old-gone", "tributary: alpha", 1)
	if got := readFile(t, wt, ".trackers/demo/issues/f0001/f0001.md"); got != wantDoc {
		t.Errorf("updated f0001.md mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, wantDoc)
	}
	if got := readFile(t, wt, ".trackers/demo/issues/f0002/f0002.md"); got != pinnedDoc {
		t.Errorf("pinned ticket f0002.md was modified")
	}
	if got := readFile(t, wt, ".trackers/demo/tributaries.toml"); got != tribBefore {
		t.Errorf("tributaries.toml was modified")
	}

	// Immediate re-run is idempotent.
	outAgain, errAgain, codeAgain := runCmd(t, wt, env, zn, "rebalance-tributaries", "--apply")
	if codeAgain != 0 || strings.TrimSpace(outAgain) != "rebalance-tributaries: nothing to rebalance" {
		t.Errorf("re-run --apply: exit=%d stdout=%q stderr=%q", codeAgain, outAgain, errAgain)
	}

	// Malformed frontmatter on an eligible ticket fails closed before writing any file.
	badDoc := "---\nid: f0003\nid: f0003\ntitle: Dup key\nstatus: new-a-b-c\ntributary: \n---\n\n# f0003\n"
	goodDoc := issueDoc("f0004", "Dispatch queue", "new-a-b-c", "tributary: \n", "Dispatch.", "Queue.")
	writeFile(t, wt, ".trackers/demo/issues/f0003/f0003.md", badDoc)
	writeFile(t, wt, ".trackers/demo/issues/f0004/f0004.md", goodDoc)
	if _, errBad, codeBad := runCmd(t, wt, env, zn, "rebalance-tributaries", "--apply"); codeBad == 0 || !strings.Contains(errBad, "f0003") {
		t.Errorf("malformed frontmatter: exit=%d stderr=%q", codeBad, errBad)
	}
	if got := readFile(t, wt, ".trackers/demo/issues/f0004/f0004.md"); got != goodDoc {
		t.Errorf("f0004.md must remain untouched when f0003.md fails frontmatter validation")
	}
}

func TestF0729AC5_ProjectScopingAndCLIUsage(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	repo, wt, env := initRepoWithOrigin(t)

	otherDoc := issueDoc("f0002", "Other item", "new-a-b-c", "tributary: \n", "Other.", "Other.")
	writeFile(t, repo, ".trackers/demo/issues/f0001/f0001.md",
		issueDoc("f0001", "Dispatch queue", "new-a-b-c", "tributary: \n", "Dispatch.", "Queue."))
	writeFile(t, repo, ".trackers/other/issues/f0002/f0002.md", otherDoc)
	commitAndPush(t, repo, env, "seed multi-project")
	runGit(t, repo, env, "worktree", "add", "-b", "scoped", wt, "main")

	stdout, stderr, code := runCmd(t, wt, env, zn, "rebalance-tributaries", "--project", "demo", "--apply")
	if code != 0 {
		t.Fatalf("scoped --apply exit %d: %s", code, stderr)
	}
	if strings.Contains(stdout, "other:") || strings.Contains(stdout, "f0002") {
		t.Errorf("scoped run touched other project:\n%s", stdout)
	}
	if got := readFile(t, wt, ".trackers/other/issues/f0002/f0002.md"); got != otherDoc {
		t.Errorf("other project ticket f0002.md was modified")
	}

	helpOut, _, helpCode := runCmd(t, wt, env, zn, "rebalance-tributaries", "--help")
	if helpCode != 0 || !strings.Contains(helpOut, "usage: ./zn rebalance-tributaries") {
		t.Errorf("--help: exit=%d stdout=%q", helpCode, helpOut)
	}

	for _, args := range [][]string{
		{"rebalance-tributaries", "--project"},
		{"rebalance-tributaries", "--project", "nope"},
		{"rebalance-tributaries", "--unknown"},
		{"rebalance-tributaries", "extra-arg"},
	} {
		_, errOut, badCode := runCmd(t, wt, env, zn, args...)
		if badCode == 0 || strings.TrimSpace(errOut) == "" {
			t.Errorf("%v: expected non-zero exit with error message, got exit=%d stderr=%q", args, badCode, errOut)
		}
	}
}

func TestF0729AC6_RegistrationAndWiring(t *testing.T) {
	t.Parallel()
	top := os.Getenv("F0729_TOP")
	if top == "" {
		t.Fatal("F0729_TOP is not set")
	}
	cmdsSrc := readFile(t, top, "z-nile/go/cmd/zn/commands.go")
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(cmdsSrc)
	if m == nil {
		t.Fatal("nativeGoCommands block not found in commands.go")
	}
	names := make([]string, 0)
	seen := make(map[string]bool)
	for _, nm := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		if seen[nm[1]] {
			t.Fatalf("duplicate command %q in nativeGoCommands", nm[1])
		}
		seen[nm[1]] = true
		names = append(names, nm[1])
	}
	if !seen["rebalance-tributaries"] {
		t.Fatalf("nativeGoCommands lacks rebalance-tributaries")
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for i := range names {
		if names[i] != sorted[i] {
			t.Fatalf("nativeGoCommands is not sorted at index %d: got %q want %q", i, names[i], sorted[i])
		}
	}
	if wave := readFile(t, top, "z-nile/go/cmd/zn/wave_d1.go"); !strings.Contains(wave, `"rebalance-tributaries"`) {
		t.Errorf("wave_d1.go does not wire rebalance-tributaries")
	}
	if mainSrc := readFile(t, top, "z-nile/go/cmd/zn/main.go"); !strings.Contains(mainSrc, "rebalance-tributaries") {
		t.Errorf("main.go usage does not document rebalance-tributaries")
	}
	if renderSrc := readFile(t, top, "z-nile/go/internal/cmd/stateutil/render.go"); !strings.Contains(renderSrc, "rebalance-tributaries") {
		t.Errorf("stateutil/render.go UsageText does not document rebalance-tributaries")
	}
}
