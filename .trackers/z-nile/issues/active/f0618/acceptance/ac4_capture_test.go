// f0618 AC4: a capture runs from the main checkout with no worktree: zn new issue publishes the stub, zn idea opens
// the issue's stage and writes the idea and its rounds there, zn guess --stage records into it, and zn land --capture
// lands it on origin/main with no pull request, under the capture-completion rules of CaptureScope. Each refusal is
// made through zn land --capture itself, with its words asserted and origin's main unchanged: a second idea round with
// no open rework, a design moved to ready, a file outside the issue's folder, another issue's document, a dependency
// closed on origin after the stage was cut, and an open idea rework's re-capture under a subject that does not name it
// (then accepted under one that does); a section edit after the challenge lands; a stage variable naming another
// item's stage is refused (design-review-002 F4, F8).
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/porttest, with porttest_helpers_test.go.
package porttest

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

var f18NewID = regexp.MustCompile(`issues/([fdc]\d{4})/`)

// f18Capture makes a new issue from the main checkout and runs its idea rounds; it returns the new id.
func f18Capture(f *fx) string {
	f.t.Helper()
	code, printed := f18Zn(f, one("new", "issue", "c", "small-thing", "--project", "z-nile", "--desc", "a small thing"))
	f18Expect(f, code == 0, "zn new issue in the main checkout: exit %d", code)
	m := f18NewID.FindStringSubmatch(printed)
	f18Expect(f, m != nil, "zn new issue named no document")
	id := m[1]
	stub, ok := f18Show(f, "main", portItems+id+"/"+id+".md")
	f18Expect(f, ok && strings.Contains(stub, "idea: unchallenged"), "origin has no unchallenged stub of %s", id)
	f18NoWorktree(f, "zn new issue")
	f.write(f.fake+"/mode", "prose")
	for i, text := range []string{
		"## Problem\n- The small thing is missing, plainly.\n\n## Solution\n- Add the small thing.\n\n## Non-goals\n- A large thing.\n",
		"## Findings\n- F1: Plainly is not checkable.\n\n## Verdict\nrevise\n",
		"## Problem\n- The small thing is missing.\n\n## Solution\n- Add the small thing.\n\n## Non-goals\n- A large thing.\n\n## Answers\n- F1: revised\n",
	} {
		f.write(fmt.Sprintf("%s/prose-%d", f.fake, i+1), said(text))
	}
	code, _ = f18Zn(f, step{env: []string{"ZN_CLI=claude"}, args: []string{"idea", id, "--text", "the small thing is missing"}})
	f18Expect(f, code == 0, "zn idea %s in the main checkout: exit %d", id, code)
	stage := f.main + "/.cache/plumbing/" + id + "/" + portItems + id
	for _, name := range []string{id + ".md", "idea-review-001.md", "idea-refute-001.md"} {
		_, err := os.Stat(stage + "/" + name)
		f18Expect(f, err == nil, "zn idea wrote no %s into the stage", name)
	}
	code, _ = f18Zn(f, one("guess", id, "--step", "design", "--stage", "--open", "Which file holds it", "--chose", "x.sh", "--why", "it is there"))
	f18Expect(f, code == 0, "zn guess --stage: exit %d", code)
	f18NoWorktree(f, "zn idea and zn guess --stage")
	return id
}

