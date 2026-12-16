// f0618 AC1: internal/gitx batched plumbing and merge-tree, internal/plumbing staging, prep path and entry validation,
// and the Git >= 2.38 floor. SEQUESTERED. check.sh copies z-nile/go into .cache and runs this file there as an
// external test of internal/gitx (a module outside znile may not import znile/internal/*: Go refuses it).
package gitx_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/doctor"
	"znile/internal/gitx"
	"znile/internal/plumbing"
	"znile/internal/trackerstate"
)

func f18Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func f18Write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

const f18Doc = "---\nid: c0010\ntype: chore\ntitle: First\nslug: first\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\nrisk: normal\ncreated: 2026-12-15\nidea: challenged\nstatus: new-amber-otter-lynx\n---\n\n# c0010\n\n## Problem\nInitial.\n"

// f18Luaurc is the tracker root's alias file: its values are relative to the root.
const f18Luaurc = "{\n  \"languageMode\": \"strict\",\n  \"aliases\": {\n    \"tests\": \"../../z-nile/tests\",\n    \"logic\": \"../../pickman/src/shared/Logic\"\n  }\n}\n"

// f18Repo is a bare origin and its clone holding one backlog issue, c0010, on main.
func f18Repo(t *testing.T) (repo, base, baseTree string) {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo = filepath.Join(tmp, "main")
	f18Git(t, tmp, "init", "-q", "--bare", "-b", "main", origin)
	f18Git(t, tmp, "clone", "-q", origin, repo)
	f18Git(t, repo, "config", "user.name", "Plumbing")
	f18Git(t, repo, "config", "user.email", "plumbing@example.invalid")
	f18Write(t, filepath.Join(repo, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	f18Write(t, filepath.Join(repo, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	f18Write(t, filepath.Join(repo, ".trackers/z-nile/.luaurc"), f18Luaurc, 0o644)
	f18Write(t, filepath.Join(repo, ".trackers/z-nile/issues/c0010/c0010.md"), f18Doc, 0o644)
	f18Write(t, filepath.Join(repo, ".trackers/z-nile/issues/c0010/check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	f18Write(t, filepath.Join(repo, ".trackers/z-nile/issues/c0011/c0011.md"), strings.ReplaceAll(f18Doc, "c0010", "c0011"), 0o644)
	f18Git(t, repo, "add", "-A")
	f18Git(t, repo, "commit", "-qm", "seed")
	f18Git(t, repo, "push", "-q", "-u", "origin", "main")
	base = f18Git(t, repo, "rev-parse", "origin/main")
	return repo, base, f18Git(t, repo, "rev-parse", base+"^{tree}")
}

func TestF0618AC1_GitxBatchedPlumbing(t *testing.T) {
	ctx := context.Background()
	repo, base, baseTree := f18Repo(t)
	head := f18Git(t, repo, "rev-parse", "HEAD")

	oids, err := gitx.HashObjectsEnv(ctx, repo, nil, [][]byte{[]byte("alpha\n"), []byte("beta\n"), []byte("gamma\n")})
	if err != nil || len(oids) != 3 {
		t.Fatalf("HashObjectsEnv: %v %v", oids, err)
	}
	if got := f18Git(t, repo, "cat-file", "-p", oids[1]); got != "beta" {
		t.Fatalf("HashObjectsEnv wrote %q for beta", got)
	}
	if none, err := gitx.HashObjectsEnv(ctx, repo, nil, nil); err != nil || none != nil {
		t.Fatalf("HashObjectsEnv of nothing: %v %v", none, err)
	}
	blobs, err := gitx.BatchReadEnv(ctx, repo, nil, base, []string{".trackers/z-nile/issues/c0010/c0010.md", ".trackers/z-nile/issues/c0010/missing.md"})
	if err != nil || string(blobs[".trackers/z-nile/issues/c0010/c0010.md"]) != f18Doc {
		t.Fatalf("BatchReadEnv: %v", err)
	}
	if _, ok := blobs[".trackers/z-nile/issues/c0010/missing.md"]; ok {
		t.Fatal("BatchReadEnv returned a missing path")
	}

	// a ten-file change at depth five, batched: the tree git writes is the tree predicted, under the budget
	changes := []gitx.TreeChange{}
	for i := 0; i < 10; i++ {
		changes = append(changes, gitx.TreeChange{Path: ".trackers/z-nile/issues/c0010/acceptance/s" + string(rune('a'+i)) + ".spec.luau", Content: []byte("--!strict\n"), Mode: "100644"})
	}
	treeA, err := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, changes)
	if err != nil {
		t.Fatalf("BuildTreeEnv: %v", err)
	}
	commitA, err := gitx.CommitTreeParentsEnv(ctx, repo, nil, treeA, []string{base}, "commit A", "Plumbing", "plumbing@example.invalid")
	if err != nil {
		t.Fatalf("CommitTreeParentsEnv: %v", err)
	}
	if got := f18Git(t, repo, "ls-tree", "-r", "--name-only", treeA, ".trackers/z-nile/issues/c0010/acceptance"); strings.Count(got, "\n")+1 != 10 {
		t.Fatalf("tree A holds:\n%s", got)
	}
	if _, err := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: "a/b.md", Content: []byte("x"), Mode: "100644"}, {Path: "a/b.md", Content: []byte("y"), Mode: "100644"}}); err == nil {
		t.Fatal("BuildTreeEnv took a path twice")
	}
	if _, err := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: "a/b.md", Content: []byte("x"), Mode: "120000"}}); err == nil {
		t.Fatal("BuildTreeEnv took a link")
	}

	// three-way merges with no working tree: unrelated sides merge, the same file edited twice conflicts
	treeB, _ := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: ".trackers/z-nile/issues/c0011/notes.md", Content: []byte("B\n"), Mode: "100644"}})
	commitB, err := gitx.CommitTreeEnv(ctx, repo, nil, treeB, base, "commit B", "Plumbing", "plumbing@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	clean, err := gitx.MergeTreeWithBaseEnv(ctx, repo, nil, base, commitB, commitA)
	if err != nil || clean.Conflict || clean.TreeOID == "" {
		t.Fatalf("clean merge: %+v %v", clean, err)
	}
	if got := f18Git(t, repo, "ls-tree", "-r", "--name-only", clean.TreeOID, ".trackers/z-nile/issues"); !strings.Contains(got, "c0011/notes.md") || !strings.Contains(got, "c0010/acceptance/sa.spec.luau") {
		t.Fatalf("clean merge lost a side:\n%s", got)
	}
	plain, err := gitx.MergeTreeEnv(ctx, repo, nil, commitB, commitA)
	if err != nil || plain.Conflict {
		t.Fatalf("MergeTreeEnv: %+v %v", plain, err)
	}
	treeC, _ := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: []byte("C\n"), Mode: "100644"}})
	commitC, _ := gitx.CommitTreeEnv(ctx, repo, nil, treeC, base, "commit C", "Plumbing", "plumbing@example.invalid")
	treeD, _ := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: []byte("D\n"), Mode: "100644"}})
	commitD, _ := gitx.CommitTreeEnv(ctx, repo, nil, treeD, base, "commit D", "Plumbing", "plumbing@example.invalid")
	conf, err := gitx.MergeTreeWithBaseEnv(ctx, repo, nil, base, commitC, commitD)
	if err != nil || !conf.Conflict || len(conf.Conflicts) != 1 || conf.Conflicts[0] != ".trackers/z-nile/issues/c0010/c0010.md" {
		t.Fatalf("conflicting merge: %+v %v", conf, err)
	}
	if _, err := gitx.MergeTreeWithBaseEnv(ctx, repo, nil, base, commitC, "0123456789abcdef0123456789abcdef01234567"); err == nil {
		t.Fatal("a merge with a missing commit did not fail")
	}

	// the parser MergeTreeEnv uses: an old git's refusal is the actionable floor, an unknown exit fails closed
	if _, err := gitx.ParseMergeTreeOutput(nil, 129, "error: unknown option `write-tree'\nusage: git merge-tree [--write-tree]"); err == nil || !strings.Contains(err.Error(), "git >= 2.38 required") {
		t.Fatalf("an old git's refusal: %v", err)
	}
	if _, err := gitx.ParseMergeTreeOutput([]byte("zz\x00"), 0, ""); err == nil {
		t.Fatal("an invalid tree id was taken")
	}
	if _, err := gitx.ParseMergeTreeOutput([]byte(clean.TreeOID+"\x00"), 2, "fatal"); err == nil {
		t.Fatal("exit 2 was taken")
	}

	if got := f18Git(t, repo, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved: %s -> %s", head, got)
	}
	if st := f18Git(t, repo, "status", "--porcelain"); st != "" {
		t.Fatalf("checkout dirtied: %q", st)
	}
}

