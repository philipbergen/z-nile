// f0618 AC5: z-design and z-raft run from the main checkout with no worktree and no pull request: the claim, the
// issue's stage, zn status prepared and zn land --prep (over a main that moved on another item); zn new raft, zn fold,
// zn recombine, a two-member zn status <R-id> prepared that needs a covering coherence review, and zn land --raft.
// land --prep refuses a source file, a config file, another item's file, a skill's SKILL.md, an executable document, a
// removed check.sh, an unruled open bullet and a conflict, each leaving origin/main where it was; zn check-design and
// zn lessons --uncovered read the staged item; a raft's stage holds only its own folder (members live in its stage
// ref) and land --raft refuses a member's document written there (design-review-002 F7, F9). Staged zn check and zn
// promote-check run against the real tooling and runner in check.sh's staged_proof (design-review-002 F1).
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/porttest, with porttest_helpers_test.go.
package porttest

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

var f18RaftID = regexp.MustCompile(`rafts/(R\d{4})/`)

func f18Stage(f *fx, id string) string { return f.main + "/.cache/plumbing/" + id }

// f18Prepared claims id from the main checkout, stages it, makes its design ready and records it prepared.
func f18Prepared(f *fx, id string) string {
	f.t.Helper()
	f18IdeaReview(f, id)
	code, _ := f18Zn(f, one("status", id, "preparing"))
	f18Expect(f, code == 0, "zn status %s preparing in the main checkout: exit %d", id, code)
	code, _ = f18Zn(f, one("stage", id, "--kind", "prep"))
	f18Expect(f, code == 0, "zn stage %s: exit %d", id, code)
	dir := f18Stage(f, id) + "/" + portItems + id
	f.write(dir+"/"+id+".md", strings.Replace(f.read(dir+"/"+id+".md"), "design: draft", "design: ready", 1))
	f.write(dir+"/acceptance/ok.spec.luau", "--!strict\n")
	code, _ = f18Zn(f, one("status", id, "prepared"))
	f18Expect(f, code == 0, "zn status %s prepared on its stage: exit %d", id, code)
	doc := f.read(dir + "/" + id + ".md")
	f18Expect(f, strings.Contains(doc, "status: prepared-"), "zn status prepared did not stamp the staged document")
	f18NoWorktree(f, "the staged design")
	return dir
}

func TestF0618AC5_PrepLands(t *testing.T) {
	f := f18Fx(t, "prep")
	f18Prepared(f, "c0010")
	f.elsewhere(map[string]string{portItems + "d0012/notes.md": "main moved on another item\n"})
	moved := f.git(f.origin, "rev-parse", "main")
	code, _ := f18Zn(f, one("land", "--prep", "c0010", "-m", "tracker: prep c0010 First chore"))
	f18Expect(f, code == 0, "zn land --prep: exit %d", code)
	doc, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f18Expect(f, strings.Contains(doc, "design: ready") && strings.Contains(doc, "status: prepared-"), "origin's c0010 is not prepared:\n%s", doc)
	_, ok := f18Show(f, "main", portItems+"c0010/acceptance/ok.spec.luau")
	f18Expect(f, ok, "the prep landed without its acceptance spec")
	_, ok = f18Show(f, "main", portItems+"d0012/notes.md")
	f18Expect(f, ok, "the prep's landing dropped main's concurrent change")
	f18Expect(f, f.git(f.origin, "rev-parse", "main^") == moved, "the prep did not land as one commit on the main that moved")
	f18Expect(f, f.git(f.origin, "log", "-1", "--format=%s", "main") == "tracker: prep c0010 First chore", "the prep landed under another subject")
	f18Expect(f, !strings.Contains(f.read(f.fake+"/log"), "gh pr"), "the prep opened a pull request")
	_, err := os.Stat(f18Stage(f, "c0010"))
	f18Expect(f, os.IsNotExist(err), "the landed stage is still there")
	f18Expect(f, f18Ref(f, f.main, "refs/zn/stage/c0010") == "", "refs/zn/stage/c0010 is still there")
	f18NoWorktree(f, "zn land --prep")
	f18Current(f, "zn land --prep")
}