func TestF0618AC4_CaptureLands(t *testing.T) {
	f := f18Fx(t, "capture")
	id := f18Capture(f)
	code, _ := f18Zn(f, one("land", "--capture", id, "-m", "tracker: new "+id+" small thing"))
	f18Expect(f, code == 0, "zn land --capture: exit %d", code)
	doc, ok := f18Show(f, "main", portItems+id+"/"+id+".md")
	f18Expect(f, ok && strings.Contains(doc, "idea: challenged") && strings.Contains(doc, "design: draft") && strings.Contains(doc, "The small thing is missing."), "origin's %s is not the challenged capture:\n%s", id, doc)
	for _, name := range []string{"idea-review-001.md", "idea-refute-001.md", "guesses.md"} {
		_, ok := f18Show(f, "main", portItems+id+"/"+name)
		f18Expect(f, ok, "the capture landed without %s", name)
	}
	subject := f.git(f.origin, "log", "-1", "--format=%s", "main")
	f18Expect(f, subject == "tracker: new "+id+" small thing", "the capture landed as %q", subject)
	log := f.read(f.fake + "/log")
	f18Expect(f, !strings.Contains(log, "gh pr"), "the capture opened a pull request:\n%s", log)
	_, err := os.Stat(f.main + "/.cache/plumbing/" + id)
	f18Expect(f, os.IsNotExist(err), "the landed stage is still there")
	f18Expect(f, f18Ref(f, f.main, "refs/zn/stage/"+id) == "", "refs/zn/stage/%s is still there", id)
	f18NoWorktree(f, "zn land --capture")
	f18Current(f, "zn land --capture")

	// once challenged on origin, a second round or a design move is no capture's
	before := f.git(f.origin, "rev-parse", "main")
	code, _ = f18Zn(f, one("stage", id, "--kind", "capture"))
	f18Expect(f, code == 0, "zn stage %s: exit %d", id, code)
	dir := f.main + "/.cache/plumbing/" + id + "/" + portItems + id
	f.write(dir+"/idea-review-002.md", "# Idea review 002\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n")
	code, printed := f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0 && strings.Contains(printed, "idea-review-002.md"), "a second idea round with no open rework landed, or its refusal does not name idea-review-002.md")
	if err := os.Remove(dir + "/idea-review-002.md"); err != nil {
		t.Fatal(err)
	}
	draft := f.read(dir + "/" + id + ".md")
	f.write(dir+"/"+id+".md", strings.Replace(draft, "design: draft", "design: ready", 1))
	code, printed = f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0 && strings.Contains(printed, "design"), "a capture moved the design to ready, or its refusal does not name design")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")

	// a section edit of the challenged draft is still a capture's, as today
	f.write(dir+"/"+id+".md", strings.Replace(draft, "- The small thing is missing.", "- The small thing is missing from the board.", 1))
	code, _ = f18Zn(f, one("land", "--capture", id, "-m", "tracker: capture "+id+" wording"))
	f18Expect(f, code == 0, "a section edit after the challenge was refused: exit %d", code)
	doc, _ = f18Show(f, "main", portItems+id+"/"+id+".md")
	f18Expect(f, strings.Contains(doc, "missing from the board"), "origin's %s lacks the section edit:\n%s", id, doc)
	f18NoWorktree(f, "the section edit")
}

// f18Landed captures a new issue and lands it, returning its id.
func f18Landed(f *fx) string {
	f.t.Helper()
	id := f18Capture(f)
	code, _ := f18Zn(f, one("land", "--capture", id, "-m", "tracker: new "+id+" small thing"))
	f18Expect(f, code == 0, "zn land --capture: exit %d", code)
	return id
}

func TestF0618AC4_IdeaReworkSubject(t *testing.T) {
	f := f18Fx(t, "capture-idea-rework")
	id := f18Landed(f)
	code, _ := f18Zn(f, step{tty: true, args: []string{"rework", id, "--stage", "idea", "--note", "say which board"}})
	f18Expect(f, code == 0, "zn rework %s --stage idea at a terminal: exit %d", id, code)
	before := f.git(f.origin, "rev-parse", "main")
	code, _ = f18Zn(f, one("stage", id, "--kind", "capture"))
	f18Expect(f, code == 0, "zn stage %s: exit %d", id, code)
	dir := f.main + "/.cache/plumbing/" + id + "/" + portItems + id
	f.write(dir+"/"+id+".md", strings.Replace(f.read(dir+"/"+id+".md"), "- The small thing is missing.", "- The small thing is missing from the score board.", 1))
	code, printed := f18Zn(f, one("land", "--capture", id, "-m", "tracker: fix words"))
	f18Expect(f, code != 0 && strings.Contains(printed, "open idea rework"), "an open idea rework's re-capture landed under a subject that does not name it, or the refusal does not say so")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")
	code, _ = f18Zn(f, one("land", "--capture", id, "-m", "tracker: new "+id+" small thing"))
	f18Expect(f, code == 0, "the re-capture under its own subject was refused: exit %d", code)
	doc, _ := f18Show(f, "main", portItems+id+"/"+id+".md")
	f18Expect(f, strings.Contains(doc, "score board"), "origin's %s lacks the re-capture:\n%s", id, doc)
	f18NoWorktree(f, "the idea rework's re-capture")
}