func TestF0618AC1_GitVersionFloor(t *testing.T) {
	if doctor.GitMinMajor != 2 || doctor.GitMinMinor != 38 {
		t.Fatalf("the floor is %d.%d, want 2.38", doctor.GitMinMajor, doctor.GitMinMinor)
	}
	for text, want := range map[string][3]int{
		"git version 2.34.1":                   {2, 34, 1},
		"git version 2.50.1 (Apple Git-155)\n": {2, 50, 1},
		"git version 2.38.0.windows.1":         {2, 38, 1},
		"version 2":                            {0, 0, 0},
		"":                                     {0, 0, 0},
	} {
		major, minor, ok := doctor.ParseGitVersion(text)
		if ok != (want[2] == 1) || ok && (major != want[0] || minor != want[1]) {
			t.Fatalf("ParseGitVersion(%q) = %d.%d %v", text, major, minor, ok)
		}
	}
	// doctor's own check on both sides of the floor (design-review-002 F9)
	gitCheck := func(version string) doctor.CheckResult {
		in := doctor.Input{Bins: map[string]string{"git": "/usr/bin/git"}, GitVersion: version}
		for _, c := range doctor.Evaluate(in).Checks {
			if c.Name == "prereq:git" {
				return c
			}
		}
		t.Fatalf("doctor.Evaluate has no prereq:git check for %q", version)
		return doctor.CheckResult{}
	}
	if c := gitCheck("git version 2.34.1"); c.Status != "fail" || !strings.Contains(c.Detail, "2.34") || !strings.Contains(c.Detail, "2.38") || !strings.Contains(c.Detail, "SETUP.md") {
		t.Fatalf("doctor on git 2.34.1: %+v, want a failure naming 2.34, 2.38 and SETUP.md", c)
	}
	if c := gitCheck("git version 2.38.0"); c.Status != "ok" {
		t.Fatalf("doctor on git 2.38.0: %+v, want ok", c)
	}
	if c := gitCheck(""); c.Status != "ok" {
		t.Fatalf("doctor with no git version read: %+v, want ok as today", c)
	}
}