func TestF0618AC5_PrepRefusals(t *testing.T) {
	f := f18Fx(t, "prep-refused")
	dir := f18Prepared(f, "c0010")
	stage := f18Stage(f, "c0010")
	before := f.git(f.origin, "rev-parse", "main")
	refused := func(what, file, text, named string) {
		f.t.Helper()
		f.write(file, text)
		code, said := f18Zn(f, one("land", "--prep", "c0010"))
		f18Expect(f, code != 0, "land --prep took %s", what)
		f18Expect(f, named == "" || strings.Contains(said, named), "the refusal of %s does not name %q", what, named)
		f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused prep (%s) moved origin's main", what)
		if err := os.Remove(file); err != nil {
			f.t.Fatal(err)
		}
	}
	refused("a source file", stage+"/z-nile/lib/x.sh", "# not a prep's\n", "z-nile/lib/x.sh")
	refused("a config file", stage+"/.models.toml", "[dispatch]\nauto_merge = [\"code\"]\n", ".models.toml")
	refused("another item's check", stage+"/"+portItems+"c0011/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: it holds\" true\nfinish\n", "c0011")
	refused("a skill's SKILL.md", stage+"/z-nile/skills/z-work/SKILL.md", "---\nname: z-work\n---\n# Work\nchanged\n", "./zn worktree prep-")

	// the entry gate, not only the paths gate: an executable document, a removed check.sh
	if err := os.Chmod(dir+"/c0010.md", 0o755); err != nil {
		t.Fatal(err)
	}
	code, printed := f18Zn(f, one("land", "--prep", "c0010"))
	f18Expect(f, code != 0 && strings.Contains(printed, "c0010.md"), "land --prep took an executable c0010.md, or the refusal does not name it")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused prep (an executable document) moved origin's main")
	if err := os.Chmod(dir+"/c0010.md", 0o644); err != nil {
		t.Fatal(err)
	}
	check := f.read(dir + "/check.sh")
	if err := os.Remove(dir + "/check.sh"); err != nil {
		t.Fatal(err)
	}
	code, printed = f18Zn(f, one("land", "--prep", "c0010"))
	f18Expect(f, code != 0 && strings.Contains(printed, "check.sh"), "land --prep took a removed check.sh, or the refusal does not name it")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused prep (a removed check.sh) moved origin's main")
	f.write(dir+"/check.sh", check)
	if err := os.Chmod(dir+"/check.sh", 0o755); err != nil {
		t.Fatal(err)
	}

	doc := f.read(dir + "/c0010.md")
	f.write(dir+"/c0010.md", strings.Replace(doc, "## Open to the human\nnone", "## Open to the human\n- F1: the file is wrong. Answer: it is right. Decision: which file.", 1))
	code, _ = f18Zn(f, one("land", "--prep", "c0010"))
	f18Expect(f, code != 0, "land --prep took an unruled open bullet")
	f.write(dir+"/c0010.md", doc)

	f.elsewhere(map[string]string{portItems + "c0010/c0010.md": strings.Replace(portSeed()[portItems+"c0010/c0010.md"], "- The first-chore is missing.", "- The first chore went missing elsewhere.", 1)})
	moved := f.git(f.origin, "rev-parse", "main")
	f.write(dir+"/c0010.md", strings.Replace(doc, "- The first-chore is missing.", "- The first chore is missing here.", 1))
	code, printed = f18Zn(f, one("land", "--prep", "c0010"))
	f18Expect(f, code != 0 && strings.Contains(printed, "c0010.md"), "a conflicting prep landed, or the refusal does not name the file")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == moved, "a conflicting prep moved origin's main")
	f18NoWorktree(f, "the refused preps")
}

// TestF0618AC5_StagedReads: zn check-design and zn lessons --uncovered read the staged item, not the main checkout's
// draft (design-review-002 F9), with the lessons harvest on in the fixture.
func TestF0618AC5_StagedReads(t *testing.T) {
	f := f18Fx(t, "staged-reads")
	// harvest is on when origin's settings name no lessons_harvest switch (its only allowed value is "suspended")
	f.seed(map[string]string{"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n"})
	dir := f18Prepared(f, "c0010")
	_, first := f18Zn(f, one("check-design", "c0010"))
	doc := f.read(dir + "/c0010.md")
	end := strings.Index(doc[4:], "\n---\n")
	f18Expect(f, end >= 0, "the staged c0010.md has no frontmatter")
	f.write(dir+"/c0010.md", doc[:4+end+5]+"\n# c0010\n")
	code, second := f18Zn(f, one("check-design", "c0010"))
	f18Expect(f, code != 0, "zn check-design passed a staged design with no sections: it read the main checkout's c0010")
	f18Expect(f, strings.TrimPrefix(second, "$ zn check-design c0010") != strings.TrimPrefix(first, "$ zn check-design c0010"), "zn check-design said the same of the emptied staged design as of the whole one")
	f.write(dir+"/c0010.md", doc)

	f.write(dir+"/design-review-001.md", "# Review 001: c0010 (design mode)\n\n### F1 [high] The file is wrong\nWhere: c0010.md\nEvidence: it names x.sh\nCritique: x.sh is not there\nConsequences: none\nRecommendation: name y.sh\nLesson: z-design/name-the-file\nErred: z-design\nUpstream: none\n\nVerdict: changes\n")
	_, printed := f18Zn(f, one("lessons", "--uncovered", "c0010"))
	f18Expect(f, !strings.Contains(printed, "SKIP"), "zn lessons --uncovered skipped with lessons_harvest on")
	f18Expect(f, strings.Contains(printed, "design-review-001") && strings.Contains(printed, "F1"), "zn lessons --uncovered did not name the staged review's unharvested F1: it read the main checkout's c0010")
	f18NoWorktree(f, "the staged reads")
}