func TestF0618AC4_CaptureScopeRefusals(t *testing.T) {
	f := f18Fx(t, "capture-refused")
	// a draft issue nothing depends on, in no raft, which zn close takes (design-review-003 F2)
	f.seed(map[string]string{
		portItems + "c0014/c0014.md": portDoc("c0014", "Fourth chore", "fourth-chore", "new-amber-lucky-otter", "draft", "tributary: stream"),
		portItems + "c0014/check.sh": portCheck,
	})
	id := f18Capture(f)
	before := f.git(f.origin, "rev-parse", "main")
	f.write(f.main+"/.cache/plumbing/"+id+"/z-nile/lib/x.sh", "# not a capture's\n")
	code, said := f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0 && strings.Contains(said, "z-nile/lib/x.sh"), "a capture carried a source file, or the refusal does not name it")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")
	code, _ = f18Zn(f, one("land", "--capture", "c0011"))
	f18Expect(f, code != 0, "land --capture of an item with no stage succeeded")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")
	code, _ = f18Zn(f, one("guess", "c0011", "--step", "design", "--open", "x", "--chose", "y", "--why", "z"))
	f18Expect(f, code != 0, "a bare zn guess with no stage ran in the main checkout")
	if err := os.Remove(f.main + "/.cache/plumbing/" + id + "/z-nile/lib/x.sh"); err != nil {
		t.Fatal(err)
	}

	// another issue's document written into this issue's stage
	other := f.main + "/.cache/plumbing/" + id + "/" + portItems + "c0010/c0010.md"
	main10, _ := f18Show(f, "main", portItems+"c0010/c0010.md")
	f.write(other, main10+"\n## Notes\n- edited from another capture\n")
	code, printed := f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0 && strings.Contains(printed, portItems+"c0010/c0010.md"), "a capture carried another issue's document, or the refusal does not name it")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")
	if err := os.RemoveAll(f.main + "/.cache/plumbing/" + id + "/" + portItems + "c0010"); err != nil {
		t.Fatal(err)
	}

	// a dependency closed on origin after the stage was cut: read from the merged tree, not the stage's base
	code, _ = f18Zn(f, one("close", "c0014", "--reason", "not wanted any more"))
	f18Expect(f, code == 0, "zn close c0014 in the main checkout: exit %d", code)
	before = f.git(f.origin, "rev-parse", "main")
	doc := f.main + "/.cache/plumbing/" + id + "/" + portItems + id + "/" + id + ".md"
	text := f.read(doc)
	if strings.Contains(text, "\ndepends_on:") {
		lines := strings.Split(text, "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "depends_on:") {
				lines[i] = "depends_on: [c0014]"
			}
		}
		text = strings.Join(lines, "\n")
	} else {
		text = strings.Replace(text, "\nid: "+id+"\n", "\nid: "+id+"\ndepends_on: [c0014]\n", 1)
	}
	f.write(doc, text)
	f18Expect(f, strings.Contains(f.read(doc), "\ndepends_on: [c0014]\n"), "the staged document took no depends_on: [c0014] line:\n%s", f.read(doc))
	code, printed = f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0 && strings.Contains(printed, "c0014") && strings.Contains(printed, "closed"), "a capture added a closed dependency, or the refusal does not name it")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")

	// a stage variable naming this issue's stage, given to a command about another item
	guesses := f.main + "/.cache/plumbing/" + id + "/" + portItems + id + "/guesses.md"
	was := f.read(guesses)
	code, printed = f18Zn(f, step{env: []string{"ZN_STAGE_DIR=" + f.main + "/.cache/plumbing/" + id}, args: []string{"guess", "c0010", "--step", "design", "--open", "x", "--chose", "y", "--why", "z"}})
	f18Expect(f, code != 0 && strings.Contains(printed, "ZN_STAGE_DIR is "+id+"'s stage, not c0010's"), "zn guess c0010 used %s's stage, or the refusal does not say so", id)
	f18Expect(f, f.read(guesses) == was, "the refused guess changed %s's staged guesses.md", id)
	_, err := os.Stat(f.main + "/.cache/plumbing/c0010")
	f18Expect(f, os.IsNotExist(err), "the refused guess opened c0010's stage")
	f18NoWorktree(f, "the refused captures")
}