func TestF0618AC1_StageLifecycle(t *testing.T) {
	ctx := context.Background()
	repo, base, baseTree := f18Repo(t)
	head := f18Git(t, repo, "rev-parse", "HEAD")

	meta, stageDir, err := plumbing.OpenStage(ctx, repo, nil, plumbing.KindPrep, "c0010")
	if err != nil || meta.Version != 1 || meta.ID != "c0010" || meta.BaseSHA != base || meta.ItemDir != ".trackers/z-nile/issues/c0010" || meta.StageRef != "refs/zn/stage/c0010" {
		t.Fatalf("OpenStage: %+v %q %v", meta, stageDir, err)
	}
	if want := filepath.Join(repo, ".cache", "plumbing", "c0010"); stageDir != want {
		t.Fatalf("stage dir %s, want %s", stageDir, want)
	}
	if _, err := os.Stat(filepath.Join(stageDir, ".trackers/z-nile/issues/c0011")); !os.IsNotExist(err) {
		t.Fatal("OpenStage extracted another item")
	}
	// the generated tracker-root .luaurc: every relative alias made absolute against <main>/<root> (design-review-002 F2)
	var rc struct {
		LanguageMode string            `json:"languageMode"`
		Aliases      map[string]string `json:"aliases"`
	}
	if b, err := os.ReadFile(filepath.Join(stageDir, ".trackers/z-nile/.luaurc")); err != nil || json.Unmarshal(b, &rc) != nil {
		t.Fatalf("the stage has no generated .trackers/z-nile/.luaurc: %v", err)
	}
	for alias, rel := range map[string]string{"tests": "z-nile/tests", "logic": "pickman/src/shared/Logic"} {
		want, _ := filepath.EvalSymlinks(repo)
		if got := rc.Aliases[alias]; !filepath.IsAbs(got) || filepath.Clean(strings.Replace(got, repo, want, 1)) != filepath.Join(want, rel) {
			t.Fatalf("the generated .luaurc's %s is %q, want %s", alias, got, filepath.Join(repo, rel))
		}
	}
	if rc.LanguageMode != "strict" {
		t.Fatalf("the generated .luaurc lost languageMode: %+v", rc)
	}
	staged := filepath.Join(stageDir, ".trackers/z-nile/issues/c0010")
	f18Write(t, filepath.Join(staged, "notes.md"), "staged note\n", 0o644)
	f18Write(t, filepath.Join(staged, "guesses.md"), "# guesses\n", 0o644)

	// EnsureStage reuses the stage: nothing written there is lost
	again, againDir, err := plumbing.EnsureStage(ctx, repo, nil, plumbing.KindPrep, "c0010")
	if err != nil || againDir != stageDir || again.BaseSHA != base {
		t.Fatalf("EnsureStage: %+v %v", again, err)
	}
	if b, err := os.ReadFile(filepath.Join(staged, "notes.md")); err != nil || string(b) != "staged note\n" {
		t.Fatal("EnsureStage wiped a staged file")
	}
	found, foundDir, ok, err := plumbing.FindStage(repo, "c0010")
	if err != nil || !ok || foundDir != stageDir || found.ID != "c0010" {
		t.Fatalf("FindStage: %+v %v %v", found, ok, err)
	}

	stageSHA, stageBase, changed, err := plumbing.PackStageCommit(ctx, repo, nil, stageDir, "tracker: prep c0010 First", "Plumbing", "plumbing@example.invalid")
	if err != nil || stageBase != base || len(changed) != 2 { // notes.md and guesses.md: never the generated .luaurc
		t.Fatalf("PackStageCommit: %s %s %v %v", stageSHA, stageBase, changed, err)
	}
	if ref := f18Git(t, repo, "rev-parse", "refs/zn/stage/c0010"); ref != stageSHA {
		t.Fatalf("refs/zn/stage/c0010 at %s, want %s", ref, stageSHA)
	}
	// main moved on another item since the stage was cut: the stage lands on it with no working tree
	treeB, _ := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: ".trackers/z-nile/issues/c0011/notes.md", Content: []byte("B\n"), Mode: "100644"}})
	mainSHA, _ := gitx.CommitTreeEnv(ctx, repo, nil, treeB, base, "main moves on", "Plumbing", "plumbing@example.invalid")
	merged, _, conflicts, err := plumbing.MergeOntoMain(ctx, repo, nil, stageBase, mainSHA, stageSHA, "tracker: prep c0010 First", "Plumbing", "plumbing@example.invalid")
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("MergeOntoMain: %v %v", conflicts, err)
	}
	if parent := f18Git(t, repo, "rev-parse", merged+"^"); parent != mainSHA {
		t.Fatalf("the landing commit's parent is %s, want main %s", parent, mainSHA)
	}
	names := f18Git(t, repo, "ls-tree", "-r", "--name-only", merged)
	for _, want := range []string{".trackers/z-nile/issues/c0010/notes.md", ".trackers/z-nile/issues/c0010/guesses.md", ".trackers/z-nile/issues/c0011/notes.md", ".trackers/z-nile/issues/c0010/check.sh"} {
		if !strings.Contains(names, want) {
			t.Fatalf("landing tree lacks %s:\n%s", want, names)
		}
	}
	if strings.Contains(names, ".luaurc") && strings.Contains(f18Git(t, repo, "diff", "--name-only", mainSHA, merged), ".luaurc") {
		t.Fatal("the generated .luaurc was packed")
	}
	// a .luaurc an agent writes into the item's folder is config: refused, not packed
	f18Write(t, filepath.Join(staged, ".luaurc"), f18Luaurc, 0o644)
	if _, _, _, err := plumbing.PackStageCommit(ctx, repo, nil, stageDir, "x", "Plumbing", "plumbing@example.invalid"); err == nil || !strings.Contains(err.Error(), ".luaurc") {
		t.Fatalf("PackStageCommit took a .luaurc written into the item's folder: %v", err)
	}
	if err := os.Remove(filepath.Join(staged, ".luaurc")); err != nil {
		t.Fatal(err)
	}
	// the same file changed on both sides: the conflict is named and nothing is committed
	f18Write(t, filepath.Join(staged, "c0010.md"), "staged edit\n", 0o644)
	stage2, base2, _, err := plumbing.PackStageCommit(ctx, repo, nil, stageDir, "tracker: prep c0010 again", "Plumbing", "plumbing@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	treeD, _ := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: ".trackers/z-nile/issues/c0010/c0010.md", Content: []byte("main edit\n"), Mode: "100644"}})
	mainD, _ := gitx.CommitTreeEnv(ctx, repo, nil, treeD, base, "main edits c0010", "Plumbing", "plumbing@example.invalid")
	sha, _, conflicts, err := plumbing.MergeOntoMain(ctx, repo, nil, base2, mainD, stage2, "x", "Plumbing", "plumbing@example.invalid")
	if err != nil || sha != "" || len(conflicts) != 1 {
		t.Fatalf("a conflicting landing: %q %v %v", sha, conflicts, err)
	}

	if err := plumbing.DropStage(ctx, repo, nil, "c0010"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stageDir); !os.IsNotExist(err) {
		t.Fatal("DropStage left the stage folder")
	}
	if out, err := exec.Command("git", "-C", repo, "rev-parse", "-q", "--verify", "refs/zn/stage/c0010").Output(); err == nil {
		t.Fatalf("DropStage left the ref at %s", out)
	}
	if got := f18Git(t, repo, "rev-parse", "HEAD"); got != head {
		t.Fatal("HEAD moved")
	}
	if st := f18Git(t, repo, "status", "--porcelain"); st != "" {
		t.Fatalf("checkout dirtied: %q", st)
	}
	if list := f18Git(t, repo, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Fatalf("a worktree was made:\n%s", list)
	}
	if _, err := os.Stat(filepath.Join(repo, ".worktree")); !os.IsNotExist(err) {
		t.Fatal(".worktree exists")
	}

	// a stage of another version, a path that leaves the stage, a link: each fails closed
	if _, err := plumbing.ParseStageMeta([]byte(`{"version":2,"kind":"prep","id":"c0010"}`)); err == nil {
		t.Fatal("ParseStageMeta took version 2")
	}
	if _, err := plumbing.ResolveStagePath(stageDir, "../../etc/passwd"); err == nil {
		t.Fatal("ResolveStagePath let a path leave the stage")
	}
}