// f18Ready seeds c0014, a prepared raftless chore of the same tributary as c0011, and approves both.
func f18Ready(f *fx) {
	f.t.Helper()
	f.seed(map[string]string{
		portItems + "c0014/c0014.md":                portDoc("c0014", "Fourth chore", "fourth-chore", "prepared-amber-lucky-otter", "ready", "tributary: stream"),
		portItems + "c0014/check.sh":                portCheck,
		portItems + "c0014/acceptance/ok.spec.luau": "--!strict\n",
	})
	f.approve("c0011")
	f.approve("c0014")
}

// f18Theme writes the staged raft's Theme and Order & dependencies for the members given, in order.
func f18Theme(f *fx, id string, members ...string) {
	f.t.Helper()
	file := f18Stage(f, id) + "/.trackers/z-nile/rafts/" + id + "/" + id + ".md"
	doc := f.read(file)
	at := strings.Index(doc, "\n## Theme")
	f18Expect(f, at >= 0, "the staged raft %s has no Theme section", id)
	order := ""
	for i, m := range members {
		order += fmt.Sprintf("%d. %s\n", i+1, m)
	}
	f.write(file, doc[:at]+"\n## Theme\nOne theme.\n\n## Order & dependencies\n"+order)
}

// f18Covered writes a coherence review of raft id that quotes its staged grouped: record.
func f18Covered(f *fx, id string) {
	f.t.Helper()
	dir := f18Stage(f, id) + "/.trackers/z-nile/rafts/" + id
	grouped := ""
	for _, line := range strings.Split(f.read(dir+"/"+id+".md"), "\n") {
		if v, ok := strings.CutPrefix(line, "grouped: "); ok {
			grouped = v
		}
	}
	f18Expect(f, strings.HasPrefix(grouped, "["), "the staged raft %s records no grouped: line", id)
	f.write(dir+"/design-review-001.md", "# Review 001: "+id+" (raft mode)\n\nGrouped: "+grouped+"\n\nnone\n\nVerdict: approve\n")
}

// f18Raft makes a raft of the given issues from the main checkout and returns its id.
func f18Raft(f *fx, slug string, ids ...string) string {
	f.t.Helper()
	nextBefore, _ := f18Show(f, "main", ".trackers/next")
	code, said := f18Zn(f, one(append([]string{"new", "raft", "chore", slug, "--project", "z-nile"}, ids...)...))
	f18Expect(f, code == 0, "zn new raft in the main checkout: exit %d", code)
	m := f18RaftID.FindStringSubmatch(said)
	f18Expect(f, m != nil, "zn new raft named no document")
	nextAfter, _ := f18Show(f, "main", ".trackers/next")
	f18Expect(f, nextAfter != nextBefore, "zn new raft did not reserve its id on origin's main")
	f18NoWorktree(f, "zn new raft")
	return m[1]
}

