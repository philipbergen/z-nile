// f0618 AC4: a capture runs from the main checkout with no worktree: zn new issue publishes the stub, zn idea opens
// the issue's stage and writes the idea and its rounds there, zn guess --stage records into it, and zn land --capture
// lands it on origin/main with no pull request, under the capture-completion rules of CaptureScope; a second idea
// round with no open rework, a design moved to ready, and a file outside the issue's folder are each refused.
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
	code, _ = f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0, "a second idea round with no open rework landed")
	if err := os.Remove(dir + "/idea-review-002.md"); err != nil {
		t.Fatal(err)
	}
	f.write(dir+"/"+id+".md", strings.Replace(f.read(dir+"/"+id+".md"), "design: draft", "design: ready", 1))
	code, _ = f18Zn(f, one("land", "--capture", id))
	f18Expect(f, code != 0, "a capture moved the design to ready")
	f18Expect(f, f.git(f.origin, "rev-parse", "main") == before, "a refused capture moved origin's main")
}

func TestF0618AC4_CaptureScopeRefusals(t *testing.T) {
	f := f18Fx(t, "capture-refused")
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
	f18NoWorktree(f, "the refused captures")
}