func TestF0618AC1_PrepPathsAndEntries(t *testing.T) {
	const id, folder = "c0010", ".trackers/z-nile/issues/c0010"
	ok := [][]string{
		{folder + "/c0010.md", folder + "/check.sh", folder + "/acceptance/a.spec.luau", folder + "/design-review-001.md", folder + "/guesses.md", folder + "/harvest.md"},
		{folder + "/c0010.md", "z-nile/skills/z-design/lessons/stage-check.md"},
	}
	for _, paths := range ok {
		if err := plumbing.ValidatePrepPaths(id, folder, paths); err != nil {
			t.Fatalf("ValidatePrepPaths refused %v: %v", paths, err)
		}
	}
	for path, want := range map[string]string{
		"pickman/architecture.md":                     "pull request",
		".trackers/z-nile/issues/c0011/check.sh":      "c0011",
		".models.toml":                                ".models.toml",
		"z-nile/skills/z-design/SKILL.md":             "./zn worktree prep-",
		"z-nile/skills/graduated.tsv":                 "./zn worktree prep-",
		"z-nile/go/internal/plumbing/stage.go":        "pull request",
		".trackers/z-nile/issues/c0010/../c0011/x.md": "",
	} {
		err := plumbing.ValidatePrepPaths(id, folder, []string{folder + "/c0010.md", path})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ValidatePrepPaths(%s) = %v, want a refusal naming %q", path, err, want)
		}
	}
	roots := []string{".trackers/z-nile"}
	entry := func(status, path, mode string) trackerstate.Entry {
		e := trackerstate.Entry{Status: status, Path: path, NewMode: mode, OldMode: "100644"}
		if status == "A" {
			e.OldMode = "000000"
		}
		if status == "D" {
			e.NewMode = "000000"
		}
		return e
	}
	if err := plumbing.ValidatePrepEntries([]trackerstate.Entry{entry("M", folder+"/c0010.md", "100644"), entry("A", folder+"/acceptance/a.spec.luau", "100644"), entry("M", folder+"/check.sh", "100755")}, roots, id, folder); err != nil {
		t.Fatalf("ValidatePrepEntries refused a plain prep: %v", err)
	}
	for name, entries := range map[string][]trackerstate.Entry{
		"a link":               {entry("A", folder+"/acceptance/a.spec.luau", "120000")},
		"an executable doc":    {entry("M", folder+"/c0010.md", "100755")},
		"an executable spec":   {entry("A", folder+"/acceptance/a.spec.luau", "100755")},
		"its document deleted": {entry("D", folder+"/c0010.md", "000000")},
		"its check.sh deleted": {entry("D", folder+"/check.sh", "000000")},
		"a skill graduated":    {entry("M", "z-nile/skills/z-design/SKILL.md", "100644")},
		"another item's check": {entry("M", ".trackers/z-nile/issues/c0011/check.sh", "100755")},
	} {
		if err := plumbing.ValidatePrepEntries(append([]trackerstate.Entry{entry("M", folder+"/c0010.md", "100644")}, entries...), roots, id, folder); err == nil {
			t.Fatalf("ValidatePrepEntries took %s", name)
		}
	}
}