func TestF0618AC5_RaftLands(t *testing.T) {
	f := f18Fx(t, "raft")
	f18Ready(f)
	id := f18Raft(f, "second-raft", "c0011")
	code, _ := f18Zn(f, one("fold", id, "c0014"))
	f18Expect(f, code == 0, "zn fold in the main checkout: exit %d", code)
	f18NoWorktree(f, "zn fold")
	f18Theme(f, id, "c0011", "c0014")
	code, _ = f18Zn(f, one("status", id, "prepared"))
	f18Expect(f, code != 0, "a two-member raft was prepared with no coherence review")
	f18Covered(f, id)
	code, _ = f18Zn(f, one("status", id, "prepared"))
	f18Expect(f, code == 0, "zn status %s prepared with a covering review: exit %d", id, code)
	// a raft's stage holds only its own folder: a member's document written there is refused, naming it
	_, err := os.Stat(f18Stage(f, id) + "/" + portItems + "c0011")
	f18Expect(f, os.IsNotExist(err), "the raft's stage holds a member's folder on disk")
	before := f.git(f.origin, "rev-parse", "main")
	member := f18Stage(f, id) + "/" + portItems + "c0011/c0011.md"
	f.write(member, "---\nid: c0011\n---\n# edited in the raft stage\n")
	code, printed := f18Zn(f, one("land", "--raft", id))
	f18Expect(f, code != 0 && strings.Contains(printed, portItems+"c0011/c0011.md"), "land --raft took a member's document from the stage's disk, or the refusal does not name it")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused raft moved origin's main")
	if err := os.RemoveAll(f18Stage(f, id) + "/" + portItems + "c0011"); err != nil {
		t.Fatal(err)
	}
	code, _ = f18Zn(f, one("land", "--raft", id, "-m", "tracker: raft "+id))
	f18Expect(f, code == 0, "zn land --raft: exit %d", code)
	raft, ok := f18Show(f, "main", ".trackers/z-nile/rafts/"+id+"/"+id+".md")
	f18Expect(f, ok && strings.Contains(raft, "status: prepared-"), "origin has no prepared %s:\n%s", id, raft)
	for _, member := range []string{"c0011", "c0014"} {
		doc, _ := f18Show(f, "main", portItems+member+"/"+member+".md")
		f18Expect(f, strings.Contains(doc, "raft: "+id), "origin's %s is not in %s", member, id)
	}
	_, ok = f18Show(f, "main", ".trackers/z-nile/rafts/"+id+"/design-review-001.md")
	f18Expect(f, ok, "the raft landed without its coherence review")
	f18Expect(f, !strings.Contains(f.read(f.fake+"/log"), "gh pr"), "the raft opened a pull request")
	f18Expect(f, f18Ref(f, f.main, "refs/zn/stage/"+id) == "", "refs/zn/stage/%s is still there", id)
	f18NoWorktree(f, "zn land --raft")
	f18Current(f, "zn land --raft")
}

func TestF0618AC5_RaftUnfoldAndRecombine(t *testing.T) {
	f := f18Fx(t, "recombine")
	f18Ready(f)
	keeper := f18Raft(f, "first-raft", "c0011")
	f18Theme(f, keeper, "c0011")
	code, _ := f18Zn(f, one("status", keeper, "prepared"))
	f18Expect(f, code == 0, "zn status %s prepared: exit %d", keeper, code)
	code, _ = f18Zn(f, one("land", "--raft", keeper))
	f18Expect(f, code == 0, "zn land --raft %s: exit %d", keeper, code)
	other := f18Raft(f, "other-raft", "c0014")
	f18Theme(f, other, "c0014")
	code, _ = f18Zn(f, one("status", other, "prepared"))
	f18Expect(f, code == 0, "zn status %s prepared: exit %d", other, code)
	code, _ = f18Zn(f, one("land", "--raft", other))
	f18Expect(f, code == 0, "zn land --raft %s: exit %d", other, code)

	code, _ = f18Zn(f, one("recombine", keeper, other))
	f18Expect(f, code == 0, "zn recombine in the main checkout: exit %d", code)
	f18NoWorktree(f, "zn recombine")
	f18Theme(f, keeper, "c0011", "c0014")
	f18Covered(f, keeper)
	code, _ = f18Zn(f, one("status", keeper, "prepared"))
	f18Expect(f, code == 0, "zn status %s prepared after recombine: exit %d", keeper, code)
	code, _ = f18Zn(f, one("land", "--raft", keeper))
	f18Expect(f, code == 0, "zn land --raft %s after recombine: exit %d", keeper, code)
	doc, _ := f18Show(f, "main", portItems+"c0014/c0014.md")
	f18Expect(f, strings.Contains(doc, "raft: "+keeper), "c0014 did not move into %s", keeper)
	_, ok := f18Show(f, "main", ".trackers/z-nile/rafts/retired/"+other+"/"+other+".md")
	f18Expect(f, ok, "%s was not retired into rafts/retired/", other)
	_, ok = f18Show(f, "main", ".trackers/z-nile/rafts/"+other+"/"+other+".md")
	f18Expect(f, !ok, "%s is still a backlog raft", other)

	// unfold from the main checkout: the member leaves the raft through its stage
	code, _ = f18Zn(f, one("unfold", keeper, "c0014"))
	f18Expect(f, code == 0, "zn unfold in the main checkout: exit %d", code)
	staged := f.git(f.main, "show", "refs/zn/stage/"+keeper+":"+portItems+"c0014/c0014.md")
	f18Expect(f, !strings.Contains(staged, "raft: "+keeper), "zn unfold left c0014 in %s (read from refs/zn/stage/%s)", keeper, keeper)
	f18NoWorktree(f, "zn unfold")
}