// f18Starts counts the git processes a trace2 event file records.
func f18Starts(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return strings.Count(string(b), `"event":"start"`)
}

// f18PackAndMerge stages n files of c0010 in a fresh stage, then packs it and lands it onto mainSHA, returning the time
// of the pack and the merge alone and the git processes they started (counted through GIT_TRACE2_EVENT on env).
func f18PackAndMerge(t *testing.T, repo, mainSHA string, n int, trace string) (time.Duration, int) {
	t.Helper()
	ctx := context.Background()
	if _, _, found, _ := plumbing.FindStage(repo, "c0010"); found {
		if err := plumbing.DropStage(ctx, repo, nil, "c0010"); err != nil {
			t.Fatal(err)
		}
	}
	_, stageDir, err := plumbing.OpenStage(ctx, repo, nil, plumbing.KindPrep, "c0010")
	if err != nil {
		t.Fatalf("OpenStage: %v", err)
	}
	for i := 0; i < n; i++ {
		f18Write(t, filepath.Join(stageDir, ".trackers/z-nile/issues/c0010/acceptance", "s"+string(rune('a'+i))+".spec.luau"), "--!strict\n", 0o644)
	}
	env := os.Environ()
	if trace != "" {
		_ = os.Remove(trace)
		env = append(env, "GIT_TRACE2_EVENT="+trace)
	}
	start := time.Now()
	stageSHA, stageBase, _, err := plumbing.PackStageCommit(ctx, repo, env, stageDir, "tracker: prep c0010 First", "Plumbing", "plumbing@example.invalid")
	if err != nil {
		t.Fatalf("PackStageCommit: %v", err)
	}
	merged, _, conflicts, err := plumbing.MergeOntoMain(ctx, repo, env, stageBase, mainSHA, stageSHA, "tracker: prep c0010 First", "Plumbing", "plumbing@example.invalid")
	took := time.Since(start)
	if err != nil || len(conflicts) != 0 || merged == "" {
		t.Fatalf("MergeOntoMain: %q %v %v", merged, conflicts, err)
	}
	if got := f18Git(t, repo, "ls-tree", "-r", "--name-only", merged, ".trackers/z-nile/issues/c0010/acceptance"); n > 0 && strings.Count(got, "\n")+1 != n {
		t.Fatalf("the landing tree holds:\n%s", got)
	}
	if trace == "" {
		return took, 0
	}
	return took, f18Starts(t, trace)
}

// TestF0618AC1_PackAndMergeBudget: a ten-file pack and its merge onto a moved main take under 150 ms at the median of
// five runs (the "main moved" commit is built before the clock starts), and the number of git processes of one pack and
// merge is the same for two files as for ten, and at most nine: the eight section 2 lists (one cat-file --batch for the
// base snapshot and tree, hash-object, mktree --batch, the verifying diff-tree, commit-tree, the ref update, merge-tree,
// commit-tree) and one spare for a separate ls-tree of the base folder (design-review-002 F5, design-review-003 F5).
func TestF0618AC1_PackAndMergeBudget(t *testing.T) {
	ctx := context.Background()
	repo, base, baseTree := f18Repo(t)
	head := f18Git(t, repo, "rev-parse", "HEAD")
	treeB, err := gitx.BuildTreeEnv(ctx, repo, nil, baseTree, []gitx.TreeChange{{Path: ".trackers/z-nile/issues/c0011/notes.md", Content: []byte("B\n"), Mode: "100644"}})
	if err != nil {
		t.Fatal(err)
	}
	mainSHA, err := gitx.CommitTreeEnv(ctx, repo, nil, treeB, base, "main moves on", "Plumbing", "plumbing@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	for i := 0; i < 5; i++ {
		took, _ := f18PackAndMerge(t, repo, mainSHA, 10, "")
		times = append(times, took)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	if times[2] >= 150*time.Millisecond {
		t.Fatalf("a ten-file pack and merge took %v at the median of five (%v); the budget is 150 ms", times[2], times)
	}
	trace := filepath.Join(t.TempDir(), "trace2.json")
	_, two := f18PackAndMerge(t, repo, mainSHA, 2, trace)
	_, ten := f18PackAndMerge(t, repo, mainSHA, 10, trace)
	if two == 0 || two != ten || ten > 9 {
		t.Fatalf("a pack and merge started %d git processes for two files and %d for ten: want the same, at most nine", two, ten)
	}
	if got := f18Git(t, repo, "rev-parse", "HEAD"); got != head {
		t.Fatal("HEAD moved")
	}
	if st := f18Git(t, repo, "status", "--porcelain"); st != "" {
		t.Fatalf("checkout dirtied: %q", st)
	}
}
